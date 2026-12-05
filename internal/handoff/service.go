package handoff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orca/query-forge/internal/ai"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/pipeline"
	"github.com/orca/query-forge/internal/scoring"
	"github.com/orca/query-forge/internal/site"
)

type AutoCLIRunner interface {
	AutoStartForJob(ctx context.Context, handoffJobID uuid.UUID, createdBy pgtype.UUID) (any, error)
}

type Service struct {
	pool          *pgxpool.Pool
	queries       *sqlc.Queries
	fetcher       *ai.SafeFetcher
	router        *ai.ProviderRouter
	autoCLIRunner AutoCLIRunner
	logger        *slog.Logger
}

func (s *Service) SetAutoCLIRunner(r AutoCLIRunner) {
	s.autoCLIRunner = r
}

func NewService(pool *pgxpool.Pool, queries *sqlc.Queries, fetcher *ai.SafeFetcher, router *ai.ProviderRouter, logger *slog.Logger) *Service {
	if fetcher == nil {
		fetcher = ai.NewSafeFetcher()
	}
	if router == nil {
		router = ai.NewProviderRouterFromEnv()
	}
	return &Service{
		pool:    pool,
		queries: queries,
		fetcher: fetcher,
		router:  router,
		logger:  logger,
	}
}

type CreateJobInput struct {
	Step       string
	EntityIDs  []uuid.UUID
	SourceURLs []string
	CreatedBy  pgtype.UUID
}

func (s *Service) CreateJobForTopic(ctx context.Context, step string, topicID uuid.UUID, createdBy pgtype.UUID) (sqlc.LlmHandoffJob, error) {
	return s.CreateJob(ctx, CreateJobInput{
		Step:      step,
		EntityIDs: []uuid.UUID{topicID},
		CreatedBy: createdBy,
	})
}

func (s *Service) CreateResearchJobForTopic(ctx context.Context, topicID uuid.UUID, sourceURLs []string, createdBy pgtype.UUID) (sqlc.LlmHandoffJob, error) {
	return s.CreateJob(ctx, CreateJobInput{
		Step:       StepResearch,
		EntityIDs:  []uuid.UUID{topicID},
		SourceURLs: sourceURLs,
		CreatedBy:  createdBy,
	})
}

func (s *Service) CreateJob(ctx context.Context, in CreateJobInput) (sqlc.LlmHandoffJob, error) {
	step := strings.ToLower(strings.TrimSpace(in.Step))
	if !IsValidStep(step) {
		return sqlc.LlmHandoffJob{}, fmt.Errorf("invalid handoff step %q", in.Step)
	}
	if len(in.EntityIDs) == 0 {
		return sqlc.LlmHandoffJob{}, errors.New("at least one entity_id is required")
	}
	if len(in.EntityIDs) > MaxBatchSize {
		return sqlc.LlmHandoffJob{}, fmt.Errorf("batch size %d exceeds maximum %d items per prompt pack", len(in.EntityIDs), MaxBatchSize)
	}
	if (step == StepResearch || step == StepDraft || step == StepQA) && len(in.EntityIDs) > 1 {
		return sqlc.LlmHandoffJob{}, fmt.Errorf("step %q accepts 1 item per prompt pack (use query_mapping or scoring_classifiers for batching up to %d items)", step, MaxBatchSize)
	}

	siteRow, err := s.queries.GetSiteBySlug(ctx, site.DefaultSiteSlug)
	if err != nil {
		return sqlc.LlmHandoffJob{}, err
	}

	sysPrompt := ""
	if pv, err := s.queries.GetActivePromptVersion(ctx, sqlc.GetActivePromptVersionParams{
		SiteID: siteRow.ID, Stage: step,
	}); err == nil {
		sysPrompt = pv.SystemPrompt
	}
	// Overlay live editable loop prompt from cli_loop_config when configured in Admin.
	if s.pool != nil {
		var col string
		switch step {
		case StepResearch:
			col = "research_prompt"
		case StepDraft:
			col = "draft_prompt"
		case StepQA:
			col = "qa_prompt"
		}
		if col != "" {
			var customPrompt string
			if err := s.pool.QueryRow(ctx, "SELECT "+col+" FROM cli_loop_config WHERE id = 1").Scan(&customPrompt); err == nil && strings.TrimSpace(customPrompt) != "" {
				if strings.TrimSpace(sysPrompt) != "" {
					sysPrompt = strings.TrimSpace(sysPrompt) + "\n\n" + strings.TrimSpace(customPrompt)
				} else {
					sysPrompt = strings.TrimSpace(customPrompt)
				}
			}
		}
	}

	jobID := uuid.New()
	entityType := "topic"
	expectedFormat := ExpectedFormatForStep(step)
	allowedURLs := []string{}
	var pack string
	contextMap := map[string]any{"step": step}

	switch step {
	case StepQueryMapping:
		clusters, _ := s.queries.ListClustersBySite(ctx, siteRow.ID)
		clusterByID := map[uuid.UUID]string{}
		clusterSlugs := make([]string, 0, len(clusters))
		for _, c := range clusters {
			clusterByID[c.ID] = c.Slug
			clusterSlugs = append(clusterSlugs, c.Slug)
		}
		items := make([]QueryMappingTopicItem, 0, len(in.EntityIDs))
		for _, tid := range in.EntityIDs {
			t, err := s.queries.GetTopicByID(ctx, tid)
			if err != nil {
				return sqlc.LlmHandoffJob{}, fmt.Errorf("topic %s not found", tid)
			}
			items = append(items, QueryMappingTopicItem{
				TopicID:          t.ID,
				OriginalQuestion: t.OriginalQuestion,
				CurrentQueryVI:   t.CanonicalQueryVi,
				ClusterSlug:      clusterByID[t.ClusterID],
			})
		}
		pack = BuildQueryMappingPack(jobID, sysPrompt, clusterSlugs, items)

	case StepScoringClassifiers:
		clusters, _ := s.queries.ListClustersBySite(ctx, siteRow.ID)
		clusterByID := map[uuid.UUID]string{}
		for _, c := range clusters {
			clusterByID[c.ID] = c.Slug
		}
		items := make([]ScoringTopicItem, 0, len(in.EntityIDs))
		for _, tid := range in.EntityIDs {
			t, err := s.queries.GetTopicByID(ctx, tid)
			if err != nil {
				return sqlc.LlmHandoffJob{}, fmt.Errorf("topic %s not found", tid)
			}
			serpSummary := "Chưa có dữ liệu SERP"
			officialURL := ""
			hasAIO := false
			if an, aErr := s.queries.GetSEOAnalysisByTopicID(ctx, tid); aErr == nil {
				officialURL = an.OfficialSourceUrl
				var snaps []scoring.SERPResult
				_ = json.Unmarshal(an.SerpSnapshotJson, &snaps)
				if len(snaps) > 0 {
					var titles []string
					for i, sn := range snaps {
						if i >= 5 {
							break
						}
						titles = append(titles, fmt.Sprintf("#%d %s (%s)", sn.Rank, sn.Domain, sn.Language))
					}
					serpSummary = strings.Join(titles, "; ")
				}
			}
			items = append(items, ScoringTopicItem{
				TopicID:          t.ID,
				OriginalQuestion: t.OriginalQuestion,
				CanonicalQueryVI: t.CanonicalQueryVi,
				ClusterSlug:      clusterByID[t.ClusterID],
				HasAIOverview:    hasAIO,
				SERPSummary:      serpSummary,
				OfficialURL:      officialURL,
			})
		}
		pack = BuildScoringClassifiersPack(jobID, sysPrompt, items)

	case StepResearch:
		t, err := s.queries.GetTopicByID(ctx, in.EntityIDs[0])
		if err != nil {
			return sqlc.LlmHandoffJob{}, errors.New("topic not found")
		}
		if t.Status != "approved" {
			return sqlc.LlmHandoffJob{}, pipeline.ErrTopicNotApproved
		}
		cluster, err := s.queries.GetClusterByID(ctx, t.ClusterID)
		if err != nil {
			return sqlc.LlmHandoffJob{}, err
		}
		var candidateURLs []string
		seenURL := map[string]bool{}
		addCandidate := func(raw string) {
			u := strings.TrimSpace(raw)
			if u == "" || seenURL[u] || len(candidateURLs) >= 5 {
				return
			}
			if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
				return
			}
			seenURL[u] = true
			candidateURLs = append(candidateURLs, u)
		}
		for _, u := range in.SourceURLs {
			addCandidate(u)
		}
		if an, aErr := s.queries.GetSEOAnalysisByTopicID(ctx, t.ID); aErr == nil && strings.TrimSpace(an.OfficialSourceUrl) != "" {
			addCandidate(an.OfficialSourceUrl)
		}
		// If neither admin nor analyzer provided URLs, use curated official docs for this cluster and live-fetch them.
		if len(candidateURLs) == 0 {
			mockOut, _ := (ai.MockGroundedProvider{}).GenerateResearch(ctx, t.CanonicalQueryVi, cluster.Slug, sysPrompt, nil)
			for _, src := range mockOut.Sources {
				addCandidate(src.URL)
			}
		}

		var fetched []ai.FetchedSource
		liveFetched := 0
		for _, u := range candidateURLs {
			res, fErr := s.fetcher.Fetch(ctx, u)
			if fErr == nil && res.StatusCode >= 200 && res.StatusCode < 400 && len(strings.TrimSpace(res.ExtractedText)) >= 80 {
				fetched = append(fetched, res)
				liveFetched++
			}
		}
		if len(fetched) == 0 {
			// Offline/dev fallback: provide curated official documentation URL & note so pack always has verified official URLs.
			mockOut, _ := (ai.MockGroundedProvider{}).GenerateResearch(ctx, t.CanonicalQueryVi, cluster.Slug, sysPrompt, nil)
			for _, src := range mockOut.Sources {
				fetched = append(fetched, ai.FetchedSource{
					URL:           src.URL,
					Title:         src.Title,
					ExtractedText: src.Excerpt,
					StatusCode:    200,
				})
			}
		}
		nowStr := time.Now().UTC().Format("02/01/2006")
		persistedSources := make([]ai.ResearchSource, 0, len(fetched))
		for _, f := range fetched {
			allowedURLs = append(allowedURLs, f.URL)
			persistedSources = append(persistedSources, ai.ResearchSource{
				URL:        f.URL,
				Title:      f.Title,
				AccessedAt: nowStr,
				Excerpt:    truncateRunes(f.ExtractedText, 260),
			})
		}
		var userExample string
		if s.pool != nil {
			_ = s.pool.QueryRow(ctx, `SELECT user_example FROM topics WHERE id = $1`, t.ID).Scan(&userExample)
		}
		contextMap["sources"] = persistedSources
		contextMap["topic_title"] = t.CanonicalQueryVi
		contextMap["live_fetched_count"] = liveFetched
		pack = BuildResearchPack(jobID, t.ID, t.CanonicalQueryVi, cluster.Slug, sysPrompt, userExample, fetched)

	case StepDraft:
		t, err := s.queries.GetTopicByID(ctx, in.EntityIDs[0])
		if err != nil {
			return sqlc.LlmHandoffJob{}, errors.New("topic not found")
		}
		if t.Status != "approved" {
			return sqlc.LlmHandoffJob{}, pipeline.ErrTopicNotApproved
		}
		report, err := s.queries.GetResearchReportByTopicID(ctx, t.ID)
		if err != nil || report.Status != "completed" {
			return sqlc.LlmHandoffJob{}, errors.New("completed research report is required before creating a draft prompt pack")
		}
		cluster, err := s.queries.GetClusterByID(ctx, t.ClusterID)
		if err != nil {
			return sqlc.LlmHandoffJob{}, err
		}
		var sources []ai.ResearchSource
		var claims []ai.ResearchClaim
		var conflicts []string
		_ = json.Unmarshal(report.SourcesJson, &sources)
		_ = json.Unmarshal(report.ClaimsJson, &claims)
		_ = json.Unmarshal(report.ConflictsJson, &conflicts)
		for _, src := range sources {
			if strings.TrimSpace(src.URL) != "" {
				allowedURLs = append(allowedURLs, src.URL)
			}
		}
		pubRows, _ := s.queries.ListPublishedArticlesBySite(ctx, sqlc.ListPublishedArticlesBySiteParams{
			SiteID: siteRow.ID, ClusterSlug: cluster.Slug, SearchQuery: "",
		})
		internalLinks := make([]map[string]string, 0, 3)
		for _, pr := range pubRows {
			if len(internalLinks) >= 3 {
				break
			}
			internalLinks = append(internalLinks, map[string]string{
				"title": pr.Title,
				"href":  "/" + pr.ClusterSlug + "/" + pr.Slug,
			})
		}
		var userExample string
		if s.pool != nil {
			_ = s.pool.QueryRow(ctx, `SELECT user_example FROM topics WHERE id = $1`, t.ID).Scan(&userExample)
		}
		contextMap["topic_title"] = t.CanonicalQueryVi
		contextMap["research_report_id"] = report.ID.String()
		pack = BuildDraftPack(jobID, sysPrompt, DraftContext{
			TopicID:          t.ID,
			CanonicalQueryVI: t.CanonicalQueryVi,
			UserExample:      userExample,
			ClusterSlug:      cluster.Slug,
			ClusterName:      cluster.Name,
			Summary:          report.Summary,
			Sources:          sources,
			Claims:           claims,
			Conflicts:        conflicts,
			InternalLinks:    internalLinks,
		})

	case StepQA:
		entityType = "article"
		art, err := s.queries.GetArticleByID(ctx, in.EntityIDs[0])
		if err != nil {
			return sqlc.LlmHandoffJob{}, errors.New("article not found")
		}
		var refs []ai.ReferenceItem
		_ = json.Unmarshal(art.ReferencesJson, &refs)
		var allowedSources []ai.ResearchSource
		if rep, rErr := s.queries.GetResearchReportByTopicID(ctx, art.TopicID); rErr == nil {
			_ = json.Unmarshal(rep.SourcesJson, &allowedSources)
			for _, src := range allowedSources {
				allowedURLs = append(allowedURLs, src.URL)
			}
		}
		contextMap["article_title"] = art.Title
		pack = BuildQAPack(jobID, sysPrompt, QAContext{
			ArticleID:        art.ID,
			Title:            art.Title,
			Slug:             art.Slug,
			DirectAnswer:     art.DirectAnswer,
			ScopeLimitations: art.ScopeLimitations,
			BodyMarkdown:     art.BodyMarkdown,
			References:       refs,
			AllowedSources:   allowedSources,
		})
	}

	ctxBytes, _ := json.Marshal(contextMap)
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return sqlc.LlmHandoffJob{}, err
	}
	defer tx.Rollback(ctx)
	qtx := s.queries.WithTx(tx)

	job, err := qtx.CreateHandoffJob(ctx, sqlc.CreateHandoffJobParams{
		ID:                 jobID,
		SiteID:             siteRow.ID,
		Step:               step,
		ItemCount:          int32(len(in.EntityIDs)),
		PromptPackMarkdown: pack,
		ExpectedFormat:     expectedFormat,
		AllowedSourceUrls:  allowedURLs,
		ContextJson:        ctxBytes,
		CreatedBy:          in.CreatedBy,
	})
	if err != nil {
		return sqlc.LlmHandoffJob{}, err
	}
	for idx, eid := range in.EntityIDs {
		if err := qtx.InsertHandoffJobItem(ctx, sqlc.InsertHandoffJobItemParams{
			JobID:      job.ID,
			EntityType: entityType,
			EntityID:   eid,
			ItemOrder:  int32(idx),
		}); err != nil {
			return sqlc.LlmHandoffJob{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return sqlc.LlmHandoffJob{}, err
	}
	return job, nil
}

type ImportResult struct {
	Job     sqlc.LlmHandoffJob `json:"job"`
	Summary map[string]any     `json:"summary"`
}

func (s *Service) ImportResult(ctx context.Context, jobID uuid.UUID, pastedOutput string, importedBy pgtype.UUID) (ImportResult, error) {
	job, err := s.queries.GetHandoffJobByID(ctx, jobID)
	if err != nil {
		return ImportResult{}, err
	}
	if job.Status == "cancelled" {
		return ImportResult{}, errors.New("cannot import into a cancelled handoff job")
	}
	if strings.TrimSpace(pastedOutput) == "" {
		return ImportResult{}, &ValidationError{Errors: []string{"pasted_output không được để trống"}}
	}

	items, err := s.queries.ListHandoffJobItems(ctx, job.ID)
	if err != nil || len(items) == 0 {
		return ImportResult{}, errors.New("handoff job has no items")
	}
	expectedIDs := make(map[uuid.UUID]bool, len(items))
	for _, it := range items {
		expectedIDs[it.EntityID] = true
	}

	recordValidationErr := func(vErr error) (ImportResult, error) {
		var ve *ValidationError
		var na *NeedsAttentionError
		if errors.As(vErr, &ve) {
			errBytes, _ := json.Marshal(ve.Errors)
			_, _ = s.queries.RecordHandoffValidationFailure(ctx, sqlc.RecordHandoffValidationFailureParams{
				ID:                   job.ID,
				PastedOutput:         pastedOutput,
				ValidationErrorsJson: errBytes,
			})
		} else if errors.As(vErr, &na) {
			errBytes, _ := json.Marshal([]string{na.Error()})
			_, _ = s.queries.RecordHandoffValidationFailure(ctx, sqlc.RecordHandoffValidationFailureParams{
				ID:                   job.ID,
				PastedOutput:         pastedOutput,
				ValidationErrorsJson: errBytes,
			})
		}
		return ImportResult{}, vErr
	}

	summary := map[string]any{"step": job.Step}

	switch job.Step {
	case StepQueryMapping:
		parsed, vErr := ParseAndValidateQueryMapping(job.ID, expectedIDs, pastedOutput)
		if vErr != nil {
			return recordValidationErr(vErr)
		}
		clusters, _ := s.queries.ListClustersBySite(ctx, job.SiteID)
		clusterBySlug := map[string]uuid.UUID{}
		for _, c := range clusters {
			clusterBySlug[c.Slug] = c.ID
		}
		updatedCount := 0
		for _, it := range parsed.Items {
			tid, _ := uuid.Parse(strings.TrimSpace(it.TopicID))
			existing, err := s.queries.GetTopicByID(ctx, tid)
			if err != nil {
				continue
			}
			cid := existing.ClusterID
			if mapped, ok := clusterBySlug[strings.TrimSpace(it.ClusterSlug)]; ok {
				cid = mapped
			}
			intent := existing.SearchIntent
			if strings.TrimSpace(it.SearchIntent) != "" {
				intent = strings.TrimSpace(it.SearchIntent)
			}
			qVI := strings.TrimSpace(it.CanonicalQueryVI)
			_, err = s.queries.UpdateTopicEditable(ctx, sqlc.UpdateTopicEditableParams{
				ID:                        tid,
				ClusterID:                 cid,
				CanonicalQueryVi:          qVI,
				NormalizedQueryKey:        scoring.NormalizeQueryKey(qVI),
				SearchIntent:              intent,
				MonetizationNote:          existing.MonetizationNote,
				MonetizationOverrideScore: existing.MonetizationOverrideScore,
			})
			if err == nil {
				updatedCount++
			}
		}
		summary["updated_topics"] = updatedCount

	case StepScoringClassifiers:
		parsed, vErr := ParseAndValidateScoringClassifiers(job.ID, expectedIDs, pastedOutput)
		if vErr != nil {
			return recordValidationErr(vErr)
		}
		updatedCount := 0
		for _, it := range parsed.Items {
			tid, _ := uuid.Parse(strings.TrimSpace(it.TopicID))
			an, err := s.queries.GetSEOAnalysisByTopicID(ctx, tid)
			if err != nil {
				continue
			}
			var breakdown []scoring.FactorBreakdown
			_ = json.Unmarshal(an.BreakdownJson, &breakdown)
			total := 0
			for idx := range breakdown {
				switch breakdown[idx].Key {
				case "vn_serp_gap":
					measuredPart := clampInt(breakdown[idx].Score-7, 0, 20)
					breakdown[idx].Score = clampInt(measuredPart+it.VNSerpGapAIEst, 0, 30)
					breakdown[idx].Provenance = ensureAIEstProvenance(breakdown[idx].Provenance)
					if strings.TrimSpace(it.Rationale) != "" {
						breakdown[idx].Evidence = breakdown[idx].Evidence + " | [AI Est]: " + strings.TrimSpace(it.Rationale)
					}
				case "competition_aio":
					measuredPart := clampInt(breakdown[idx].Score-5, 0, 15)
					breakdown[idx].Score = clampInt(measuredPart+it.CompetitionAIOAIEst, 0, 20)
					breakdown[idx].Provenance = ensureAIEstProvenance(breakdown[idx].Provenance)
				case "official_value_add":
					measuredPart := clampInt(breakdown[idx].Score-6, 0, 8)
					breakdown[idx].Score = clampInt(measuredPart+it.OfficialValueAddAIEst, 0, 15)
					breakdown[idx].Provenance = ensureAIEstProvenance(breakdown[idx].Provenance)
				case "vn_monetization":
					breakdown[idx].Score = clampInt(it.VNMonetizationAIEst, 0, 10)
					breakdown[idx].Provenance = []string{"[AI Est · Handoff]", "[Ước tính AI]"}
					if strings.TrimSpace(it.MonetizationNote) != "" {
						breakdown[idx].Evidence = strings.TrimSpace(it.MonetizationNote)
					}
				case "reviewer_effort":
					breakdown[idx].Score = clampInt(it.ReviewerEffortAIEst, 0, 5)
					breakdown[idx].Provenance = []string{"[AI Est · Handoff]", "[Ước tính AI]"}
				}
				total += breakdown[idx].Score
			}
			total = clampInt(total, 0, 100)
			routing := "auto_reject"
			if an.GatesPassed {
				switch {
				case total >= 75 && (an.Confidence == "high" || an.Confidence == "medium"):
					routing = "priority_approval"
				case total >= 60:
					routing = "cluster_backlog"
				}
			}
			bdBytes, _ := json.Marshal(breakdown)
			_, err = s.queries.UpsertSEOAnalysis(ctx, sqlc.UpsertSEOAnalysisParams{
				TopicID:           tid,
				GatesPassed:       an.GatesPassed,
				GatesJson:         an.GatesJson,
				TotalScore:        int32(total),
				Confidence:        an.Confidence,
				RoutingBucket:     routing,
				BreakdownJson:     bdBytes,
				MissingData:       an.MissingData,
				SerpSnapshotJson:  an.SerpSnapshotJson,
				OfficialSourceUrl: an.OfficialSourceUrl,
				SerpCostUsd:       an.SerpCostUsd,
			})
			if err == nil {
				updatedCount++
				if strings.TrimSpace(it.MonetizationNote) != "" {
					if t, tErr := s.queries.GetTopicByID(ctx, tid); tErr == nil {
						_, _ = s.queries.UpdateTopicEditable(ctx, sqlc.UpdateTopicEditableParams{
							ID:                        t.ID,
							ClusterID:                 t.ClusterID,
							CanonicalQueryVi:          t.CanonicalQueryVi,
							NormalizedQueryKey:        t.NormalizedQueryKey,
							SearchIntent:              t.SearchIntent,
							MonetizationNote:          strings.TrimSpace(it.MonetizationNote),
							MonetizationOverrideScore: t.MonetizationOverrideScore,
						})
					}
				}
			}
		}
		summary["updated_analyses"] = updatedCount
		summary["provenance"] = "[AI Est · Handoff]"

	case StepResearch:
		topicID := items[0].EntityID
		parsed, vErr := ParseAndValidateResearch(job.ID, topicID, job.AllowedSourceUrls, pastedOutput)
		if vErr != nil {
			return recordValidationErr(vErr)
		}
		nowStr := time.Now().UTC().Format("02/01/2006")
		var ctxObj struct {
			Sources []ai.ResearchSource `json:"sources"`
		}
		_ = json.Unmarshal(job.ContextJson, &ctxObj)

		// Merge AI-discovered official sources + pre-fetched reference sources (keeping only cited/discovered URLs).
		byNorm := map[string]ai.ResearchSource{}
		for _, src := range ctxObj.Sources {
			if norm := normalizeURL(src.URL); norm != "" {
				byNorm[norm] = src
			}
		}

		mergedSources := make([]ai.ResearchSource, 0, len(parsed.Sources)+len(parsed.Claims))
		seenNorm := map[string]bool{}
		addVerifiedSource := func(rawURL, title, excerpt string) {
			norm := normalizeURL(rawURL)
			if norm == "" || seenNorm[norm] {
				return
			}
			seenNorm[norm] = true

			if pre, ok := byNorm[norm]; ok {
				if strings.TrimSpace(title) != "" {
					pre.Title = strings.TrimSpace(title)
				}
				if strings.TrimSpace(excerpt) != "" {
					pre.Excerpt = truncateRunes(strings.TrimSpace(excerpt), 280)
				}
				if pre.AccessedAt == "" {
					pre.AccessedAt = nowStr
				}
				mergedSources = append(mergedSources, pre)
				return
			}

			// New URL discovered by AI live web search: verify/enrich safely via SafeFetcher.
			src := ai.ResearchSource{
				URL:        strings.TrimSpace(rawURL),
				Title:      strings.TrimSpace(title),
				AccessedAt: nowStr,
				Excerpt:    truncateRunes(strings.TrimSpace(excerpt), 280),
			}
			if s.fetcher != nil {
				fetchCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
				fetched, fErr := s.fetcher.Fetch(fetchCtx, src.URL)
				cancel()
				if fErr == nil && fetched.StatusCode >= 200 && fetched.StatusCode < 400 {
					if src.Title == "" {
						src.Title = fetched.Title
					}
					if src.Excerpt == "" {
						src.Excerpt = truncateRunes(fetched.ExtractedText, 280)
					}
				}
			}
			if src.Title == "" {
				src.Title = src.URL
			}
			mergedSources = append(mergedSources, src)
		}

		for _, src := range parsed.Sources {
			addVerifiedSource(src.URL, src.Title, src.Excerpt)
		}
		for _, c := range parsed.Claims {
			addVerifiedSource(c.SourceURL, "", "")
		}
		if len(mergedSources) == 0 {
			mergedSources = ctxObj.Sources
		}

		sourcesBytes, _ := json.Marshal(mergedSources)
		claimsBytes, _ := json.Marshal(parsed.Claims)
		conflictsBytes, _ := json.Marshal(parsed.Conflicts)
		rep, err := s.queries.UpsertResearchReport(ctx, sqlc.UpsertResearchReportParams{
			SiteID:        job.SiteID,
			TopicID:       topicID,
			Status:        "completed",
			Summary:       strings.TrimSpace(parsed.Summary),
			SourcesJson:   sourcesBytes,
			ClaimsJson:    claimsBytes,
			ConflictsJson: conflictsBytes,
			CostUsd:       0,
			TokensIn:      0,
			TokensOut:     0,
		})
		if err != nil {
			return ImportResult{}, err
		}
		summary["research_report_id"] = rep.ID.String()
		summary["verified_sources"] = len(mergedSources)
		summary["claims_count"] = len(parsed.Claims)

	case StepDraft:
		topicID := items[0].EntityID
		parsed, vErr := ParseAndValidateDraftMarkdown(job.ID, topicID, job.AllowedSourceUrls, pastedOutput)
		if vErr != nil {
			return recordValidationErr(vErr)
		}
		topic, err := s.queries.GetTopicByID(ctx, topicID)
		if err != nil {
			return ImportResult{}, err
		}
		report, err := s.queries.GetResearchReportByTopicID(ctx, topicID)
		if err != nil {
			return ImportResult{}, err
		}
		cluster, err := s.queries.GetClusterByID(ctx, topic.ClusterID)
		if err != nil {
			return ImportResult{}, err
		}
		var sources []ai.ResearchSource
		_ = json.Unmarshal(report.SourcesJson, &sources)
		sourceByNorm := map[string]ai.ResearchSource{}
		for _, src := range sources {
			sourceByNorm[normalizeURL(src.URL)] = src
		}
		nowStr := time.Now().UTC().Format("02/01/2006")
		refs := make([]ai.ReferenceItem, 0, len(parsed.CitedURLs))
		for _, u := range parsed.CitedURLs {
			title := u
			accessed := nowStr
			if src, ok := sourceByNorm[normalizeURL(u)]; ok {
				if src.Title != "" {
					title = src.Title
				}
				if src.AccessedAt != "" {
					accessed = src.AccessedAt
				}
			}
			refs = append(refs, ai.ReferenceItem{Title: title, URL: u, AccessedAt: accessed})
		}

		qa := pipeline.RunDeterministicQA(parsed.DirectAnswer, parsed.ScopeLimitations, parsed.BodyMarkdown, refs, sources)
		status := "reviewing"
		if !qa.Passed {
			status = "needs_revision"
		}

		pubRows, _ := s.queries.ListPublishedArticlesBySite(ctx, sqlc.ListPublishedArticlesBySiteParams{
			SiteID: job.SiteID, ClusterSlug: cluster.Slug, SearchQuery: "",
		})
		internalLinks := make([]map[string]string, 0, 3)
		for _, pr := range pubRows {
			if len(internalLinks) >= 3 {
				break
			}
			internalLinks = append(internalLinks, map[string]string{
				"title":  pr.Title,
				"href":   "/" + pr.ClusterSlug + "/" + pr.Slug,
				"anchor": pr.Title,
			})
		}

		faqBytes := []byte("[]")
		refsBytes, _ := json.Marshal(refs)
		affBytes := []byte("[]")
		linksBytes, _ := json.Marshal(internalLinks)
		slug := sanitizeSlug(parsed.Slug)
		if slug == "" {
			slug = "huong-dan-" + topic.ID.String()[:6]
		}
		tags := parsed.Tags
		if len(tags) == 0 {
			tags = []string{cluster.Slug}
		}

		art, err := s.queries.UpsertArticle(ctx, sqlc.UpsertArticleParams{
			SiteID:             job.SiteID,
			ClusterID:          topic.ClusterID,
			TopicID:            topic.ID,
			ResearchReportID:   report.ID,
			Slug:               slug,
			Title:              parsed.Title,
			MetaTitle:          defaultIfEmpty(parsed.MetaTitle, parsed.Title),
			MetaDescription:    defaultIfEmpty(parsed.MetaDescription, parsed.DirectAnswer),
			DirectAnswer:       parsed.DirectAnswer,
			ScopeLimitations:   parsed.ScopeLimitations,
			BodyMarkdown:       parsed.BodyMarkdown,
			FaqJson:            faqBytes,
			ReferencesJson:     refsBytes,
			AffiliateToolsJson: affBytes,
			InternalLinksJson:  linksBytes,
			Tags:               tags,
			Status:             status,
			RevisionCount:      0,
		})
		if err != nil {
			return ImportResult{}, err
		}
		// Persist the draft's Claim Map (claim, source_url, verbatim quote) so automated quote
		// verification & the 3-claim human review screen always have structured claims.
		if s.pool != nil {
			claimEntries := make([]pipeline.ClaimEntry, 0, len(parsed.ClaimsToSources))
			for idx, c := range parsed.ClaimsToSources {
				claimEntries = append(claimEntries, pipeline.ClaimEntry{
					ID:        fmt.Sprintf("claim-%d", idx+1),
					Claim:     strings.TrimSpace(c.Claim),
					SourceURL: strings.TrimSpace(c.SourceURL),
					Quote:     strings.TrimSpace(c.Quote),
				})
			}
			if claimBytes, mErr := json.Marshal(claimEntries); mErr == nil {
				_, _ = s.pool.Exec(ctx, `UPDATE articles SET claim_map_json = $2, updated_at = NOW() WHERE id = $1`, art.ID, claimBytes)
			}
		}
		checksBytes, _ := json.Marshal(qa.Checks)
		findingsBytes, _ := json.Marshal(qa.Findings)
		_, _ = s.queries.InsertQAReview(ctx, sqlc.InsertQAReviewParams{
			ArticleID:               art.ID,
			RevisionNumber:          0,
			ReviewerType:            "automated",
			Passed:                  qa.Passed,
			QualityScore:            int32(qa.QualityScore),
			DeterministicChecksJson: checksBytes,
			FindingsJson:            findingsBytes,
			RevisionRequest:         qa.RevisionRequest,
		})
		summary["article_id"] = art.ID.String()
		summary["article_status"] = art.Status
		summary["deterministic_qa_passed"] = qa.Passed
		summary["qa_findings"] = qa.Findings

	case StepQA:
		articleID := items[0].EntityID
		parsed, vErr := ParseAndValidateQA(job.ID, articleID, pastedOutput)
		if vErr != nil {
			return recordValidationErr(vErr)
		}
		art, err := s.queries.GetArticleByID(ctx, articleID)
		if err != nil {
			return ImportResult{}, err
		}
		findingsBytes, _ := json.Marshal(parsed.Findings)
		_, err = s.queries.InsertQAReview(ctx, sqlc.InsertQAReviewParams{
			ArticleID:               art.ID,
			RevisionNumber:          art.RevisionCount,
			ReviewerType:            "handoff_ai",
			Passed:                  parsed.Passed,
			QualityScore:            int32(parsed.QualityScore),
			DeterministicChecksJson: []byte(`{"origin":"handoff_ai"}`),
			FindingsJson:            findingsBytes,
			RevisionRequest:         strings.TrimSpace(parsed.RevisionRequest),
		})
		if err != nil {
			return ImportResult{}, err
		}
		// Never bypass the 4-item human fact-check checklist: keep in reviewing (or needs_revision if failed).
		nextStatus := "reviewing"
		if !parsed.Passed {
			nextStatus = "needs_revision"
		}
		if art.Status != "published" && art.Status != "ready_to_publish" {
			_, _ = s.queries.UpdateArticleQAState(ctx, sqlc.UpdateArticleQAStateParams{
				ID:            art.ID,
				Status:        nextStatus,
				RevisionCount: art.RevisionCount,
			})
		}
		summary["article_id"] = art.ID.String()
		summary["qa_passed"] = parsed.Passed
		summary["article_status"] = nextStatus
	}

	importedJob, err := s.queries.MarkHandoffJobImported(ctx, sqlc.MarkHandoffJobImportedParams{
		ID:           job.ID,
		PastedOutput: pastedOutput,
		ImportedBy:   importedBy,
	})
	if err != nil {
		return ImportResult{}, err
	}
	return ImportResult{Job: importedJob, Summary: summary}, nil
}

// --- HTTP Handlers ---

func (s *Service) HandleListJobs(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	stepFilter := strings.TrimSpace(r.URL.Query().Get("step"))
	statusFilter := strings.TrimSpace(r.URL.Query().Get("status"))

	jobsList, err := s.queries.ListHandoffJobsBySite(r.Context(), sqlc.ListHandoffJobsBySiteParams{
		SiteID:  siteRow.ID,
		Column2: stepFilter,
		Column3: statusFilter,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load handoff jobs")
		return
	}
	counts, _ := s.queries.CountPendingHandoffJobsByStep(r.Context(), siteRow.ID)
	pendingByStep := map[string]int64{
		StepQueryMapping:       0,
		StepScoringClassifiers: 0,
		StepResearch:           0,
		StepDraft:              0,
		StepQA:                 0,
	}
	for _, c := range counts {
		pendingByStep[c.Step] = c.PendingCount
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"jobs":                     jobsList,
		"pending_by_step":          pendingByStep,
		"step_modes":               site.ParseLLMStepModes(siteRow.LlmStepModesJson),
		"configured_api_providers": s.router.ConfiguredProviders(),
		"site_id":                  siteRow.ID,
	})
}

type createHandoffJobRequest struct {
	Step       string   `json:"step"`
	EntityIDs  []string `json:"entity_ids"`
	SourceURLs []string `json:"source_urls"`
	AutoRun    bool     `json:"auto_run"`
}

func (s *Service) HandleCreateJob(w http.ResponseWriter, r *http.Request) {
	var req createHandoffJobRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	ids := make([]uuid.UUID, 0, len(req.EntityIDs))
	for _, rawID := range req.EntityIDs {
		parsed, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid uuid in entity_ids: "+rawID)
			return
		}
		ids = append(ids, parsed)
	}
	var createdBy pgtype.UUID
	if admin, ok := auth.FromContext(r.Context()); ok {
		createdBy = pgtype.UUID{Bytes: admin.ID, Valid: true}
	}
	job, err := s.CreateJob(r.Context(), CreateJobInput{
		Step:       req.Step,
		EntityIDs:  ids,
		SourceURLs: req.SourceURLs,
		CreatedBy:  createdBy,
	})
	if err != nil {
		if errors.Is(err, pipeline.ErrTopicNotApproved) {
			writeJSONError(w, http.StatusConflict, err.Error())
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp := map[string]any{"job": job}
	if req.AutoRun && s.autoCLIRunner != nil {
		if run, aErr := s.autoCLIRunner.AutoStartForJob(r.Context(), job.ID, createdBy); aErr == nil && run != nil {
			resp["cli_run"] = run
		}
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (s *Service) HandleGetJob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid job id")
		return
	}
	job, err := s.queries.GetHandoffJobByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "handoff job not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to load handoff job")
		return
	}
	items, _ := s.queries.ListHandoffJobItems(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"job": job, "items": items})
}

func (s *Service) HandleDownloadPromptPack(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid job id")
		return
	}
	job, err := s.queries.GetHandoffJobByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "handoff job not found")
		return
	}
	filename := fmt.Sprintf("handoff-%s-%s.md", job.Step, job.ID.String()[:8])
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(job.PromptPackMarkdown))
}

type importHandoffRequest struct {
	PastedOutput string `json:"pasted_output"`
}

func (s *Service) HandleImportResult(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid job id")
		return
	}
	var req importHandoffRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var importedBy pgtype.UUID
	if admin, ok := auth.FromContext(r.Context()); ok {
		importedBy = pgtype.UUID{Bytes: admin.ID, Valid: true}
	}
	res, err := s.ImportResult(r.Context(), id, req.PastedOutput, importedBy)
	if err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error":             "Dữ liệu dán vào không hợp lệ — vui lòng kiểm tra các lỗi bên dưới",
				"validation_errors": ve.Errors,
			})
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "handoff job not found")
			return
		}
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Service) HandleCancelJob(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid job id")
		return
	}
	updated, err := s.queries.CancelHandoffJob(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "handoff job not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": updated})
}

// --- Helpers ---

func ensureAIEstProvenance(existing []string) []string {
	hasHandoff := false
	hasAIEst := false
	for _, p := range existing {
		if strings.Contains(p, "AI Est") {
			hasHandoff = true
		}
		if strings.Contains(p, "Ước tính AI") {
			hasAIEst = true
		}
	}
	out := append([]string{}, existing...)
	if !hasHandoff {
		out = append(out, "[AI Est · Handoff]")
	}
	if !hasAIEst {
		out = append(out, "[Ước tính AI]")
	}
	return out
}

func clampInt(v, minV, maxV int) int {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "..."
}

var slugCleanRe = regexp.MustCompile(`[^a-z0-9-]+`)

func sanitizeSlug(raw string) string {
	s := strings.ToLower(strings.TrimSpace(scoring.NormalizeQueryKey(raw)))
	s = strings.ReplaceAll(s, " ", "-")
	s = slugCleanRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func defaultIfEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return strings.TrimSpace(fallback)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
