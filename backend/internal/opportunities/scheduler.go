package opportunities

import (
	"context"
	"log/slog"
	"time"
)

// TickInterval is how often the scheduler looks for due websites.
const TickInterval = 10 * time.Minute

const dueSchedulesPerTick = 500

// Ticker starts the weekly run of every website whose day has come. Every
// server instance may tick: the run row of (website, ISO week) is unique, so
// only one instance gets a website's week.
type Ticker struct {
	Service *Service
	Logger  *slog.Logger
}

// TickSummary counts what one tick did.
type TickSummary struct {
	Candidates int
	Started    int
	Lost       int // another server claimed the week first
	Errors     int
	Interrupt  int64
}

// Tick starts the due runs and closes runs a restart left behind. A schedule
// that is off, or set to skip this week, is never read as due.
func (t *Ticker) Tick(ctx context.Context) (TickSummary, error) {
	var sum TickSummary
	s := t.Service
	now := s.now()
	stale, err := s.Store.FailStale(ctx, now.Add(-staleAfter))
	if err != nil {
		return sum, err
	}
	sum.Interrupt = stale
	due, err := s.Store.EnabledSchedules(ctx, Week(now), dueSchedulesPerTick)
	if err != nil {
		return sum, err
	}
	for _, d := range due {
		if err := ctx.Err(); err != nil {
			return sum, err
		}
		if now.Before(dueAt(now, d.Weekday)) {
			continue
		}
		sum.Candidates++
		started, err := s.StartScheduled(ctx, d)
		switch {
		case err != nil:
			sum.Errors++
			t.Logger.ErrorContext(ctx, "start weekly opportunities run", "project", d.ProjectID, "err", err)
		case started:
			sum.Started++
		default:
			sum.Lost++
		}
	}
	return sum, nil
}

// Run ticks until ctx ends.
func (t *Ticker) Run(ctx context.Context) {
	timer := time.NewTicker(TickInterval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if _, err := t.Tick(ctx); err != nil && ctx.Err() == nil {
				t.Logger.ErrorContext(ctx, "weekly opportunities scheduler tick failed", "err", err)
			}
		}
	}
}
