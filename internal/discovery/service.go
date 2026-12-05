package discovery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/db/sqlc"
	"github.com/orca/query-forge/internal/jobs"
	"github.com/orca/query-forge/internal/scoring"
	"github.com/orca/query-forge/internal/site"
)

type CollectSourceArgs struct {
	SourceID uuid.UUID `json:"source_id"`
}

func (CollectSourceArgs) Kind() string { return "discovery.collect" }

func (CollectSourceArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.DefaultQueue, MaxAttempts: 3}
}

type AnalyzeTopicArgs struct {
	TopicID uuid.UUID `json:"topic_id"`
}

func (AnalyzeTopicArgs) Kind() string { return "discovery.analyze_topic" }

func (AnalyzeTopicArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.DefaultQueue, MaxAttempts: 3}
}

type PurgeExpiredRawArgs struct{}

func (PurgeExpiredRawArgs) Kind() string { return "discovery.purge_expired_raw" }

func (PurgeExpiredRawArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.DefaultQueue, MaxAttempts: 2}
}

type ClusterClassifier interface {
	ClassifyClusterSlug(ctx context.Context, question, userExample string, clusters map[string]string) (string, bool)
}

type Service struct {
	pool              *pgxpool.Pool
	queries           *sqlc.Queries
	riverClient       *river.Client[pgx.Tx]
	adapters          map[string]Adapter
	serpProvider      scoring.SERPProvider
	clusterClassifier ClusterClassifier
	logger            *slog.Logger
}

func (s *Service) SetClusterClassifier(c ClusterClassifier) {
	s.clusterClassifier = c
}

func NewService(pool *pgxpool.Pool, queries *sqlc.Queries, riverClient *river.Client[pgx.Tx], serpProvider scoring.SERPProvider, logger *slog.Logger) *Service {
	if serpProvider == nil {
		login := strings.TrimSpace(os.Getenv("DATAFORSEO_LOGIN"))
		pass := strings.TrimSpace(os.Getenv("DATAFORSEO_PASSWORD"))
		if login != "" && pass != "" {
			serpProvider = &scoring.DataForSEOSERPProvider{Login: login, Password: pass}
		} else {
			serpProvider = scoring.MockSERPProvider{}
		}
	}

	adapters := map[string]Adapter{
		"dataforseo_vn": &DataForSEOVNAdapter{
			Login:    strings.TrimSpace(os.Getenv("DATAFORSEO_LOGIN")),
			Password: strings.TrimSpace(os.Getenv("DATAFORSEO_PASSWORD")),
		},
		"stackexchange": &StackExchangeAdapter{APIKey: strings.TrimSpace(os.Getenv("STACKEXCHANGE_API_KEY"))},
		"github":        &GitHubAdapter{Token: strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))},
		"youtube":       &YouTubeAdapter{APIKey: strings.TrimSpace(os.Getenv("YOUTUBE_API_KEY"))},
	}

	return &Service{
		pool:         pool,
		queries:      queries,
		riverClient:  riverClient,
		adapters:     adapters,
		serpProvider: serpProvider,
		logger:       logger,
	}
}

func (s *Service) RegisterWorkers(workers *river.Workers) {
	river.AddWorker(workers, &collectWorker{svc: s})
	river.AddWorker(workers, &analyzeWorker{svc: s})
	river.AddWorker(workers, &purgeExpiredRawWorker{svc: s})
}

type collectWorker struct {
	river.WorkerDefaults[CollectSourceArgs]
	svc *Service
}

func (w *collectWorker) Work(ctx context.Context, job *river.Job[CollectSourceArgs]) error {
	_, err := w.svc.RunCollection(ctx, job.Args.SourceID)
	return err
}

type analyzeWorker struct {
	river.WorkerDefaults[AnalyzeTopicArgs]
	svc *Service
}

func (w *analyzeWorker) Work(ctx context.Context, job *river.Job[AnalyzeTopicArgs]) error {
	_, err := w.svc.AnalyzeTopic(ctx, job.Args.TopicID)
	return err
}

type purgeExpiredRawWorker struct {
	river.WorkerDefaults[PurgeExpiredRawArgs]
	svc *Service
}

func (w *purgeExpiredRawWorker) Work(ctx context.Context, _ *river.Job[PurgeExpiredRawArgs]) error {
	_, err := w.svc.PurgeExpiredRawExcerpts(ctx)
	return err
}

func (s *Service) PurgeExpiredRawExcerpts(ctx context.Context) (int64, error) {
	n, err := s.queries.PurgeExpiredRawExcerpts(ctx)
	if err != nil {
		return 0, err
	}
	if n > 0 && s.logger != nil {
		s.logger.Info("purged_expired_raw_excerpts", "count", n)
	}
	return n, nil
}

func (s *Service) RunCollection(ctx context.Context, sourceID uuid.UUID) (int, error) {
	src, err := s.queries.GetSourceByID(ctx, sourceID)
	if err != nil {
		return 0, err
	}
	if err := ValidateSourceEnablement(src.RequiresCommercialLicense, src.CommercialLicenseConfirmed, src.IsEnabled); err != nil {
		return 0, err
	}
	if !src.IsEnabled {
		return 0, errors.New("source is disabled")
	}
	adapter, ok := s.adapters[src.Platform]
	if !ok {
		return 0, fmt.Errorf("no automated adapter for platform %q", src.Platform)
	}

	var cfg map[string]any
	_ = json.Unmarshal(src.ConfigJson, &cfg)

	items, err := adapter.Collect(ctx, cfg)
	if err != nil {
		return 0, err
	}

	clusters, err := s.queries.ListClustersBySite(ctx, src.SiteID)
	if err != nil || len(clusters) == 0 {
		return 0, errors.New("no clusters configured for site")
	}

	ingested := 0
	for _, item := range items {
		clusterID := matchClusterID(item.Title, clusters)
		_, _, err := s.IngestItem(ctx, src.SiteID, src.ID, clusterID, item, "")
		if err != nil {
			if s.logger != nil {
				s.logger.Warn("ingest_item_failed", "source", src.Platform, "external_id", item.ExternalID, "error", err.Error())
			}
			continue
		}
		ingested++
	}
	_ = s.queries.MarkSourceCollected(ctx, src.ID)
	return ingested, nil
}

func (s *Service) IngestItem(ctx context.Context, siteID, sourceID, clusterID uuid.UUID, item CollectedItem, canonicalVI string) (sqlc.RawItem, sqlc.Topic, error) {
	item.Title = cleanHTMLText(item.Title)
	item.ExcerptSanitized = cleanHTMLText(item.ExcerptSanitized)
	canonicalVI = cleanHTMLText(canonicalVI)

	engBytes, _ := json.Marshal(item.Engagement)
	var exp pgtype.Timestamptz
	if item.ExpiresAt != nil {
		exp = pgtype.Timestamptz{Time: *item.ExpiresAt, Valid: true}
	}

	raw, err := s.queries.UpsertRawItem(ctx, sqlc.UpsertRawItemParams{
		SiteID:           siteID,
		SourceID:         sourceID,
		ExternalID:       item.ExternalID,
		SourceUrl:        strings.TrimSpace(item.SourceURL),
		Title:            strings.TrimSpace(item.Title),
		ExcerptSanitized: strings.TrimSpace(item.ExcerptSanitized),
		Language:         defaultString(item.Language, "vi"),
		EngagementJson:   engBytes,
		LicenseTag:       strings.TrimSpace(item.LicenseTag),
		ExpiresAt:        exp,
	})
	if err != nil {
		return sqlc.RawItem{}, sqlc.Topic{}, fmt.Errorf("upsert raw item: %w", err)
	}

	if strings.TrimSpace(canonicalVI) == "" {
		canonicalVI = strings.TrimSpace(item.Title)
	}
	normKey := scoring.NormalizeQueryKey(canonicalVI)
	intent := scoring.InferSearchIntent(canonicalVI)

	// Avoid creating duplicate topic for exact same primary_raw_item_id.
	var existingTopicID uuid.UUID
	err = s.pool.QueryRow(ctx, "SELECT id FROM topics WHERE primary_raw_item_id = $1 LIMIT 1", raw.ID).Scan(&existingTopicID)
	if err == nil {
		t, gErr := s.queries.GetTopicByID(ctx, existingTopicID)
		return raw, t, gErr
	}

	topic, err := s.queries.CreateTopic(ctx, sqlc.CreateTopicParams{
		SiteID:             siteID,
		ClusterID:          clusterID,
		PrimaryRawItemID:   pgtype.UUID{Bytes: raw.ID, Valid: true},
		OriginalQuestion:   strings.TrimSpace(item.Title),
		CanonicalQueryVi:   canonicalVI,
		NormalizedQueryKey: normKey,
		SearchIntent:       intent,
		Status:             "discovered",
		MonetizationNote:   "",
	})
	if err != nil {
		return raw, sqlc.Topic{}, fmt.Errorf("create topic: %w", err)
	}
	_ = s.queries.LinkTopicSource(ctx, sqlc.LinkTopicSourceParams{
		TopicID:   topic.ID,
		RawItemID: raw.ID,
	})
	return raw, topic, nil
}

func (s *Service) AnalyzeTopic(ctx context.Context, topicID uuid.UUID) (scoring.ScoreEvaluation, error) {
	topic, err := s.queries.GetTopicByID(ctx, topicID)
	if err != nil {
		return scoring.ScoreEvaluation{}, err
	}
	siteRow, err := s.queries.GetSiteByID(ctx, topic.SiteID)
	if err != nil {
		return scoring.ScoreEvaluation{}, err
	}
	cluster, err := s.queries.GetClusterByID(ctx, topic.ClusterID)
	if err != nil {
		return scoring.ScoreEvaluation{}, err
	}

	// Step 2 Fail-Closed YMYL check BEFORE any billable SERP call.
	ymyl := scoring.CheckYMYLSafe(topic.OriginalQuestion, topic.CanonicalQueryVi)
	if !ymyl.Passed {
		eval := scoring.EvaluateYMYLRejected(ymyl)
		if err := s.persistAnalysis(ctx, topic, eval, 0); err != nil {
			return eval, err
		}
		_, err = s.queries.UpdateTopicStatus(ctx, sqlc.UpdateTopicStatusParams{
			ID:           topic.ID,
			Status:       "rejected",
			RejectReason: ymyl.Reason,
		})
		return eval, err
	}

	// Step 3: Cached VN SERP lookup with daily SERP budget check.
	serpResp, serpCost, err := s.loadOrFetchSERP(ctx, siteRow, topic.CanonicalQueryVi, topic.ID.String())
	if err != nil {
		return scoring.ScoreEvaluation{}, err
	}

	// Load existing active topics in the same site for <40% SERP URL overlap dedup.
	existingRows, err := s.queries.ListActiveTopicSERPsBySite(ctx, sqlc.ListActiveTopicSERPsBySiteParams{
		SiteID: topic.SiteID,
		ID:     topic.ID,
	})
	if err != nil {
		return scoring.ScoreEvaluation{}, err
	}
	existing := make([]scoring.ExistingTopicSERP, 0, len(existingRows))
	for _, row := range existingRows {
		var snaps []scoring.SERPResult
		_ = json.Unmarshal(row.SerpSnapshotJson, &snaps)
		urls := make([]string, 0, len(snaps))
		for _, r := range snaps {
			urls = append(urls, r.URL)
		}
		existing = append(existing, scoring.ExistingTopicSERP{
			TopicID:            row.ID.String(),
			NormalizedQueryKey: row.NormalizedQueryKey,
			TopURLs:            urls,
		})
	}

	var monetOverride *int
	if topic.MonetizationOverrideScore.Valid {
		v := int(topic.MonetizationOverrideScore.Int32)
		monetOverride = &v
	}

	eval := scoring.EvaluateTopic(scoring.EvaluateInput{
		OriginalQuestion:        topic.OriginalQuestion,
		CanonicalQueryVI:        topic.CanonicalQueryVi,
		ClusterSlug:             cluster.Slug,
		ClusterIncumbents:       cluster.IncumbentDomains,
		SourceEngagementScore:   15,
		MonetizationOverride:    monetOverride,
		SERP:                    serpResp,
		ExistingTopics:          existing,
		OfficialSourceReachable: true,
	})

	if err := s.persistAnalysis(ctx, topic, eval, serpCost); err != nil {
		return eval, err
	}

	nextStatus := "analyzed"
	rejectReason := ""
	if !eval.GatesPassed && !eval.Gates.YMYLSafe.Passed {
		nextStatus = "rejected"
		rejectReason = eval.Gates.YMYLSafe.Reason
	} else if topic.Status == "approved" {
		nextStatus = "approved"
	}
	if _, err := s.queries.UpdateTopicStatus(ctx, sqlc.UpdateTopicStatusParams{
		ID:           topic.ID,
		Status:       nextStatus,
		RejectReason: rejectReason,
		ApprovedBy:   topic.ApprovedBy,
		ApprovedAt:   topic.ApprovedAt,
	}); err != nil {
		return eval, err
	}
	return eval, nil
}

func (s *Service) loadOrFetchSERP(ctx context.Context, siteRow sqlc.GetSiteByIDRow, canonicalQuery, refID string) (scoring.SERPResponse, float64, error) {
	normQuery := scoring.NormalizeQueryKey(canonicalQuery)
	cached, err := s.queries.GetValidSERPCache(ctx, sqlc.GetValidSERPCacheParams{
		SiteID:         siteRow.ID,
		CanonicalQuery: normQuery,
		LocationCode:   2704,
		LanguageCode:   "vi",
	})
	if err == nil {
		var results []scoring.SERPResult
		_ = json.Unmarshal(cached.ResultsJson, &results)
		var vol *int
		if cached.MonthlyVolume.Valid {
			v := int(cached.MonthlyVolume.Int32)
			vol = &v
		}
		return scoring.SERPResponse{
			CanonicalQuery: canonicalQuery,
			LocationCode:   int(cached.LocationCode),
			LanguageCode:   cached.LanguageCode,
			Results:        results,
			HasAIOverview:  cached.HasAiOverview,
			MonthlyVolume:  vol,
			InAutocomplete: cached.InAutocomplete,
			InPAA:          cached.InPaa,
			Provider:       cached.Provider,
			CostUSD:        0,
		}, 0, nil
	}

	spentToday, err := s.queries.SumDailyAPISpend(ctx, sqlc.SumDailyAPISpendParams{
		SiteID:   siteRow.ID,
		Category: "serp",
	})
	if err != nil {
		return scoring.SERPResponse{}, 0, err
	}
	if spentToday >= siteRow.DailySerpBudgetUsd {
		return scoring.SERPResponse{}, 0, fmt.Errorf("daily SERP budget cap reached ($%.4f / $%.4f)", spentToday, siteRow.DailySerpBudgetUsd)
	}

	resp, err := s.serpProvider.FetchVN(ctx, canonicalQuery)
	if err != nil {
		return scoring.SERPResponse{}, 0, err
	}

	resultsBytes, _ := json.Marshal(resp.Results)
	var monthlyVol pgtype.Int4
	if resp.MonthlyVolume != nil {
		monthlyVol = pgtype.Int4{Int32: int32(*resp.MonthlyVolume), Valid: true}
	}
	_, _ = s.queries.UpsertSERPCache(ctx, sqlc.UpsertSERPCacheParams{
		SiteID:         siteRow.ID,
		CanonicalQuery: normQuery,
		LocationCode:   2704,
		LanguageCode:   "vi",
		ResultsJson:    resultsBytes,
		HasAiOverview:  resp.HasAIOverview,
		MonthlyVolume:  monthlyVol,
		InAutocomplete: resp.InAutocomplete,
		InPaa:          resp.InPAA,
		Provider:       resp.Provider,
		ExpiresAt:      time.Now().UTC().Add(14 * 24 * time.Hour),
	})

	if resp.CostUSD > 0 {
		_, _ = s.queries.InsertAPISpendLog(ctx, sqlc.InsertAPISpendLogParams{
			SiteID:    siteRow.ID,
			Category:  "serp",
			Provider:  resp.Provider,
			Operation: "vn_serp_check",
			CostUsd:   resp.CostUSD,
			RefID:     refID,
		})
	}
	return resp, resp.CostUSD, nil
}

func (s *Service) persistAnalysis(ctx context.Context, topic sqlc.Topic, eval scoring.ScoreEvaluation, serpCost float64) error {
	gatesBytes, _ := json.Marshal(eval.Gates)
	breakdownBytes, _ := json.Marshal(eval.Breakdown)
	serpBytes, _ := json.Marshal(eval.SERPSnapshot)
	missing := eval.MissingData
	if missing == nil {
		missing = []string{}
	}
	_, err := s.queries.UpsertSEOAnalysis(ctx, sqlc.UpsertSEOAnalysisParams{
		TopicID:           topic.ID,
		GatesPassed:       eval.GatesPassed,
		GatesJson:         gatesBytes,
		TotalScore:        int32(eval.TotalScore),
		Confidence:        eval.Confidence,
		RoutingBucket:     eval.RoutingBucket,
		BreakdownJson:     breakdownBytes,
		MissingData:       missing,
		SerpSnapshotJson:  serpBytes,
		OfficialSourceUrl: eval.OfficialSourceURL,
		SerpCostUsd:       serpCost,
	})
	return err
}

// --- HTTP Handlers ---

func (s *Service) HandleListSources(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.defaultSite(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	sources, err := s.queries.ListSourcesBySite(r.Context(), siteRow.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load sources")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": sources})
}

type updateSourceRequest struct {
	IsEnabled                  *bool          `json:"is_enabled"`
	CommercialLicenseConfirmed *bool          `json:"commercial_license_confirmed"`
	RateLimitRPM               *int32         `json:"rate_limit_rpm"`
	ConfigJSON                 map[string]any `json:"config_json"`
}

func (s *Service) HandleUpdateSource(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid source id")
		return
	}
	existing, err := s.queries.GetSourceByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "source not found")
		return
	}
	var req updateSourceRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	isEnabled := existing.IsEnabled
	confirmed := existing.CommercialLicenseConfirmed
	rpm := existing.RateLimitRpm
	cfgBytes := existing.ConfigJson

	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}
	if req.CommercialLicenseConfirmed != nil {
		confirmed = *req.CommercialLicenseConfirmed
	}
	if req.RateLimitRPM != nil {
		if *req.RateLimitRPM < 1 {
			writeJSONError(w, http.StatusBadRequest, "rate_limit_rpm must be >= 1")
			return
		}
		rpm = *req.RateLimitRPM
	}
	if req.ConfigJSON != nil {
		cfgBytes, _ = json.Marshal(req.ConfigJSON)
	}

	if err := ValidateSourceEnablement(existing.RequiresCommercialLicense, confirmed, isEnabled); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	updated, err := s.queries.UpdateSource(r.Context(), sqlc.UpdateSourceParams{
		ID:                         id,
		IsEnabled:                  isEnabled,
		CommercialLicenseConfirmed: confirmed,
		ConfigJson:                 cfgBytes,
		RateLimitRpm:               rpm,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to update source")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"source": updated})
}

func (s *Service) HandleTriggerCollect(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid source id")
		return
	}
	src, err := s.queries.GetSourceByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "source not found")
		return
	}
	if err := ValidateSourceEnablement(src.RequiresCommercialLicense, src.CommercialLicenseConfirmed, src.IsEnabled); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !src.IsEnabled {
		writeJSONError(w, http.StatusBadRequest, "source is disabled")
		return
	}

	if s.riverClient != nil {
		res, err := s.riverClient.Insert(r.Context(), CollectSourceArgs{SourceID: id}, nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to enqueue collection job")
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"job_id": res.Job.ID, "status": "enqueued"})
		return
	}
	count, err := s.RunCollection(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ingested": count, "status": "completed"})
}

type manualSubmitRequest struct {
	Question         string `json:"question"`
	CanonicalQueryVI string `json:"canonical_query_vi"`
	UserExample      string `json:"user_example"`
	SourceURL        string `json:"source_url"`
	ClusterID        string `json:"cluster_id"`
	AnalyzeNow       *bool  `json:"analyze_now"`
}

func (s *Service) HandleManualSubmit(w http.ResponseWriter, r *http.Request) {
	var req manualSubmitRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	qText := strings.TrimSpace(req.Question)
	if qText == "" {
		writeJSONError(w, http.StatusBadRequest, "question is required")
		return
	}
	userExample := strings.TrimSpace(req.UserExample)

	siteRow, err := s.defaultSite(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	manualSrc, err := s.queries.GetSourceBySiteAndPlatform(r.Context(), sqlc.GetSourceBySiteAndPlatformParams{
		SiteID:   siteRow.ID,
		Platform: "manual",
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "manual source not configured")
		return
	}

	clusters, err := s.queries.ListClustersBySite(r.Context(), siteRow.ID)
	if err != nil || len(clusters) == 0 {
		writeJSONError(w, http.StatusBadRequest, "no clusters configured")
		return
	}

	var clusterID uuid.UUID
	classificationMethod := "manual"
	if strings.TrimSpace(req.ClusterID) != "" {
		clusterID, err = uuid.Parse(strings.TrimSpace(req.ClusterID))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid cluster_id")
			return
		}
	} else {
		// Auto-classify via AI first when available, falling back to keyword matcher.
		classificationMethod = "keyword"
		if s.clusterClassifier != nil {
			clusterMap := make(map[string]string, len(clusters))
			slugToID := make(map[string]uuid.UUID, len(clusters))
			for _, c := range clusters {
				desc := strings.TrimSpace(c.Name)
				if d := strings.TrimSpace(c.Description); d != "" {
					desc += " — " + d
				}
				clusterMap[c.Slug] = desc
				slugToID[c.Slug] = c.ID
			}
			if slug, ok := s.clusterClassifier.ClassifyClusterSlug(r.Context(), qText, userExample, clusterMap); ok {
				if matchedID, found := slugToID[slug]; found {
					clusterID = matchedID
					classificationMethod = "ai"
				}
			}
		}
		if clusterID == uuid.Nil {
			clusterID = matchClusterID(qText+"\n"+userExample, clusters)
		}
	}

	classifiedClusterName := ""
	for _, c := range clusters {
		if c.ID == clusterID {
			classifiedClusterName = c.Name
			break
		}
	}

	extID := StableExternalID("manual", qText+"|"+strings.TrimSpace(req.SourceURL))
	raw, topic, err := s.IngestItem(r.Context(), siteRow.ID, manualSrc.ID, clusterID, CollectedItem{
		ExternalID: extID,
		SourceURL:  strings.TrimSpace(req.SourceURL),
		Title:      qText,
		Language:   "vi",
		Engagement: map[string]any{"submitted_by": "admin"},
		LicenseTag: "Nhập thủ công (ý tưởng chủ đề)",
	}, strings.TrimSpace(req.CanonicalQueryVI))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if userExample != "" && s.pool != nil {
		_, _ = s.pool.Exec(r.Context(), `UPDATE topics SET user_example = $2, updated_at = NOW() WHERE id = $1`, topic.ID, userExample)
	}

	analyzeNow := true
	if req.AnalyzeNow != nil {
		analyzeNow = *req.AnalyzeNow
	}

	var eval *scoring.ScoreEvaluation
	if analyzeNow {
		res, err := s.AnalyzeTopic(r.Context(), topic.ID)
		if err == nil {
			eval = &res
			topic, _ = s.queries.GetTopicByID(r.Context(), topic.ID)
		}
	} else if s.riverClient != nil {
		_, _ = s.riverClient.Insert(r.Context(), AnalyzeTopicArgs{TopicID: topic.ID}, nil)
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"raw_item":                raw,
		"topic":                   topic,
		"user_example":            userExample,
		"classified_cluster_name": classifiedClusterName,
		"classification_method":   classificationMethod,
		"analysis":                eval,
	})
}

type topicWithRuntimeRow struct {
	sqlc.ListTopicsWithAnalysisRow
	UserExample   string `json:"user_example"`
	IsRunning     bool   `json:"is_running"`
	IsQueued      bool   `json:"is_queued"`
	E2ERunID      string `json:"e2e_run_id"`
	E2EStatus     string `json:"e2e_status"`
	E2EStage      string `json:"e2e_stage"`
	ArticleID     string `json:"article_id"`
	ArticleSlug   string `json:"article_slug"`
	ArticleStatus string `json:"article_status"`
	ArticleTitle  string `json:"article_title"`
	PipelineStage string `json:"pipeline_stage"`
}

func ComputeTopicPipelineStage(topicStatus string, isRunning, isQueued bool, e2eStatus, articleStatus string) string {
	if isRunning {
		return "running"
	}
	if isQueued {
		return "queued"
	}
	if topicStatus == "rejected" || topicStatus == "merged" {
		return "archived"
	}
	switch articleStatus {
	case "published":
		return "published"
	case "scheduled":
		return "scheduled"
	case "draft", "reviewing", "approved":
		// If latest E2E failed (e.g. QA failed after draft was saved), surface as failed so user can resume QA,
		// while still keeping article_id so they can also open/review it anytime.
		if e2eStatus == "failed" || e2eStatus == "needs_attention" {
			return "failed"
		}
		return "ready_to_review"
	}
	if e2eStatus == "failed" || e2eStatus == "needs_attention" || e2eStatus == "canceled" {
		return "failed"
	}
	if e2eStatus == "completed" {
		return "ready_to_review"
	}
	return "todo"
}

func (s *Service) HandleListTopics(w http.ResponseWriter, r *http.Request) {
	siteRow, err := s.defaultSite(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "site not found")
		return
	}
	rows, err := s.queries.ListTopicsWithAnalysis(r.Context(), siteRow.ID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load topics")
		return
	}

	type e2eState struct {
		runID  string
		status string
		stage  string
	}
	type articleState struct {
		id     string
		slug   string
		status string
		title  string
	}
	e2eByTopic := map[uuid.UUID]e2eState{}
	articleByTopic := map[uuid.UUID]articleState{}
	activeCLITopic := map[uuid.UUID]bool{}
	exampleByTopic := map[uuid.UUID]string{}

	if s.pool != nil {
		if urows, qErr := s.pool.Query(r.Context(), `
			SELECT id, user_example FROM topics WHERE site_id = $1 AND user_example <> ''
		`, siteRow.ID); qErr == nil {
			defer urows.Close()
			for urows.Next() {
				var tid uuid.UUID
				var ex string
				if urows.Scan(&tid, &ex) == nil {
					exampleByTopic[tid] = ex
				}
			}
		}
		if erows, qErr := s.pool.Query(r.Context(), `
			SELECT DISTINCT ON (topic_id) topic_id, id::text, status, current_stage
			FROM e2e_runs
			ORDER BY topic_id, created_at DESC
		`); qErr == nil {
			defer erows.Close()
			for erows.Next() {
				var tid uuid.UUID
				var rid, st, stage string
				if erows.Scan(&tid, &rid, &st, &stage) == nil {
					e2eByTopic[tid] = e2eState{runID: rid, status: st, stage: stage}
				}
			}
		}
		if arows, qErr := s.pool.Query(r.Context(), `
			SELECT DISTINCT ON (topic_id) topic_id, id::text, slug, status, title
			FROM articles
			WHERE site_id = $1
			ORDER BY topic_id, updated_at DESC
		`, siteRow.ID); qErr == nil {
			defer arows.Close()
			for arows.Next() {
				var tid uuid.UUID
				var aid, slug, st, title string
				if arows.Scan(&tid, &aid, &slug, &st, &title) == nil {
					articleByTopic[tid] = articleState{id: aid, slug: slug, status: st, title: title}
				}
			}
		}
		if crows, qErr := s.pool.Query(r.Context(), `
			SELECT DISTINCT hi.entity_id
			FROM cli_runs cr
			JOIN llm_handoff_job_items hi ON hi.handoff_job_id = cr.handoff_job_id
			WHERE cr.status IN ('queued', 'running', 'importing')
		`); qErr == nil {
			defer crows.Close()
			for crows.Next() {
				var tid uuid.UUID
				if crows.Scan(&tid) == nil {
					activeCLITopic[tid] = true
				}
			}
		}
	}

	enriched := make([]topicWithRuntimeRow, 0, len(rows))
	runningCount := 0
	queuedCount := 0
	for _, row := range rows {
		st := e2eByTopic[row.ID]
		art := articleByTopic[row.ID]
		isRunning := st.status == "running" || activeCLITopic[row.ID]
		isQueued := !isRunning && st.status == "queued"
		if isRunning {
			runningCount++
		}
		if isQueued {
			queuedCount++
		}
		stage := ComputeTopicPipelineStage(row.Status, isRunning, isQueued, st.status, art.status)
		enriched = append(enriched, topicWithRuntimeRow{
			ListTopicsWithAnalysisRow: row,
			UserExample:               exampleByTopic[row.ID],
			IsRunning:                 isRunning,
			IsQueued:                  isQueued,
			E2ERunID:                  st.runID,
			E2EStatus:                 st.status,
			E2EStage:                  st.stage,
			ArticleID:                 art.id,
			ArticleSlug:               art.slug,
			ArticleStatus:             art.status,
			ArticleTitle:              art.title,
			PipelineStage:             stage,
		})
	}

	funnel, _ := s.queries.CountPipelineFunnel(r.Context(), siteRow.ID)
	aiSpent, _ := s.queries.SumDailyAPISpend(r.Context(), sqlc.SumDailyAPISpendParams{SiteID: siteRow.ID, Category: "ai"})
	serpSpent, _ := s.queries.SumDailyAPISpend(r.Context(), sqlc.SumDailyAPISpendParams{SiteID: siteRow.ID, Category: "serp"})

	writeJSON(w, http.StatusOK, map[string]any{
		"topics":        enriched,
		"running_count": runningCount,
		"queued_count":  queuedCount,
		"funnel":        funnel,
		"daily_budget": map[string]any{
			"ai_spent_usd":     aiSpent,
			"ai_cap_usd":       siteRow.DailyAiBudgetUsd,
			"serp_spent_usd":   serpSpent,
			"serp_cap_usd":     siteRow.DailySerpBudgetUsd,
			"total_spent_usd":  aiSpent + serpSpent,
			"total_cap_usd":    siteRow.DailyAiBudgetUsd + siteRow.DailySerpBudgetUsd,
		},
	})
}

type editTopicRequest struct {
	ClusterID                 *string `json:"cluster_id"`
	CanonicalQueryVI          *string `json:"canonical_query_vi"`
	UserExample               *string `json:"user_example"`
	SearchIntent              *string `json:"search_intent"`
	MonetizationNote          *string `json:"monetization_note"`
	MonetizationOverrideScore *int32  `json:"monetization_override_score"`
}

func (s *Service) HandleUpdateTopic(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid topic id")
		return
	}
	existing, err := s.queries.GetTopicByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "topic not found")
		return
	}
	var req editTopicRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	clusterID := existing.ClusterID
	canonical := existing.CanonicalQueryVi
	intent := existing.SearchIntent
	monetNote := existing.MonetizationNote
	monetOverride := existing.MonetizationOverrideScore

	if req.ClusterID != nil {
		cid, err := uuid.Parse(strings.TrimSpace(*req.ClusterID))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid cluster_id")
			return
		}
		clusterID = cid
	}
	if req.CanonicalQueryVI != nil {
		v := strings.TrimSpace(*req.CanonicalQueryVI)
		if v == "" {
			writeJSONError(w, http.StatusBadRequest, "canonical_query_vi cannot be empty")
			return
		}
		canonical = v
	}
	if req.SearchIntent != nil {
		v := strings.TrimSpace(*req.SearchIntent)
		switch v {
		case "troubleshooting", "configuration", "how_to", "comparison":
			intent = v
		default:
			writeJSONError(w, http.StatusBadRequest, "invalid search_intent")
			return
		}
	}
	if req.MonetizationNote != nil {
		monetNote = strings.TrimSpace(*req.MonetizationNote)
	}
	if req.MonetizationOverrideScore != nil {
		if *req.MonetizationOverrideScore < 0 || *req.MonetizationOverrideScore > 10 {
			writeJSONError(w, http.StatusBadRequest, "monetization_override_score must be 0..10")
			return
		}
		monetOverride = pgtype.Int4{Int32: *req.MonetizationOverrideScore, Valid: true}
	}

	updated, err := s.queries.UpdateTopicEditable(r.Context(), sqlc.UpdateTopicEditableParams{
		ID:                        id,
		ClusterID:                 clusterID,
		CanonicalQueryVi:          canonical,
		NormalizedQueryKey:        scoring.NormalizeQueryKey(canonical),
		SearchIntent:              intent,
		MonetizationNote:          monetNote,
		MonetizationOverrideScore: monetOverride,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to update topic")
		return
	}
	if req.UserExample != nil && s.pool != nil {
		_, _ = s.pool.Exec(r.Context(), `UPDATE topics SET user_example = $2, updated_at = NOW() WHERE id = $1`, id, strings.TrimSpace(*req.UserExample))
	}
	writeJSON(w, http.StatusOK, map[string]any{"topic": updated})
}

func (s *Service) HandleAnalyzeTopic(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid topic id")
		return
	}
	eval, err := s.AnalyzeTopic(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"analysis": eval})
}

func (s *Service) HandleAnalyzeTopicsBulk(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OnlyUnscored *bool    `json:"only_unscored"`
		TopicIDs     []string `json:"topic_ids"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	onlyUnscored := true
	if body.OnlyUnscored != nil {
		onlyUnscored = *body.OnlyUnscored
	}

	targetIDs := make([]uuid.UUID, 0)
	if len(body.TopicIDs) > 0 {
		for _, raw := range body.TopicIDs {
			if id, err := uuid.Parse(strings.TrimSpace(raw)); err == nil {
				targetIDs = append(targetIDs, id)
			}
		}
	} else {
		siteRow, err := s.queries.GetSiteBySlug(r.Context(), site.DefaultSiteSlug)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "không tải được cấu hình site")
			return
		}
		query := `
			SELECT t.id FROM topics t
			WHERE t.site_id = $1 AND t.status NOT IN ('rejected', 'merged')
		`
		if onlyUnscored {
			query += ` AND NOT EXISTS (SELECT 1 FROM seo_analyses sa WHERE sa.topic_id = t.id)`
		}
		query += ` ORDER BY t.created_at DESC LIMIT 100`
		rows, err := s.pool.Query(r.Context(), query, siteRow.ID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err == nil {
				targetIDs = append(targetIDs, id)
			}
		}
	}

	analyzed := 0
	failed := 0
	budgetStopped := false
	var errMsgs []string
	for _, tid := range targetIDs {
		if _, err := s.AnalyzeTopic(r.Context(), tid); err != nil {
			failed++
			if len(errMsgs) < 5 {
				errMsgs = append(errMsgs, err.Error())
			}
			if strings.Contains(strings.ToLower(err.Error()), "budget") {
				budgetStopped = true
				break
			}
			continue
		}
		analyzed++
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"total":          len(targetIDs),
		"analyzed":       analyzed,
		"failed":         failed,
		"budget_stopped": budgetStopped,
		"errors":         errMsgs,
	})
}

func (s *Service) HandleApproveTopic(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid topic id")
		return
	}
	topic, err := s.queries.GetTopicByID(r.Context(), id)
	if err != nil {
		writeJSONError(w, http.StatusNotFound, "topic not found")
		return
	}

	// Enforce YMYL block on approval.
	ymyl := scoring.CheckYMYLSafe(topic.OriginalQuestion, topic.CanonicalQueryVi)
	if !ymyl.Passed {
		writeJSONError(w, http.StatusConflict, ymyl.Reason)
		return
	}
	if analysis, err := s.queries.GetSEOAnalysisByTopicID(r.Context(), id); err == nil {
		var gates scoring.GatesSummary
		if json.Unmarshal(analysis.GatesJson, &gates) == nil && !gates.YMYLSafe.Passed {
			writeJSONError(w, http.StatusConflict, "YMYL topics cannot be approved")
			return
		}
	}

	var approvedBy pgtype.UUID
	if admin, ok := auth.FromContext(r.Context()); ok {
		approvedBy = pgtype.UUID{Bytes: admin.ID, Valid: true}
	}
	updated, err := s.queries.UpdateTopicStatus(r.Context(), sqlc.UpdateTopicStatusParams{
		ID:           id,
		Status:       "approved",
		RejectReason: "",
		ApprovedBy:   approvedBy,
		ApprovedAt:   pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to approve topic")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"topic": updated})
}

type rejectTopicRequest struct {
	Reason string `json:"reason"`
}

func (s *Service) HandleRejectTopic(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid topic id")
		return
	}
	var req rejectTopicRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		writeJSONError(w, http.StatusBadRequest, "reject reason is required")
		return
	}
	updated, err := s.queries.UpdateTopicStatus(r.Context(), sqlc.UpdateTopicStatusParams{
		ID:           id,
		Status:       "rejected",
		RejectReason: reason,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to reject topic")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"topic": updated})
}

type mergeTopicRequest struct {
	TargetTopicID string `json:"target_topic_id"`
}

func (s *Service) HandleMergeTopic(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid topic id")
		return
	}
	var req mergeTopicRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	targetID, err := uuid.Parse(strings.TrimSpace(req.TargetTopicID))
	if err != nil || targetID == id {
		writeJSONError(w, http.StatusBadRequest, "valid distinct target_topic_id is required")
		return
	}
	if _, err := s.queries.GetTopicByID(r.Context(), targetID); err != nil {
		writeJSONError(w, http.StatusNotFound, "target topic not found")
		return
	}
	if err := s.queries.CopyTopicSources(r.Context(), sqlc.CopyTopicSourcesParams{
		SourceTopicID: id,
		TargetTopicID: targetID,
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to copy topic sources")
		return
	}
	merged, err := s.queries.MergeTopicInto(r.Context(), sqlc.MergeTopicIntoParams{
		ID:                id,
		MergedIntoTopicID: pgtype.UUID{Bytes: targetID, Valid: true},
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to merge topic")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"topic": merged})
}

func (s *Service) defaultSite(ctx context.Context) (sqlc.GetSiteBySlugRow, error) {
	return s.queries.GetSiteBySlug(ctx, site.DefaultSiteSlug)
}

func matchClusterID(text string, clusters []sqlc.Cluster) uuid.UUID {
	lower := strings.ToLower(text)
	bySlug := make(map[string]uuid.UUID, len(clusters))
	for _, c := range clusters {
		bySlug[c.Slug] = c.ID
	}
	switch {
	case strings.Contains(lower, "spf") || strings.Contains(lower, "dkim") || strings.Contains(lower, "dmarc") || strings.Contains(lower, "workspace") || strings.Contains(lower, "gmail") || strings.Contains(lower, "email") || strings.Contains(lower, "mx ") || strings.Contains(lower, "smtp") || strings.Contains(lower, "outlook"):
		if id, ok := bySlug["email-workspace"]; ok {
			return id
		}
	case strings.Contains(lower, "etsy") || strings.Contains(lower, "shopify") || strings.Contains(lower, "payoneer") || strings.Contains(lower, "stripe") || strings.Contains(lower, "paypal") || strings.Contains(lower, "amazon") || strings.Contains(lower, "ebay") || strings.Contains(lower, "tiktok shop"):
		if id, ok := bySlug["ban-hang-quoc-te"]; ok {
			return id
		}
	case strings.Contains(lower, "apps script") || strings.Contains(lower, "sheets") || strings.Contains(lower, "excel") || strings.Contains(lower, "n8n") || strings.Contains(lower, "notion") || strings.Contains(lower, "zapier") || strings.Contains(lower, "make.com") || strings.Contains(lower, "webhook") || strings.Contains(lower, "tự động"):
		if id, ok := bySlug["tu-dong-hoa"]; ok {
			return id
		}
	case strings.Contains(lower, "wordpress") || strings.Contains(lower, "wp-") || strings.Contains(lower, "hosting") || strings.Contains(lower, "nginx") || strings.Contains(lower, "mariadb") || strings.Contains(lower, "mysql") || strings.Contains(lower, "cloudflare") || strings.Contains(lower, "cpanel") || strings.Contains(lower, "ssl"):
		if id, ok := bySlug["wordpress-hosting"]; ok {
			return id
		}
	}
	return clusters[0].ID
}

func defaultString(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return strings.TrimSpace(v)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
