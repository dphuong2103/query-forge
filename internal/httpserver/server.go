package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/orca/query-forge/internal/analytics"
	"github.com/orca/query-forge/internal/auth"
	"github.com/orca/query-forge/internal/automation"
	"github.com/orca/query-forge/internal/clirunner"
	"github.com/orca/query-forge/internal/discovery"
	"github.com/orca/query-forge/internal/handoff"
	"github.com/orca/query-forge/internal/media"
	"github.com/orca/query-forge/internal/pipeline"
	"github.com/orca/query-forge/internal/publishing"
	"github.com/orca/query-forge/internal/site"
)

type DBPinger interface {
	Ping(ctx context.Context) error
}

type Dependencies struct {
	Logger            *slog.Logger
	DB                DBPinger
	AuthService       *auth.Service
	SiteHandler       *site.Handler
	DiscoveryService  *discovery.Service
	PipelineService   *pipeline.Service
	HandoffService    *handoff.Service
	PublishingService *publishing.Service
	AnalyticsService  *analytics.Service
	MediaService      *media.Service
	CLIRunnerService  *clirunner.Service
	AutomationService *automation.Service
}

func NewRouter(deps Dependencies) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(requestLogger(deps.Logger))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
			"time":   time.Now().UTC().Format(time.RFC3339),
		})
	})

	r.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		if deps.DB == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status": "not_ready",
				"db":     "unavailable",
			})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := deps.DB.Ping(ctx); err != nil {
			if deps.Logger != nil {
				deps.Logger.Warn("readiness_db_ping_failed", "error", err.Error())
			}
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status": "not_ready",
				"db":     "unreachable",
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ready",
			"db":     "ok",
		})
	})

	if deps.MediaService != nil {
		r.Get("/uploads/*", deps.MediaService.HandleServeLocalUpload)
		r.Head("/uploads/*", deps.MediaService.HandleServeLocalUpload)
	}

	r.Route("/api", func(api chi.Router) {
		if deps.SiteHandler != nil {
			api.Get("/public/site-nav", deps.SiteHandler.HandlePublicSiteNav)
		}
		if deps.PublishingService != nil {
			api.Get("/public/homepage", deps.PublishingService.HandlePublicHomepage)
			api.Get("/public/articles", deps.PublishingService.HandlePublicListArticles)
			api.Get("/public/articles/{cluster}/{slug}", deps.PublishingService.HandlePublicArticleDetail)
			api.Get("/public/articles/{id}/comments", deps.PublishingService.HandlePublicListArticleComments)
			api.Post("/public/articles/{id}/comments", deps.PublishingService.HandlePublicCreateComment)
			api.Get("/public/clusters/{cluster}", deps.PublishingService.HandlePublicClusterHub)
			api.Get("/public/tags/{tag}", deps.PublishingService.HandlePublicListByTag)
			api.Get("/public/sitemap", deps.PublishingService.HandlePublicSitemap)
			api.Post("/public/articles/{id}/report-error", deps.PublishingService.HandlePublicReportError)
		}

		api.Route("/admin", func(admin chi.Router) {
			if deps.AuthService != nil {
				admin.Post("/auth/login", deps.AuthService.HandleLogin)
				admin.Post("/auth/logout", deps.AuthService.HandleLogout)
			}

			admin.Group(func(protected chi.Router) {
				if deps.AuthService != nil {
					protected.Use(deps.AuthService.RequireAdmin)
					protected.Get("/auth/me", deps.AuthService.HandleMe)
				}
				if deps.SiteHandler != nil {
					protected.Get("/sites", deps.SiteHandler.HandleListSites)
					protected.Patch("/sites/{id}/settings", deps.SiteHandler.HandleUpdateSiteSettings)
					protected.Get("/clusters", deps.SiteHandler.HandleListClusters)
					protected.Post("/clusters", deps.SiteHandler.HandleCreateCluster)
					protected.Patch("/clusters/{id}", deps.SiteHandler.HandleUpdateCluster)
				}
				if deps.DiscoveryService != nil {
					protected.Get("/sources", deps.DiscoveryService.HandleListSources)
					protected.Patch("/sources/{id}", deps.DiscoveryService.HandleUpdateSource)
					protected.Post("/sources/{id}/collect", deps.DiscoveryService.HandleTriggerCollect)
					protected.Post("/sources/manual", deps.DiscoveryService.HandleManualSubmit)
					protected.Get("/topics", deps.DiscoveryService.HandleListTopics)
					protected.Post("/topics/analyze-bulk", deps.DiscoveryService.HandleAnalyzeTopicsBulk)
					protected.Patch("/topics/{id}", deps.DiscoveryService.HandleUpdateTopic)
					protected.Post("/topics/{id}/analyze", deps.DiscoveryService.HandleAnalyzeTopic)
					protected.Post("/topics/{id}/approve", deps.DiscoveryService.HandleApproveTopic)
					protected.Post("/topics/{id}/reject", deps.DiscoveryService.HandleRejectTopic)
					protected.Post("/topics/{id}/merge", deps.DiscoveryService.HandleMergeTopic)
				}
				if deps.PipelineService != nil {
					protected.Post("/topics/{id}/research", deps.PipelineService.HandleRunResearch)
					protected.Post("/topics/{id}/draft", deps.PipelineService.HandleRunDraft)
					protected.Get("/research", deps.PipelineService.HandleListResearch)
					protected.Get("/articles", deps.PipelineService.HandleListArticles)
					protected.Get("/articles/{id}", deps.PipelineService.HandleGetArticleDetail)
					protected.Patch("/articles/{id}", deps.PipelineService.HandleUpdateArticle)
					protected.Post("/articles/{id}/qa", deps.PipelineService.HandleRunQA)
					protected.Post("/articles/{id}/approve", deps.PipelineService.HandleApproveArticle)
					protected.Get("/prompts", deps.PipelineService.HandleListPrompts)
					protected.Post("/prompts", deps.PipelineService.HandleCreatePromptVersion)
				}
				if deps.HandoffService != nil {
					protected.Get("/handoff/jobs", deps.HandoffService.HandleListJobs)
					protected.Post("/handoff/jobs", deps.HandoffService.HandleCreateJob)
					protected.Get("/handoff/jobs/{id}", deps.HandoffService.HandleGetJob)
					protected.Get("/handoff/jobs/{id}/download", deps.HandoffService.HandleDownloadPromptPack)
					protected.Post("/handoff/jobs/{id}/import", deps.HandoffService.HandleImportResult)
					protected.Post("/handoff/jobs/{id}/cancel", deps.HandoffService.HandleCancelJob)
				}
				if deps.PublishingService != nil {
					protected.Post("/articles/{id}/publish", deps.PublishingService.HandlePublishArticle)
					protected.Post("/articles/{id}/schedule", deps.PublishingService.HandleScheduleArticle)
					protected.Post("/articles/{id}/unpublish", deps.PublishingService.HandleUnpublishArticle)
					protected.Get("/schedule", deps.PublishingService.HandleAdminScheduleList)
					protected.Get("/error-reports", deps.PublishingService.HandleListErrorReports)
					protected.Patch("/error-reports/{id}", deps.PublishingService.HandleUpdateErrorReport)
					protected.Get("/comments", deps.PublishingService.HandleAdminListComments)
					protected.Patch("/comments/{id}", deps.PublishingService.HandleAdminModerateComment)
					protected.Post("/comments/{id}/reply", deps.PublishingService.HandleAdminReplyComment)
				}
				if deps.AnalyticsService != nil {
					protected.Get("/analytics/clusters", deps.AnalyticsService.HandleClusterAnalytics)
					protected.Post("/analytics/metrics", deps.AnalyticsService.HandleIngestMetric)
					protected.Get("/ops/jobs", deps.AnalyticsService.HandleListJobs)
					protected.Post("/ops/jobs/{id}/retry", deps.AnalyticsService.HandleRetryJob)
					protected.Get("/ops/costs", deps.AnalyticsService.HandleOpsCosts)
				}
				if deps.MediaService != nil {
					protected.Get("/media", deps.MediaService.HandleList)
					protected.Post("/media", deps.MediaService.HandleUpload)
					protected.Delete("/media/{id}", deps.MediaService.HandleDelete)
				}
				if deps.CLIRunnerService != nil {
					protected.Get("/cli/providers", deps.CLIRunnerService.HandleListProviders)
					protected.Patch("/cli/settings", deps.CLIRunnerService.HandleUpdateSettings)
					protected.Get("/cli/loop-config", deps.CLIRunnerService.HandleGetLoopConfig)
					protected.Patch("/cli/loop-config", deps.CLIRunnerService.HandleUpdateLoopConfig)
					protected.Post("/cli/providers", deps.CLIRunnerService.HandleUpsertProvider)
					protected.Delete("/cli/providers/{id}", deps.CLIRunnerService.HandleDeleteProvider)
					protected.Post("/cli/providers/{id}/credentials", deps.CLIRunnerService.HandleSaveCredentials)
					protected.Post("/cli/providers/{id}/logout", deps.CLIRunnerService.HandleLogoutProvider)
					protected.Post("/cli/providers/{id}/auth/start", deps.CLIRunnerService.HandleStartAuth)
					protected.Get("/cli/auth-sessions/{sessionId}", deps.CLIRunnerService.HandleGetAuthSession)
					protected.Post("/cli/auth-sessions/{sessionId}/input", deps.CLIRunnerService.HandleAuthSessionInput)
					protected.Post("/cli/auth-sessions/{sessionId}/cancel", deps.CLIRunnerService.HandleCancelAuthSession)
					protected.Post("/handoff/jobs/{id}/run-cli", deps.CLIRunnerService.HandleRunHandoffJob)
					protected.Get("/handoff/jobs/{id}/cli-runs", deps.CLIRunnerService.HandleListJobRuns)
					protected.Get("/cli/runs/{id}", deps.CLIRunnerService.HandleGetRun)
					protected.Post("/cli/runs/{id}/cancel", deps.CLIRunnerService.HandleCancelRun)
					protected.Post("/topics/{id}/run-e2e", deps.CLIRunnerService.HandleStartE2ERun)
					protected.Get("/topics/{id}/e2e-runs", deps.CLIRunnerService.HandleListTopicE2ERuns)
					protected.Get("/e2e-runs/{id}", deps.CLIRunnerService.HandleGetE2ERun)
					protected.Post("/e2e-runs/{id}/cancel", deps.CLIRunnerService.HandleCancelE2ERun)
					protected.Post("/e2e-runs/{id}/resume", deps.CLIRunnerService.HandleResumeE2ERun)
					protected.Post("/articles/{id}/revise-ai", deps.CLIRunnerService.HandleStartArticleRevision)
					protected.Post("/articles/{id}/run-full-qa", deps.CLIRunnerService.HandleRunArticleFullQA)
					protected.Patch("/articles/{id}/qa-flags/{flagId}", deps.CLIRunnerService.HandleResolveArticleQAFlag)
					protected.Post("/articles/{id}/generate-diagram", deps.CLIRunnerService.HandleGenerateArticleDiagram)
					protected.Get("/articles/{id}/cli-runs", deps.CLIRunnerService.HandleListArticleRuns)
				}
				if deps.AutomationService != nil {
					protected.Get("/automation/dashboard", deps.AutomationService.HandleGetDashboard)
					protected.Get("/automation/settings", deps.AutomationService.HandleGetSettings)
					protected.Patch("/automation/settings", deps.AutomationService.HandleUpdateSettings)
					protected.Post("/automation/pause", deps.AutomationService.HandlePause)
					protected.Post("/automation/resume", deps.AutomationService.HandleResume)
					protected.Post("/automation/run", deps.AutomationService.HandleTriggerRun)
					protected.Get("/automation/runs", deps.AutomationService.HandleListRuns)
					protected.Get("/automation/runs/{id}", deps.AutomationService.HandleGetRun)
					protected.Post("/topics/{id}/triage", deps.AutomationService.HandleTopicTriage)
					protected.Post("/articles/{id}/request-rewrite", deps.AutomationService.HandleRequestOwnerRewrite)
					protected.Post("/articles/{id}/reject", deps.AutomationService.HandleRejectArticle)
				}
			})
		})
	})

	return r
}

func requestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			if logger != nil {
				logger.Info("http_request",
					"request_id", middleware.GetReqID(r.Context()),
					"method", r.Method,
					"path", r.URL.Path,
					"status", ww.Status(),
					"duration_ms", time.Since(start).Milliseconds(),
				)
			}
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
