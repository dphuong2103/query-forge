package site

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/orca/query-forge/internal/db/sqlc"
)

const DefaultSiteSlug = "hoi-dung-cho"

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

var allowedClusterStatuses = map[string]bool{
	"active": true,
	"scale":  true,
	"watch":  true,
	"killed": true,
}

var ValidLLMSteps = []string{
	"query_mapping",
	"scoring_classifiers",
	"research",
	"draft",
	"qa",
}

func DefaultLLMStepModes() map[string]string {
	return map[string]string{
		"query_mapping":       "handoff",
		"scoring_classifiers": "handoff",
		"research":            "handoff",
		"draft":               "handoff",
		"qa":                  "handoff",
	}
}

func ParseLLMStepModes(raw []byte) map[string]string {
	modes := DefaultLLMStepModes()
	if len(raw) == 0 {
		return modes
	}
	var parsed map[string]string
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return modes
	}
	for _, step := range ValidLLMSteps {
		if v, ok := parsed[step]; ok {
			v = strings.ToLower(strings.TrimSpace(v))
			if v == "handoff" || v == "api" {
				modes[step] = v
			}
		}
	}
	return modes
}

func ValidateLLMStepModes(m map[string]string) error {
	validStep := make(map[string]bool, len(ValidLLMSteps))
	for _, s := range ValidLLMSteps {
		validStep[s] = true
	}
	for k, v := range m {
		if !validStep[k] {
			return errors.New("unknown llm step: " + k)
		}
		mode := strings.ToLower(strings.TrimSpace(v))
		if mode != "handoff" && mode != "api" {
			return errors.New("llm step mode must be handoff or api")
		}
	}
	return nil
}

type Handler struct {
	queries *sqlc.Queries
}

func NewHandler(queries *sqlc.Queries) *Handler {
	return &Handler{queries: queries}
}

func NormalizeDomains(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, entry := range raw {
		d := NormalizeDomain(entry)
		if d == "" {
			continue
		}
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

func NormalizeDomain(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			s = strings.ToLower(u.Hostname())
		}
	} else {
		if idx := strings.IndexByte(s, '/'); idx >= 0 {
			s = s[:idx]
		}
		if idx := strings.IndexByte(s, ':'); idx >= 0 {
			s = s[:idx]
		}
	}
	s = strings.TrimPrefix(s, "www.")
	s = strings.Trim(s, ".")
	if !strings.Contains(s, ".") || strings.ContainsAny(s, " \t\n\r") {
		return ""
	}
	return s
}

func (h *Handler) HandleListSites(w http.ResponseWriter, r *http.Request) {
	sites, err := h.queries.ListSitesWithSettings(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load sites")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": sites})
}

type updateSettingsRequest struct {
	AutoPublish             *bool             `json:"auto_publish"`
	DailyPublishCap         *int32            `json:"daily_publish_cap"`
	TargetDailyCadenceMin   *float64          `json:"target_daily_cadence_min"`
	TargetDailyCadenceMax   *float64          `json:"target_daily_cadence_max"`
	HubMinPublishedArticles *int32            `json:"hub_min_published_articles"`
	DailyAIBudgetUSD        *float64          `json:"daily_ai_budget_usd"`
	DailySerpBudgetUSD      *float64          `json:"daily_serp_budget_usd"`
	PerJobAIBudgetUSD       *float64          `json:"per_job_ai_budget_usd"`
	LLMStepModes            map[string]string `json:"llm_step_modes_json"`
}

func (h *Handler) HandleUpdateSiteSettings(w http.ResponseWriter, r *http.Request) {
	siteID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid site id")
		return
	}

	existing, err := h.queries.GetSiteByID(r.Context(), siteID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "site not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to load site")
		return
	}

	var req updateSettingsRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	params := sqlc.UpdateSiteSettingsParams{
		SiteID:                  siteID,
		AutoPublish:             existing.AutoPublish,
		DailyPublishCap:         existing.DailyPublishCap,
		TargetDailyCadenceMin:   existing.TargetDailyCadenceMin,
		TargetDailyCadenceMax:   existing.TargetDailyCadenceMax,
		HubMinPublishedArticles: existing.HubMinPublishedArticles,
		DailyAiBudgetUsd:        existing.DailyAiBudgetUsd,
		DailySerpBudgetUsd:      existing.DailySerpBudgetUsd,
		PerJobAiBudgetUsd:       existing.PerJobAiBudgetUsd,
		LlmStepModesJson:        existing.LlmStepModesJson,
	}

	if req.LLMStepModes != nil {
		if err := ValidateLLMStepModes(req.LLMStepModes); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		merged := ParseLLMStepModes(existing.LlmStepModesJson)
		for k, v := range req.LLMStepModes {
			merged[k] = strings.ToLower(strings.TrimSpace(v))
		}
		encoded, _ := json.Marshal(merged)
		params.LlmStepModesJson = encoded
	}
	if len(params.LlmStepModesJson) == 0 {
		encoded, _ := json.Marshal(DefaultLLMStepModes())
		params.LlmStepModesJson = encoded
	}

	if req.AutoPublish != nil {
		params.AutoPublish = *req.AutoPublish
	}
	if req.DailyPublishCap != nil {
		params.DailyPublishCap = *req.DailyPublishCap
	}
	if req.TargetDailyCadenceMin != nil {
		params.TargetDailyCadenceMin = *req.TargetDailyCadenceMin
	}
	if req.TargetDailyCadenceMax != nil {
		params.TargetDailyCadenceMax = *req.TargetDailyCadenceMax
	}
	if req.HubMinPublishedArticles != nil {
		params.HubMinPublishedArticles = *req.HubMinPublishedArticles
	}
	if req.DailyAIBudgetUSD != nil {
		params.DailyAiBudgetUsd = *req.DailyAIBudgetUSD
	}
	if req.DailySerpBudgetUSD != nil {
		params.DailySerpBudgetUsd = *req.DailySerpBudgetUSD
	}
	if req.PerJobAIBudgetUSD != nil {
		params.PerJobAiBudgetUsd = *req.PerJobAIBudgetUSD
	}

	if err := ValidateSiteSettings(params); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	updated, err := h.queries.UpdateSiteSettings(r.Context(), params)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to update settings")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": updated})
}

func ValidateSiteSettings(p sqlc.UpdateSiteSettingsParams) error {
	if p.DailyPublishCap < 1 || p.DailyPublishCap > 50 {
		return errors.New("daily_publish_cap must be between 1 and 50")
	}
	if p.TargetDailyCadenceMin <= 0 || p.TargetDailyCadenceMax < p.TargetDailyCadenceMin {
		return errors.New("invalid target daily cadence range")
	}
	if p.HubMinPublishedArticles < 1 {
		return errors.New("hub_min_published_articles must be >= 1")
	}
	if p.DailyAiBudgetUsd < 0 || p.DailySerpBudgetUsd < 0 || p.PerJobAiBudgetUsd < 0 {
		return errors.New("budget caps must be >= 0")
	}
	return nil
}

func (h *Handler) HandleListClusters(w http.ResponseWriter, r *http.Request) {
	siteID, err := h.resolveSiteID(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	clusters, err := h.queries.ListClustersBySite(r.Context(), siteID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to list clusters")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"clusters": clusters})
}

type createClusterRequest struct {
	SiteID               string   `json:"site_id"`
	Slug                 string   `json:"slug"`
	Name                 string   `json:"name"`
	Description          string   `json:"description"`
	Status               string   `json:"status"`
	IncumbentDomains     []string `json:"incumbent_domains"`
	MinPublishedArticles *int32   `json:"min_published_articles"`
}

func (h *Handler) HandleCreateCluster(w http.ResponseWriter, r *http.Request) {
	var req createClusterRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var siteID uuid.UUID
	var err error
	if strings.TrimSpace(req.SiteID) != "" {
		siteID, err = uuid.Parse(strings.TrimSpace(req.SiteID))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid site_id")
			return
		}
	} else {
		siteRow, sErr := h.queries.GetSiteBySlug(r.Context(), DefaultSiteSlug)
		if sErr != nil {
			writeJSONError(w, http.StatusBadRequest, "site_id is required")
			return
		}
		siteID = siteRow.ID
	}

	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	name := strings.TrimSpace(req.Name)
	if !slugPattern.MatchString(slug) {
		writeJSONError(w, http.StatusBadRequest, "slug must be kebab-case alphanumeric")
		return
	}
	if name == "" {
		writeJSONError(w, http.StatusBadRequest, "name is required")
		return
	}
	status := strings.ToLower(strings.TrimSpace(req.Status))
	if status == "" {
		status = "active"
	}
	if !allowedClusterStatuses[status] {
		writeJSONError(w, http.StatusBadRequest, "invalid cluster status")
		return
	}
	minArticles := int32(5)
	if req.MinPublishedArticles != nil {
		if *req.MinPublishedArticles < 1 {
			writeJSONError(w, http.StatusBadRequest, "min_published_articles must be >= 1")
			return
		}
		minArticles = *req.MinPublishedArticles
	}

	created, err := h.queries.CreateCluster(r.Context(), sqlc.CreateClusterParams{
		SiteID:               siteID,
		Slug:                 slug,
		Name:                 name,
		Description:          strings.TrimSpace(req.Description),
		Status:               status,
		IncumbentDomains:     NormalizeDomains(req.IncumbentDomains),
		MinPublishedArticles: minArticles,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeJSONError(w, http.StatusConflict, "cluster slug already exists for this site")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to create cluster")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"cluster": created})
}

type updateClusterRequest struct {
	Name                 *string   `json:"name"`
	Description          *string   `json:"description"`
	Status               *string   `json:"status"`
	IncumbentDomains     *[]string `json:"incumbent_domains"`
	MinPublishedArticles *int32    `json:"min_published_articles"`
}

func (h *Handler) HandleUpdateCluster(w http.ResponseWriter, r *http.Request) {
	clusterID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid cluster id")
		return
	}
	existing, err := h.queries.GetClusterByID(r.Context(), clusterID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "cluster not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to load cluster")
		return
	}

	var req updateClusterRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	params := sqlc.UpdateClusterParams{
		ID:                   clusterID,
		Name:                 existing.Name,
		Description:          existing.Description,
		Status:               existing.Status,
		IncumbentDomains:     existing.IncumbentDomains,
		MinPublishedArticles: existing.MinPublishedArticles,
	}
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if trimmed == "" {
			writeJSONError(w, http.StatusBadRequest, "name cannot be empty")
			return
		}
		params.Name = trimmed
	}
	if req.Description != nil {
		params.Description = strings.TrimSpace(*req.Description)
	}
	if req.Status != nil {
		st := strings.ToLower(strings.TrimSpace(*req.Status))
		if !allowedClusterStatuses[st] {
			writeJSONError(w, http.StatusBadRequest, "invalid cluster status")
			return
		}
		params.Status = st
	}
	if req.IncumbentDomains != nil {
		params.IncumbentDomains = NormalizeDomains(*req.IncumbentDomains)
	}
	if req.MinPublishedArticles != nil {
		if *req.MinPublishedArticles < 1 {
			writeJSONError(w, http.StatusBadRequest, "min_published_articles must be >= 1")
			return
		}
		params.MinPublishedArticles = *req.MinPublishedArticles
	}

	updated, err := h.queries.UpdateCluster(r.Context(), params)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to update cluster")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"cluster": updated})
}

func (h *Handler) HandlePublicSiteNav(w http.ResponseWriter, r *http.Request) {
	siteSlug := strings.TrimSpace(r.URL.Query().Get("site"))
	if siteSlug == "" {
		siteSlug = DefaultSiteSlug
	}
	s, err := h.queries.GetSiteBySlug(r.Context(), siteSlug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSONError(w, http.StatusNotFound, "site not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to load site")
		return
	}
	hubs, err := h.queries.ListPublicActiveHubsBySite(r.Context(), sqlc.ListPublicActiveHubsBySiteParams{
		SiteID:          s.ID,
		SiteMinArticles: s.HubMinPublishedArticles,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load hubs")
		return
	}

	type publicHub struct {
		Slug                  string `json:"slug"`
		Name                  string `json:"name"`
		Description           string `json:"description,omitempty"`
		PublishedArticleCount int32  `json:"published_article_count"`
		IsIndexable           bool   `json:"is_indexable"`
	}
	outHubs := make([]publicHub, 0, len(hubs))
	for _, hub := range hubs {
		outHubs = append(outHubs, publicHub{
			Slug:                  hub.Slug,
			Name:                  hub.Name,
			PublishedArticleCount: hub.PublishedArticleCount,
			IsIndexable:           true,
		})
	}

	allClusters, _ := h.queries.ListClustersBySite(r.Context(), s.ID)
	canonicalNavOrder := map[string]int{
		"email-workspace":   1,
		"ban-hang-quoc-te":  2,
		"tu-dong-hoa":       3,
		"wordpress-hosting": 4,
	}
	navCategories := make([]publicHub, 0, 4)
	for _, c := range allClusters {
		if _, ok := canonicalNavOrder[c.Slug]; !ok || c.Status == "killed" {
			continue
		}
		minThreshold := c.MinPublishedArticles
		if s.HubMinPublishedArticles > minThreshold {
			minThreshold = s.HubMinPublishedArticles
		}
		navCategories = append(navCategories, publicHub{
			Slug:                  c.Slug,
			Name:                  c.Name,
			Description:           c.Description,
			PublishedArticleCount: c.PublishedArticleCount,
			IsIndexable:           c.PublishedArticleCount >= minThreshold,
		})
	}
	sort.Slice(navCategories, func(i, j int) bool {
		return canonicalNavOrder[navCategories[i].Slug] < canonicalNavOrder[navCategories[j].Slug]
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"site": map[string]any{
			"slug":                       s.Slug,
			"name":                       s.Name,
			"domain":                     s.Domain,
			"language":                   s.Language,
			"umbrella_description":       s.UmbrellaDescription,
			"hub_min_published_articles": s.HubMinPublishedArticles,
		},
		"hubs":       outHubs,
		"categories": navCategories,
	})
}

func (h *Handler) resolveSiteID(r *http.Request) (uuid.UUID, error) {
	if raw := strings.TrimSpace(r.URL.Query().Get("site_id")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return uuid.Nil, errors.New("invalid site_id")
		}
		return id, nil
	}
	s, err := h.queries.GetSiteBySlug(r.Context(), DefaultSiteSlug)
	if err != nil {
		return uuid.Nil, errors.New("default site not found")
	}
	return s.ID, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
