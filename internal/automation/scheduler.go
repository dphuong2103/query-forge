package automation

import (
	"context"
	"time"

	"github.com/riverqueue/river"
	"github.com/orca/query-forge/internal/jobs"
)

// ScheduleTickArgs runs every minute via River periodic jobs and dispatches
// daily stages according to the configured Asia/Ho_Chi_Minh schedule.
type ScheduleTickArgs struct{}

func (ScheduleTickArgs) Kind() string { return "automation.schedule_tick" }

func (ScheduleTickArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       jobs.DefaultQueue,
		MaxAttempts: 2,
		UniqueOpts: river.UniqueOpts{
			ByPeriod: 50 * time.Second,
		},
	}
}

func (s *Service) RegisterWorkers(workers *river.Workers) {
	river.AddWorker(workers, &scheduleTickWorker{svc: s})
}

type scheduleTickWorker struct {
	river.WorkerDefaults[ScheduleTickArgs]
	svc *Service
}

func (w *scheduleTickWorker) Work(ctx context.Context, _ *river.Job[ScheduleTickArgs]) error {
	return w.svc.RunSchedulerTick(ctx, time.Now())
}

// DueStagesAt returns which daily/weekly stages are due at the given time in
// the configured timezone (default Asia/Ho_Chi_Minh), in strict execution order.
func DueStagesAt(cfg Settings, now time.Time) (dateVN string, stages []string) {
	loc := VietnamLocation(cfg.Timezone)
	nowVN := now.In(loc)
	dateVN = nowVN.Format("2006-01-02")
	hhmm := nowVN.Format("15:04")

	// Sequential daily schedule: 01:00 collect -> 02:00 normalize -> 03:00 score -> 04:00 draft
	ordered := []struct {
		stage string
		at    string
	}{
		{"collect", normalizeHHMM(cfg.CollectTime, "01:00")},
		{"normalize", normalizeHHMM(cfg.NormalizeTime, "02:00")},
		{"score", normalizeHHMM(cfg.ScoreTime, "03:00")},
		{"draft", normalizeHHMM(cfg.DraftTime, "04:00")},
	}
	for _, st := range ordered {
		if hhmm >= st.at {
			stages = append(stages, st.stage)
		}
	}
	// Weekly refresh on configured weekday (default Sunday 05:00 Asia/Ho_Chi_Minh)
	if int(nowVN.Weekday()) == cfg.RefreshWeekday && hhmm >= normalizeHHMM(cfg.RefreshTime, "05:00") {
		stages = append(stages, "refresh")
	}
	return dateVN, stages
}

// RunSchedulerTick checks due stages in Asia/Ho_Chi_Minh and runs at most one
// pending stage per tick, strictly enforcing idempotency per (dateVN, stage)
// and halting immediately if the kill switch pauses the pipeline.
func (s *Service) RunSchedulerTick(ctx context.Context, now time.Time) error {
	if s.pool == nil {
		return nil
	}
	cfg := s.GetSettings(ctx)
	if cfg.Paused {
		return nil
	}
	// Evaluate kill switch proactively; if triggered, stop immediately.
	ks := s.EvaluateAndEnforceKillSwitch(ctx, 0)
	if ks.Triggered {
		return nil
	}

	dateVN, due := DueStagesAt(cfg, now)
	for _, stage := range due {
		if s.HasCompletedStageToday(ctx, dateVN, stage) {
			continue
		}
		if s.HasRunningStageToday(ctx, dateVN, stage) {
			// Wait for the currently running stage to finish before starting the next stage.
			return nil
		}
		// Dispatch one due stage asynchronously so River's 1-minute job timeout never cancels long CLI/QA runs.
		if s.logger != nil {
			s.logger.Info("automation_stage_dispatch", "date_vn", dateVN, "stage", stage)
		}
		_, err := s.StartStageAsync(ctx, stage, false)
		return err
	}
	return nil
}
