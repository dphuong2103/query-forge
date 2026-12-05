package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/jobs"
	"github.com/orca/query-forge/internal/scoring"
	"github.com/orca/query-forge/internal/site"
)

type ResearchJobArgs struct {
	TopicID uuid.UUID `json:"topic_id"`
}

func (ResearchJobArgs) Kind() string { return "pipeline.research" }

func (ResearchJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.DefaultQueue, MaxAttempts: 2}
}

type DraftAndQAJobArgs struct {
	TopicID uuid.UUID `json:"topic_id"`
}

func (DraftAndQAJobArgs) Kind() string { return "pipeline.draft_and_qa" }

func (DraftAndQAJobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.DefaultQueue, MaxAttempts: 2}
}

type HandoffCreator interface {
	CreateJobForTopic(ctx context.Context, step string, topicID uuid.UUID, createdBy pgtype.UUID) (sqlc.LlmHandoffJob, error)
	CreateResearchJobForTopic(ctx context.Context, topicID uuid.UUID, sourceURLs []string, createdBy pgtype.UUID) (sqlc.LlmHandoffJob, error)
}

type AutoCLIRunner interface {
	AutoStartForJob(ctx context.Context, handoffJobID uuid.UUID, createdBy pgtype.UUID) (any, error)
}

type ArticleRevalidator interface {
	RevalidateArticlePath(ctx context.Context, clusterID uuid.UUID, slug string)
}

type Service struct {
	pool           *pgxpool.Pool
	queries        *sqlc.Queries
	riverClient    *river.Client[pgx.Tx]
	fetcher        *ai.SafeFetcher
	router         *ai.ProviderRouter
	handoffCreator HandoffCreator
	autoCLIRunner  AutoCLIRunner
	revalidator    ArticleRevalidator
	logger         *slog.Logger
}

func (s *Service) SetHandoffCreator(hc HandoffCreator) {
	s.handoffCreator = hc
}

func (s *Service) SetAutoCLIRunner(r AutoCLIRunner) {
	s.autoCLIRunner = r
}

func (s *Service) SetRevalidator(r ArticleRevalidator) {
	s.revalidator = r
}

func NewService(pool *pgxpool.Pool, queries *sqlc.Queries, riverClient *river.Client[pgx.Tx], fetcher *ai.SafeFetcher, provider ai.Provider, logger *slog.Logger) *Service {
	if fetcher == nil {
		fetcher = ai.NewSafeFetcher()
	}
	router := ai.NewProviderRouterFromEnv()
	if provider != nil {
		router.Override = provider
	}
	return &Service{
		pool:        pool,
		queries:     queries,
		riverClient: riverClient,
		fetcher:     fetcher,
		router:      router,
		logger:      logger,
	}
}

func (s *Service) RegisterWorkers(workers *river.Workers) {
	river.AddWorker(workers, &researchWorker{svc: s})
	river.AddWorker(workers, &draftWorker{svc: s})
}

type researchWorker struct {
	river.WorkerDefaults[ResearchJobArgs]
	svc *Service
}

func (w *researchWorker) Work(ctx context.Context, job *river.Job[ResearchJobArgs]) error {
	_, err := w.svc.RunResearch(ctx, job.Args.TopicID, false)
	return err
}

type draftWorker struct {
	river.WorkerDefaults[DraftAndQAJobArgs]
	svc *Service
}

func (w *draftWorker) Work(ctx context.Context, job *river.Job[DraftAndQAJobArgs]) error {
	_, _, err := w.svc.RunDraftAndQA(ctx, job.Args.TopicID)
	return err
}

func (s *Service) checkAIBudget(ctx context.Context, siteRow sqlc.GetSiteByIDRow, estimatedCost float64) error {
	spentToday, err := s.queries.SumDailyAPISpend(ctx, sqlc.SumDailyAPISpendParams{
		SiteID:   siteRow.ID,
		Category: "ai",
	})
	if err != nil {
		return err
	}
	if spentToday >= siteRow.DailyAiBudgetUsd {
		return fmt.Errorf("daily AI budget cap reached ($%.4f / $%.4f)", spentToday, siteRow.DailyAiBudgetUsd)
	}
	if estimatedCost > siteRow.PerJobAiBudgetUsd && siteRow.PerJobAiBudgetUsd > 0 {
		return fmt.Errorf("per-job AI budget cap exceeded ($%.4f > $%.4f)", estimatedCost, siteRow.PerJobAiBudgetUsd)
	}
	return nil
}

func (s *Service) RunResearch(ctx context.Context, topicID uuid.UUID, forceRefresh bool) (sqlc.ResearchReport, error) {
	topic, err := s.queries.GetTopicByID(ctx, topicID)
	if err != nil {
		return sqlc.ResearchReport{}, err
	}
	if topic.Status != "approved" {
		return sqlc.ResearchReport{}, ErrTopicNotApproved
	}

	if !forceRefresh {
		if existing, err := s.queries.GetResearchReportByTopicID(ctx, topicID); err == nil && existing.Status == "completed" {
			return existing, nil
		}
	}

	siteRow, err := s.queries.GetSiteByID(ctx, topic.SiteID)
	if err != nil {
		return sqlc.ResearchReport{}, err
	}
	if err := s.checkAIBudget(ctx, siteRow, 0.01); err != nil {
		return sqlc.ResearchReport{}, err
	}
	cluster, err := s.queries.GetClusterByID(ctx, topic.ClusterID)
	if err != nil {
		return sqlc.ResearchReport{}, err
	}

	var promptID pgtype.UUID
	sysPrompt := "Tổng hợp báo cáo nghiên cứu dựa trên tài liệu chính thức."
	modelProvider, modelName := "mock", "mock-grounded-v1"
	if pv, err := s.queries.GetActivePromptVersion(ctx, sqlc.GetActivePromptVersionParams{
		SiteID: topic.SiteID, Stage: "research",
	}); err == nil {
		promptID = pgtype.UUID{Bytes: pv.ID, Valid: true}
		sysPrompt = pv.SystemPrompt
		modelProvider = pv.ModelProvider
		modelName = pv.ModelName
	}

	var candidateURLs []string
	if analysis, err := s.queries.GetSEOAnalysisByTopicID(ctx, topicID); err == nil {
		if strings.TrimSpace(analysis.OfficialSourceUrl) != "" {
			candidateURLs = append(candidateURLs, analysis.OfficialSourceUrl)
		}
	}

	var fetched []ai.FetchedSource
	for _, u := range candidateURLs {
		res, fErr := s.fetcher.Fetch(ctx, u)
		if fErr == nil && res.StatusCode >= 200 && res.StatusCode < 400 {
			fetched = append(fetched, res)
		}
	}

	stageProvider, err := s.router.ResolveStrictAPI(modelProvider, modelName)
	if err != nil {
		return sqlc.ResearchReport{}, err
	}
	out, err := stageProvider.GenerateResearch(ctx, topic.CanonicalQueryVi, cluster.Slug, sysPrompt, fetched)
	if err != nil {
		return sqlc.ResearchReport{}, err
	}

	sourcesBytes, _ := json.Marshal(out.Sources)
	claimsBytes, _ := json.Marshal(out.Claims)
	conflictsBytes, _ := json.Marshal(out.Conflicts)

	report, err := s.queries.UpsertResearchReport(ctx, sqlc.UpsertResearchReportParams{
		SiteID:          topic.SiteID,
		TopicID:         topic.ID,
		PromptVersionID: promptID,
		Status:          "completed",
		Summary:         out.Summary,
		SourcesJson:     sourcesBytes,
		ClaimsJson:      claimsBytes,
		ConflictsJson:   conflictsBytes,
		CostUsd:         out.CostUSD,
		TokensIn:        int32(out.TokensIn),
		TokensOut:       int32(out.TokensOut),
	})
	if err != nil {
		return sqlc.ResearchReport{}, err
	}

	_, _ = s.queries.InsertAPISpendLog(ctx, sqlc.InsertAPISpendLogParams{
		SiteID:    topic.SiteID,
		Category:  "ai",
		Provider:  out.Provider,
		Operation: "research",
		CostUsd:   out.CostUSD,
		TokensIn:  int32(out.TokensIn),
		TokensOut: int32(out.TokensOut),
		RefID:     topic.ID.String(),
	})

	return report, nil
}

func (s *Service) RunDraftAndQA(ctx context.Context, topicID uuid.UUID) (sqlc.Article, QAResult, error) {
	topic, err := s.queries.GetTopicByID(ctx, topicID)
	if err != nil {
		return sqlc.Article{}, QAResult{}, err
	}
	if topic.Status != "approved" {
		return sqlc.Article{}, QAResult{}, ErrTopicNotApproved
	}

	// Reuse persisted research report if already completed (do not re-spend research tokens).
	report, err := s.queries.GetResearchReportByTopicID(ctx, topicID)
	if err != nil || report.Status != "completed" {
		report, err = s.RunResearch(ctx, topicID, false)
		if err != nil {
			return sqlc.Article{}, QAResult{}, err
		}
	}

	siteRow, err := s.queries.GetSiteByID(ctx, topic.SiteID)
	if err != nil {
		return sqlc.Article{}, QAResult{}, err
	}
	if err := s.checkAIBudget(ctx, siteRow, 0.02); err != nil {
		return sqlc.Article{}, QAResult{}, err
	}
	cluster, err := s.queries.GetClusterByID(ctx, topic.ClusterID)
	if err != nil {
		return sqlc.Article{}, QAResult{}, err
	}

	var sources []ai.ResearchSource
	var claims []ai.ResearchClaim
	var conflicts []string
	_ = json.Unmarshal(report.SourcesJson, &sources)
	_ = json.Unmarshal(report.ClaimsJson, &claims)
	_ = json.Unmarshal(report.ConflictsJson, &conflicts)

	researchObj := ai.ResearchOutput{
		Summary:   report.Summary,
		Sources:   sources,
		Claims:    claims,
		Conflicts: conflicts,
	}

	sysPrompt := "Viết bài hướng dẫn tiếng Việt có dẫn chứng nguồn chính thức."
	draftProviderName, draftModelName := "mock", "mock-grounded-v1"
	if pv, err := s.queries.GetActivePromptVersion(ctx, sqlc.GetActivePromptVersionParams{
		SiteID: topic.SiteID, Stage: "draft",
	}); err == nil {
		sysPrompt = pv.SystemPrompt
		draftProviderName = pv.ModelProvider
		draftModelName = pv.ModelName
	}
	draftProvider, err := s.router.ResolveStrictAPI(draftProviderName, draftModelName)
	if err != nil {
		return sqlc.Article{}, QAResult{}, err
	}

	// Suggest internal links from existing published articles in the same cluster (never fabricating unpublished URLs).
	type internalLinkSuggestion struct {
		Title string `json:"title"`
		Path  string `json:"path"`
	}
	pubInCluster, _ := s.queries.ListPublishedArticlesBySite(ctx, sqlc.ListPublishedArticlesBySiteParams{
		SiteID:      topic.SiteID,
		ClusterSlug: cluster.Slug,
		SearchQuery: "",
	})
	suggestedLinks := make([]internalLinkSuggestion, 0, 3)
	for _, pa := range pubInCluster {
		if len(suggestedLinks) >= 3 {
			break
		}
		suggestedLinks = append(suggestedLinks, internalLinkSuggestion{
			Title: pa.Title,
			Path:  "/" + pa.ClusterSlug + "/" + pa.Slug,
		})
	}
	internalLinksBytes, _ := json.Marshal(suggestedLinks)
	tags := extractArticleTags(topic.CanonicalQueryVi, cluster.Slug)

	var article sqlc.Article
	var qa QAResult
	revisionHint := ""

	for attempt := 0; attempt <= MaxAutoRevisions; attempt++ {
		if err := s.checkAIBudget(ctx, siteRow, 0.01); err != nil {
			return article, qa, err
		}
		draft, err := draftProvider.GenerateDraft(ctx, topic.CanonicalQueryVi, cluster.Slug, sysPrompt, researchObj, revisionHint)
		if err != nil {
			return sqlc.Article{}, QAResult{}, err
		}
		_, _ = s.queries.InsertAPISpendLog(ctx, sqlc.InsertAPISpendLogParams{
			SiteID:    topic.SiteID,
			Category:  "ai",
			Provider:  draft.Provider,
			Operation: "draft",
			CostUsd:   draft.CostUSD,
			TokensIn:  int32(draft.TokensIn),
			TokensOut: int32(draft.TokensOut),
			RefID:     topic.ID.String(),
		})

		qa = RunDeterministicQA(draft.DirectAnswer, draft.ScopeLimitations, draft.BodyMarkdown, draft.References, sources)

		status := "reviewing"
		if !qa.Passed {
			if attempt >= MaxAutoRevisions {
				status = "needs_revision"
			} else {
				status = "generating"
			}
		}

		faqBytes, _ := json.Marshal(draft.FAQs)
		refBytes, _ := json.Marshal(draft.References)
		toolBytes, _ := json.Marshal(draft.AffiliateTools)
		slug := buildSlug(topic.CanonicalQueryVi, topic.ID.String()[:6])

		article, err = s.queries.UpsertArticle(ctx, sqlc.UpsertArticleParams{
			SiteID:             topic.SiteID,
			ClusterID:          topic.ClusterID,
			TopicID:            topic.ID,
			ResearchReportID:   report.ID,
			Slug:               slug,
			Title:              draft.Title,
			MetaTitle:          draft.MetaTitle,
			MetaDescription:    draft.MetaDescription,
			DirectAnswer:       draft.DirectAnswer,
			ScopeLimitations:   draft.ScopeLimitations,
			BodyMarkdown:       draft.BodyMarkdown,
			FaqJson:            faqBytes,
			ReferencesJson:     refBytes,
			AffiliateToolsJson: toolBytes,
			InternalLinksJson:  internalLinksBytes,
			Tags:               tags,
			Status:             status,
			RevisionCount:      int32(attempt),
		})
		if err != nil {
			return sqlc.Article{}, QAResult{}, err
		}

		checksBytes, _ := json.Marshal(qa.Checks)
		findingsBytes, _ := json.Marshal(qa.Findings)
		_, _ = s.queries.InsertQAReview(ctx, sqlc.InsertQAReviewParams{
			ArticleID:               article.ID,
			RevisionNumber:          int32(attempt),
			ReviewerType:            "automated",
			Passed:                  qa.Passed,
			QualityScore:            int32(qa.QualityScore),
			DeterministicChecksJson: checksBytes,
			FindingsJson:            findingsBytes,
			RevisionRequest:         qa.RevisionRequest,
		})

		if qa.Passed {
			break
		}
		revisionHint = qa.RevisionRequest
	}

	return article, qa, nil
}

func (s *Service) ReRunQA(ctx context.Context, articleID uuid.UUID) (sqlc.Article, QAResult, error) {
	article, err := s.queries.GetArticleByID(ctx, articleID)
	if err != nil {
		return sqlc.Article{}, QAResult{}, err
	}
	report, err := s.queries.GetResearchReportByTopicID(ctx, article.TopicID)
	if err != nil {
		return sqlc.Article{}, QAResult{}, err
	}
	var sources []ai.ResearchSource
	var refs []ai.ReferenceItem
	_ = json.Unmarshal(report.SourcesJson, &sources)
	_ = json.Unmarshal(article.ReferencesJson, &refs)

	qa := RunDeterministicQA(article.DirectAnswer, article.ScopeLimitations, article.BodyMarkdown, refs, sources)
	nextStatus := "reviewing"
	nextRev := article.RevisionCount
	if !qa.Passed {
		nextRev++
		nextStatus = "needs_revision"
	}

	updated, err := s.queries.UpdateArticleQAState(ctx, sqlc.UpdateArticleQAStateParams{
		ID:            article.ID,
		Status:        nextStatus,
		RevisionCount: nextRev,
	})
	if err != nil {
		return sqlc.Article{}, qa, err
	}
	checksBytes, _ := json.Marshal(qa.Checks)
	findingsBytes, _ := json.Marshal(qa.Findings)
	_, _ = s.queries.InsertQAReview(ctx, sqlc.InsertQAReviewParams{
		ArticleID:               article.ID,
		RevisionNumber:          nextRev,
		ReviewerType:            "automated",
		Passed:                  qa.Passed,
		QualityScore:            int32(qa.QualityScore),
		DeterministicChecksJson: checksBytes,
		FindingsJson:            findingsBytes,
		RevisionRequest:         qa.RevisionRequest,
	})
	return updated, qa, nil
}

var ErrTopicNotApproved = errors.New("topic must be approved before research or drafting")

// --- HTTP Handlers ---

func (s *Service) HandleRunResearch(w http.ResponseWriter, r *http.Request) {
	topicID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid topic id")
		return
	}
	var body struct {
		SourceURLs []string `json:"source_urls"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	if s.router.Override == nil && s.handoffCreator != nil {
		if siteRow, sErr := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug); sErr == nil {
			modes := site.ParseLLMStepModes(siteRow.LlmStepModesJson)
			if modes["research"] == "handoff" {
				var createdBy pgtype.UUID
				if admin, ok := auth.FromContext(r.Context()); ok {
					createdBy = pgtype.UUID{Bytes: admin.ID, Valid: true}
				}
				job, hErr := s.handoffCreator.CreateResearchJobForTopic(r.Context(), topicID, body.SourceURLs, createdBy)
				if hErr != nil {
					if errors.Is(hErr, ErrTopicNotApproved) {
						writeJSONError(w, http.StatusConflict, hErr.Error())
						return
					}
					writeJSONError(w, http.StatusBadRequest, hErr.Error())
					return
				}
				resp := map[string]any{"mode": "handoff", "handoff_job": job}
				if s.autoCLIRunner != nil {
					if run, aErr := s.autoCLIRunner.AutoStartForJob(r.Context(), job.ID, createdBy); aErr == nil && run != nil {
						resp["cli_run"] = run
					}
				}
				writeJSON(w, http.StatusCreated, resp)
				return
			}
		}
	}
	report, err := s.RunResearch(r.Context(), topicID, false)
	if err != nil {
		if errors.Is(err, ErrTopicNotApproved) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": "api", "research_report": report})
}

func (s *Service) HandleRunDraft(w http.ResponseWriter, r *http.Request) {
	topicID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid topic id")
		return
	}
	if s.router.Override == nil && s.handoffCreator != nil {
		if siteRow, sErr := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug); sErr == nil {
			modes := site.ParseLLMStepModes(siteRow.LlmStepModesJson)
			if modes["draft"] == "handoff" {
				var createdBy pgtype.UUID
				if admin, ok := auth.FromContext(r.Context()); ok {
					createdBy = pgtype.UUID{Bytes: admin.ID, Valid: true}
				}
				job, hErr := s.handoffCreator.CreateJobForTopic(r.Context(), "draft", topicID, createdBy)
				if hErr != nil {
					if errors.Is(hErr, ErrTopicNotApproved) {
						writeJSONError(w, http.StatusConflict, hErr.Error())
						return
					}
					writeJSONError(w, http.StatusBadRequest, hErr.Error())
					return
				}
				resp := map[string]any{"mode": "handoff", "handoff_job": job}
				if s.autoCLIRunner != nil {
					if run, aErr := s.autoCLIRunner.AutoStartForJob(r.Context(), job.ID, createdBy); aErr == nil && run != nil {
						resp["cli_run"] = run
					}
				}
				writeJSON(w, http.StatusCreated, resp)
				return
			}
		}
	}
	article, qa, err := s.RunDraftAndQA(r.Context(), topicID)
	if err != nil {
		if errors.Is(err, ErrTopicNotApproved) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": "api", "article": article, "qa": qa})
}

func (s *Service) HandleListResearch(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	reports, err := s.queries.ListResearchReportsBySite(r.Context(), siteRow.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load research reports")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reports": reports})
}

type articleExtraMeta struct {
	DraftProvider           string            `json:"draft_provider"`
	DraftModel              string            `json:"draft_model"`
	QAProvider              string            `json:"qa_provider"`
	QAModel                 string            `json:"qa_model"`
	ClaimMapJSON            []ClaimEntry      `json:"claim_map_json"`
	TopClaims               []ClaimEntry      `json:"top_claims"`
	QAFlagsJSON             []QAFlag          `json:"qa_flags_json"`
	UnresolvedBlockingFlags int               `json:"unresolved_blocking_flags"`
	HumanClaimChecksJSON    []HumanClaimCheck `json:"human_claim_checks_json"`
	IndexStatus             string            `json:"index_status"`
}

func (s *Service) loadArticleExtraMeta(ctx context.Context, articleID uuid.UUID) articleExtraMeta {
	meta := articleExtraMeta{
		ClaimMapJSON:         []ClaimEntry{},
		TopClaims:            []ClaimEntry{},
		QAFlagsJSON:          []QAFlag{},
		HumanClaimChecksJSON: []HumanClaimCheck{},
		IndexStatus:          "noindex",
	}
	if s.pool == nil {
		return meta
	}
	var claimsRaw, flagsRaw, checksRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT draft_provider, draft_model, qa_provider, qa_model,
		       claim_map_json, qa_flags_json, human_claim_checks_json, index_status
		FROM articles WHERE id = $1
	`, articleID).Scan(
		&meta.DraftProvider, &meta.DraftModel, &meta.QAProvider, &meta.QAModel,
		&claimsRaw, &flagsRaw, &checksRaw, &meta.IndexStatus,
	)
	if err != nil {
		return meta
	}
	if c := ParseClaimMap(claimsRaw); c != nil {
		meta.ClaimMapJSON = c
		meta.TopClaims = SelectTopClaimsForReview(c, 3)
		if meta.TopClaims == nil {
			meta.TopClaims = []ClaimEntry{}
		}
	}
	if f := ParseQAFlags(flagsRaw); f != nil {
		meta.QAFlagsJSON = f
	}
	meta.UnresolvedBlockingFlags = CountUnresolvedBlockingFlags(flagsRaw)
	if hc := ParseHumanClaimChecks(checksRaw); hc != nil {
		meta.HumanClaimChecksJSON = hc
	}
	if meta.IndexStatus == "" {
		meta.IndexStatus = "noindex"
	}
	return meta
}

type enrichedArticleListItem struct {
	sqlc.ListArticlesBySiteRow
	articleExtraMeta
}

type enrichedArticleDetail struct {
	sqlc.Article
	articleExtraMeta
}

func (s *Service) HandleListArticles(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	articles, err := s.queries.ListArticlesBySite(r.Context(), siteRow.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load articles")
		return
	}
	enriched := make([]enrichedArticleListItem, 0, len(articles))
	for _, a := range articles {
		enriched = append(enriched, enrichedArticleListItem{
			ListArticlesBySiteRow: a,
			articleExtraMeta:      s.loadArticleExtraMeta(r.Context(), a.ID),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"articles": enriched})
}

func (s *Service) HandleGetArticleDetail(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	article, err := s.queries.GetArticleByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "article not found")
		return
	}
	report, _ := s.queries.GetResearchReportByTopicID(r.Context(), article.TopicID)
	reviews, _ := s.queries.ListQAReviewsByArticle(r.Context(), article.ID)
	versions, _ := s.queries.ListArticleVersions(r.Context(), article.ID)
	extra := s.loadArticleExtraMeta(r.Context(), article.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"article": enrichedArticleDetail{
			Article:          article,
			articleExtraMeta: extra,
		},
		"research_report": report,
		"qa_reviews":      reviews,
		"versions":        versions,
	})
}

type updateArticleRequest struct {
	Slug             *string             `json:"slug"`
	Title            *string             `json:"title"`
	MetaTitle        *string             `json:"meta_title"`
	MetaDescription  *string             `json:"meta_description"`
	DirectAnswer     *string             `json:"direct_answer"`
	ScopeLimitations *string             `json:"scope_limitations"`
	BodyMarkdown     *string             `json:"body_markdown"`
	FAQs             *[]ai.FAQItem       `json:"faqs"`
	References       *[]ai.ReferenceItem `json:"references"`
	AffiliateTools   *[]ai.AffiliateTool `json:"affiliate_tools"`
	Tags             *[]string           `json:"tags"`
}

func (s *Service) HandleUpdateArticle(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	existing, err := s.queries.GetArticleByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "article not found")
		return
	}
	var req updateArticleRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	params := sqlc.UpdateArticleContentParams{
		ID:                 id,
		Slug:               existing.Slug,
		Title:              existing.Title,
		MetaTitle:          existing.MetaTitle,
		MetaDescription:    existing.MetaDescription,
		DirectAnswer:       existing.DirectAnswer,
		ScopeLimitations:   existing.ScopeLimitations,
		BodyMarkdown:       existing.BodyMarkdown,
		FaqJson:            existing.FaqJson,
		ReferencesJson:     existing.ReferencesJson,
		AffiliateToolsJson: existing.AffiliateToolsJson,
		Tags:               existing.Tags,
	}
	if req.Slug != nil && strings.TrimSpace(*req.Slug) != "" {
		params.Slug = strings.TrimSpace(*req.Slug)
	}
	if req.Title != nil && strings.TrimSpace(*req.Title) != "" {
		params.Title = strings.TrimSpace(*req.Title)
	}
	if req.MetaTitle != nil {
		params.MetaTitle = strings.TrimSpace(*req.MetaTitle)
	}
	if req.MetaDescription != nil {
		params.MetaDescription = strings.TrimSpace(*req.MetaDescription)
	}
	if req.DirectAnswer != nil {
		params.DirectAnswer = strings.TrimSpace(*req.DirectAnswer)
	}
	if req.ScopeLimitations != nil {
		params.ScopeLimitations = strings.TrimSpace(*req.ScopeLimitations)
	}
	if req.BodyMarkdown != nil {
		params.BodyMarkdown = *req.BodyMarkdown
	}
	if req.FAQs != nil {
		params.FaqJson, _ = json.Marshal(*req.FAQs)
	}
	if req.References != nil {
		params.ReferencesJson, _ = json.Marshal(*req.References)
	}
	if req.AffiliateTools != nil {
		params.AffiliateToolsJson, _ = json.Marshal(*req.AffiliateTools)
	}
	if req.Tags != nil {
		params.Tags = normalizeTags(*req.Tags)
	}

	updated, err := s.queries.UpdateArticleContent(r.Context(), params)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to update article")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"article": updated})
}

func (s *Service) HandleRunQA(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	article, qa, err := s.ReRunQA(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"article": article, "qa": qa})
}

type approveArticleRequest struct {
	Checklist       HumanChecklist    `json:"checklist"`
	ClaimChecks     []HumanClaimCheck `json:"claim_checks"`
	ReviewerMinutes int32             `json:"reviewer_minutes"`
}

func (s *Service) HandleApproveArticle(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid article id")
		return
	}
	var req approveArticleRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<18)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.ReviewerMinutes < 0 {
		writeJSONError(w, http.StatusBadRequest, "reviewer_minutes must be >= 0")
		return
	}

	article, err := s.queries.GetArticleByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "article not found")
		return
	}

	// Enforce zero unresolved blocking flags before allowing human approval / indexing.
	extra := s.loadArticleExtraMeta(r.Context(), id)
	if extra.UnresolvedBlockingFlags > 0 {
		writeJSONError(w, http.StatusConflict, fmt.Sprintf("Bài viết còn %d cờ kiểm chứng chưa xử lý (trích dẫn không khớp hoặc bỏ sót khuyến nghị nguồn) — không thể duyệt.", extra.UnresolvedBlockingFlags))
		return
	}

	// Require the 3 most important claims ("quote found in source") to be checked whenever a claim map exists
	// (or claim_checks are submitted). Fall back to legacy 4-item checklist only for legacy tests without claims.
	if len(extra.ClaimMapJSON) > 0 || len(req.ClaimChecks) > 0 {
		if !ClaimChecksComplete(req.ClaimChecks, extra.ClaimMapJSON) {
			writeJSONError(w, http.StatusBadRequest, "Phải tick xác nhận đủ 3 luận điểm quan trọng nhất («quote found in source») trước khi duyệt lập chỉ mục.")
			return
		}
		// Mark human checklist complete as well for publishing compatibility.
		req.Checklist = HumanChecklist{
			SourcesVerified:   true,
			NoFakeTesting:     true,
			NaturalVietnamese: true,
			ScopeVerified:     true,
		}
	} else if !req.Checklist.IsComplete() {
		writeJSONError(w, http.StatusBadRequest, "Vui lòng chạy QA nâng cao để tạo 3 luận điểm kiểm chứng (hoặc xác nhận đủ checklist) trước khi duyệt.")
		return
	}

	// Ensure deterministic QA passes on current content before allowing human sign-off.
	report, err := s.queries.GetResearchReportByTopicID(r.Context(), article.TopicID)
	if err != nil {
		writeJSONError(w, http.StatusConflict, "research report missing")
		return
	}
	var sources []ai.ResearchSource
	var refs []ai.ReferenceItem
	_ = json.Unmarshal(report.SourcesJson, &sources)
	_ = json.Unmarshal(article.ReferencesJson, &refs)
	qa := RunDeterministicQA(article.DirectAnswer, article.ScopeLimitations, article.BodyMarkdown, refs, sources)
	if !qa.Passed {
		writeJSONError(w, http.StatusConflict, "deterministic QA failed: "+qa.RevisionRequest)
		return
	}

	var reviewerID pgtype.UUID
	if admin, ok := auth.FromContext(r.Context()); ok {
		reviewerID = pgtype.UUID{Bytes: admin.ID, Valid: true}
	}
	checkBytes, _ := json.Marshal(req.Checklist)
	claimCheckBytes, _ := json.Marshal(req.ClaimChecks)

	wasPublished := article.Status == "published"
	approved, err := s.queries.ApproveArticleHumanReview(r.Context(), sqlc.ApproveArticleHumanReviewParams{
		ID:                 id,
		HumanChecklistJson: checkBytes,
		ReviewerID:         reviewerID,
		ReviewerMinutes:    req.ReviewerMinutes,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to approve article")
		return
	}

	// Switch index_status -> 'index'. If the article was already auto-published as noindex (or reverted by an error report),
	// keep status = 'published' so it switches live from noindex -> index immediately!
	nextStatus := approved.Status
	if wasPublished {
		nextStatus = "published"
	}
	if s.pool != nil {
		_, _ = s.pool.Exec(r.Context(), `
			UPDATE articles
			SET status = $2,
			    index_status = 'index',
			    human_claim_checks_json = $3,
			    updated_at = NOW()
			WHERE id = $1
		`, id, nextStatus, claimCheckBytes)
		approved.Status = nextStatus
	}
	if s.revalidator != nil {
		s.revalidator.RevalidateArticlePath(r.Context(), article.ClusterID, article.Slug)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"article": enrichedArticleDetail{
			Article:          approved,
			articleExtraMeta: s.loadArticleExtraMeta(r.Context(), id),
		},
	})
}

func (s *Service) HandleListPrompts(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	prompts, err := s.queries.ListPromptVersionsBySite(r.Context(), siteRow.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load prompts")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prompts": prompts})
}

type createPromptRequest struct {
	Stage         string `json:"stage"`
	ModelProvider string `json:"model_provider"`
	ModelName     string `json:"model_name"`
	SystemPrompt  string `json:"system_prompt"`
}

func (s *Service) HandleCreatePromptVersion(w http.ResponseWriter, r *http.Request) {
	var req createPromptRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	stage := strings.ToLower(strings.TrimSpace(req.Stage))
	switch stage {
	case "query_mapping", "scoring_classifiers", "research", "draft", "qa":
	default:
		writeJSONError(w, http.StatusBadRequest, "stage must be query_mapping, scoring_classifiers, research, draft, or qa")
		return
	}
	provider := strings.ToLower(strings.TrimSpace(req.ModelProvider))
	if provider != "mock" && provider != "openai" && provider != "anthropic" && provider != "gemini" {
		writeJSONError(w, http.StatusBadRequest, "model_provider must be mock, openai, anthropic, or gemini")
		return
	}
	modelName := strings.TrimSpace(req.ModelName)
	sysPrompt := strings.TrimSpace(req.SystemPrompt)
	if modelName == "" || sysPrompt == "" {
		writeJSONError(w, http.StatusBadRequest, "model_name and system_prompt are required")
		return
	}

	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}

	tx, err := s.pool.Begin(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "begin tx failed")
		return
	}
	defer tx.Rollback(r.Context())
	qtx := s.queries.WithTx(tx)

	nextVer, err := qtx.NextPromptVersionNumber(r.Context(), sqlc.NextPromptVersionNumberParams{
		SiteID: siteRow.ID, Stage: stage,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to get next prompt version")
		return
	}
	if err := qtx.DeactivatePromptsForStage(r.Context(), sqlc.DeactivatePromptsForStageParams{
		SiteID: siteRow.ID, Stage: stage,
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to deactivate previous prompts")
		return
	}
	created, err := qtx.CreatePromptVersion(r.Context(), sqlc.CreatePromptVersionParams{
		SiteID:        siteRow.ID,
		Stage:         stage,
		Version:       nextVer,
		ModelProvider: provider,
		ModelName:     modelName,
		SystemPrompt:  sysPrompt,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to create prompt version")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "commit failed")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"prompt": created})
}

func extractArticleTags(canonicalVI, clusterSlug string) []string {
	candidates := []string{clusterSlug}
	lower := strings.ToLower(canonicalVI)
	for _, kw := range []string{"spf", "dkim", "dmarc", "gmail", "google-workspace", "cloudflare", "wordpress", "nginx", "mariadb", "apps-script", "google-sheets", "etsy", "shopify", "payoneer", "n8n"} {
		matchTerm := strings.ReplaceAll(kw, "-", " ")
		if strings.Contains(lower, matchTerm) {
			candidates = append(candidates, kw)
		}
	}
	return normalizeTags(candidates)
}

func normalizeTags(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, t := range raw {
		slug := strings.Trim(nonSlugRe.ReplaceAllString(scoring.NormalizeQueryKey(t), "-"), "-")
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		out = append(out, slug)
	}
	return out
}

var nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

func buildSlug(canonicalVI, suffix string) string {
	norm := scoring.NormalizeQueryKey(canonicalVI)
	slug := strings.Trim(nonSlugRe.ReplaceAllString(norm, "-"), "-")
	if len(slug) > 68 {
		slug = strings.TrimRight(slug[:68], "-")
	}
	if slug == "" {
		slug = "huong-dan"
	}
	return slug + "-" + suffix
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
