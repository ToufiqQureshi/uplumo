package opportunities

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/ids"
)

// Store is the opportunities tables. Every read and write names the
// organization and the project, so one workspace never sees another's rows.
type Store struct{ DB *pgxpool.Pool }

// ScheduleRow is a website's saved schedule.
type ScheduleRow struct {
	ProjectID string
	OrgID     string
	Enabled   bool
	// Weekday is 0 = Sunday ... 6 = Saturday, in UTC.
	Weekday  int
	SkipWeek string
}

// ProjectInfo reads a website the organization owns.
func (s Store) ProjectInfo(ctx context.Context, org, projectID string) (Project, error) {
	var p Project
	err := s.DB.QueryRow(ctx, `SELECT id, name, COALESCE(NULLIF(domain, ''), ''), location_code, language_code
		FROM projects WHERE id = $1 AND organization_id = $2 AND archived_at IS NULL`, projectID, org).
		Scan(&p.ID, &p.Name, &p.Domain, &p.LocationCode, &p.LanguageCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, fmt.Errorf("read project: %w", err)
	}
	return p, nil
}

// Schedule returns the saved schedule, or the default (off, Monday) when none
// is saved yet.
func (s Store) Schedule(ctx context.Context, org, projectID string) (ScheduleRow, error) {
	row := ScheduleRow{ProjectID: projectID, OrgID: org, Weekday: 1}
	var skip *string
	err := s.DB.QueryRow(ctx, `SELECT enabled, weekday, skip_week FROM go_opportunity_schedules
		WHERE project_id = $1 AND organization_id = $2`, projectID, org).Scan(&row.Enabled, &row.Weekday, &skip)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, nil
	}
	if err != nil {
		return ScheduleRow{}, fmt.Errorf("read opportunity schedule: %w", err)
	}
	if skip != nil {
		row.SkipWeek = *skip
	}
	return row, nil
}

// SaveSchedule upserts the schedule. skipWeek is the ISO week that must not
// start a scheduled run ("" for none).
func (s Store) SaveSchedule(ctx context.Context, org, projectID string, enabled bool, weekday int, skipWeek string) error {
	var skip *string
	if skipWeek != "" {
		skip = &skipWeek
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO go_opportunity_schedules (project_id, organization_id, enabled, weekday, skip_week)
		SELECT p.id, p.organization_id, $3, $4, $5 FROM projects p WHERE p.id = $1 AND p.organization_id = $2
		ON CONFLICT (project_id) DO UPDATE SET enabled = EXCLUDED.enabled, weekday = EXCLUDED.weekday,
			skip_week = EXCLUDED.skip_week, updated_at = now()
		WHERE go_opportunity_schedules.organization_id = EXCLUDED.organization_id`,
		projectID, org, enabled, weekday, skip)
	if err != nil {
		return fmt.Errorf("save opportunity schedule: %w", err)
	}
	return nil
}

// DueSchedule is an enabled schedule that may be due this week.
type DueSchedule struct {
	ScheduleRow
	Project Project
}

// EnabledSchedules lists enabled schedules whose website has no run yet in
// week and is not set to skip it. The caller checks the weekday and time.
func (s Store) EnabledSchedules(ctx context.Context, week string, limit int) ([]DueSchedule, error) {
	rows, err := s.DB.Query(ctx, `SELECT sc.project_id, sc.organization_id, sc.weekday, COALESCE(sc.skip_week, ''),
			p.name, COALESCE(NULLIF(p.domain, ''), ''), p.location_code, p.language_code
		FROM go_opportunity_schedules sc
		JOIN projects p ON p.id = sc.project_id AND p.organization_id = sc.organization_id AND p.archived_at IS NULL
		WHERE sc.enabled AND sc.skip_week IS DISTINCT FROM $1
		  AND NOT EXISTS (SELECT 1 FROM go_opportunity_runs r WHERE r.project_id = sc.project_id AND r.week = $1)
		ORDER BY sc.project_id LIMIT $2`, week, limit)
	if err != nil {
		return nil, fmt.Errorf("list opportunity schedules: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DueSchedule, error) {
		var d DueSchedule
		d.Enabled = true
		err := r.Scan(&d.ProjectID, &d.OrgID, &d.Weekday, &d.SkipWeek, &d.Project.Name, &d.Project.Domain, &d.Project.LocationCode, &d.Project.LanguageCode)
		d.Project.ID = d.ProjectID
		return d, err
	})
}

// ForecastSchedule is an enabled schedule with what the forecast needs.
type ForecastSchedule struct {
	DueSchedule
	// RanWeek is the website's latest run week ("" for none).
	RanWeek string
	// FreeUsed says whether the site's free run is gone.
	FreeUsed bool
}

// OrgSchedules lists a workspace's enabled schedules for the credit forecast.
func (s Store) OrgSchedules(ctx context.Context, org string) ([]ForecastSchedule, error) {
	rows, err := s.DB.Query(ctx, `SELECT sc.project_id, sc.organization_id, sc.weekday, COALESCE(sc.skip_week, ''),
			p.name, COALESCE(NULLIF(p.domain, ''), ''), p.location_code, p.language_code,
			COALESCE((SELECT r.week FROM go_opportunity_runs r WHERE r.project_id = sc.project_id ORDER BY r.started_at DESC LIMIT 1), '')
		FROM go_opportunity_schedules sc
		JOIN projects p ON p.id = sc.project_id AND p.organization_id = sc.organization_id AND p.archived_at IS NULL
		WHERE sc.organization_id = $1 AND sc.enabled ORDER BY sc.project_id`, org)
	if err != nil {
		return nil, fmt.Errorf("list organization opportunity schedules: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ForecastSchedule, error) {
		var f ForecastSchedule
		f.Enabled = true
		err := r.Scan(&f.ProjectID, &f.OrgID, &f.Weekday, &f.SkipWeek, &f.Project.Name, &f.Project.Domain, &f.Project.LocationCode, &f.Project.LanguageCode, &f.RanWeek)
		f.Project.ID = f.ProjectID
		return f, err
	})
	if err != nil {
		return nil, fmt.Errorf("read organization opportunity schedules: %w", err)
	}
	for i := range out {
		if out[i].FreeUsed, err = s.FreeRunUsed(ctx, org, SiteKey(out[i].Project)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ClaimInput starts a run.
type ClaimInput struct {
	Org, ProjectID, Week, Trigger, SiteKey string
	MaxCredits                             int
}

// ClaimRun makes the run row that owns the week. UNIQUE (project, week) means
// only one caller, on any server, gets it (else ErrWeekTaken). The first run
// of a website is free: its ledger row is taken in the same transaction, once
// ever per organization and site. A button run with the free run already used
// gets ErrFreeRunUsed; a scheduled run then simply is not free.
func (s Store) ClaimRun(ctx context.Context, in ClaimInput) (Run, error) {
	id, err := ids.New()
	if err != nil {
		return Run{}, err
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return Run{}, fmt.Errorf("begin opportunity run: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `INSERT INTO go_opportunity_runs (id, organization_id, project_id, week, trigger, status, max_credits)
		SELECT $1, p.organization_id, p.id, $4, $5, 'running', $6 FROM projects p WHERE p.id = $2 AND p.organization_id = $3
		ON CONFLICT (project_id, week) DO NOTHING`, id, in.ProjectID, in.Org, in.Week, in.Trigger, in.MaxCredits)
	if err != nil {
		return Run{}, fmt.Errorf("claim opportunity run: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return Run{}, ErrWeekTaken
	}
	free, err := tx.Exec(ctx, `INSERT INTO go_opportunity_free_runs (organization_id, site_key, run_id) VALUES ($1, $2, $3)
		ON CONFLICT (organization_id, site_key) DO NOTHING`, in.Org, in.SiteKey, id)
	if err != nil {
		return Run{}, fmt.Errorf("claim free opportunity run: %w", err)
	}
	isFree := free.RowsAffected() == 1
	if !isFree && in.Trigger == TriggerFreeButton {
		return Run{}, ErrFreeRunUsed
	}
	if isFree {
		if _, err := tx.Exec(ctx, `UPDATE go_opportunity_runs SET free = true WHERE id = $1`, id); err != nil {
			return Run{}, fmt.Errorf("mark free run: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Run{}, fmt.Errorf("commit opportunity run: %w", err)
	}
	return s.Run(ctx, in.Org, in.ProjectID, id)
}

// FreeRunUsed reports whether the site already had its free run.
func (s Store) FreeRunUsed(ctx context.Context, org, siteKey string) (bool, error) {
	var used bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM go_opportunity_free_runs WHERE organization_id = $1 AND site_key = $2)`, org, siteKey).Scan(&used)
	if err != nil {
		return false, fmt.Errorf("read free opportunity run: %w", err)
	}
	return used, nil
}

// ReleaseFree gives the free run back when a run bought nothing (no data, no
// connection, no credits), so the customer's one free run is not wasted.
func (s Store) ReleaseFree(ctx context.Context, org, runID string) error {
	if _, err := s.DB.Exec(ctx, `DELETE FROM go_opportunity_free_runs WHERE organization_id = $1 AND run_id = $2`, org, runID); err != nil {
		return fmt.Errorf("release free opportunity run: %w", err)
	}
	return nil
}

const runColumns = `id, week, trigger, status, free, max_credits, credits_charged, opportunities, skip_reason, error, started_at, finished_at`

func scanRun(r pgx.Row) (Run, error) {
	var run Run
	err := r.Scan(&run.ID, &run.Week, &run.Trigger, &run.Status, &run.Free, &run.MaxCredits, &run.CreditsCharged,
		&run.Opportunities, &run.SkipReason, &run.Error, &run.StartedAt, &run.FinishedAt)
	return run, err
}

// Run reads one run of a website.
func (s Store) Run(ctx context.Context, org, projectID, runID string) (Run, error) {
	run, err := scanRun(s.DB.QueryRow(ctx, `SELECT `+runColumns+` FROM go_opportunity_runs
		WHERE id = $1 AND project_id = $2 AND organization_id = $3`, runID, projectID, org))
	if errors.Is(err, pgx.ErrNoRows) {
		return Run{}, ErrNotFound
	}
	if err != nil {
		return Run{}, fmt.Errorf("read opportunity run: %w", err)
	}
	return run, nil
}

// LatestRun is the website's most recent run, or nil.
func (s Store) LatestRun(ctx context.Context, org, projectID string) (*Run, error) {
	run, err := scanRun(s.DB.QueryRow(ctx, `SELECT `+runColumns+` FROM go_opportunity_runs
		WHERE project_id = $1 AND organization_id = $2 ORDER BY started_at DESC LIMIT 1`, projectID, org))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read latest opportunity run: %w", err)
	}
	return &run, nil
}

// FinishRun closes a run.
func (s Store) FinishRun(ctx context.Context, org, runID, status, skipReason, errText string, credits, count int) error {
	_, err := s.DB.Exec(ctx, `UPDATE go_opportunity_runs SET status = $3, skip_reason = $4, error = $5,
		credits_charged = $6, opportunities = $7, finished_at = now()
		WHERE id = $1 AND organization_id = $2 AND status = 'running'`, runID, org, status, skipReason, truncate(errText, 500), credits, count)
	if err != nil {
		return fmt.Errorf("finish opportunity run: %w", err)
	}
	return nil
}

// FailStale closes runs a restart left running. The week stays used (the
// provider may already have been paid, so the run is never started again), but
// a free run that saved no opportunities charged the customer nothing, so its
// free run is given back.
func (s Store) FailStale(ctx context.Context, olderThan time.Time) (int64, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin fail stale opportunity runs: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `UPDATE go_opportunity_runs SET status = 'failed', error = 'The run was interrupted before it finished.', finished_at = now()
		WHERE status = 'running' AND started_at < $1 RETURNING id`, olderThan)
	if err != nil {
		return 0, fmt.Errorf("fail stale opportunity runs: %w", err)
	}
	failed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, fmt.Errorf("read stale opportunity runs: %w", err)
	}
	if len(failed) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM go_opportunity_free_runs f
			WHERE f.run_id = ANY($1) AND NOT EXISTS (SELECT 1 FROM go_opportunities o WHERE o.run_id = f.run_id)`, failed); err != nil {
			return 0, fmt.Errorf("give back free opportunity runs: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit fail stale opportunity runs: %w", err)
	}
	return int64(len(failed)), nil
}

// NewOpportunity is a card to store.
type NewOpportunity struct {
	Candidate  Candidate
	Enrichment *Enrichment
	Steps      []string
}

// SaveOpportunities stores a run's cards.
func (s Store) SaveOpportunities(ctx context.Context, org, projectID, runID string, items []NewOpportunity) error {
	batch := &pgx.Batch{}
	for _, it := range items {
		id, err := ids.New()
		if err != nil {
			return err
		}
		metrics, _ := json.Marshal(it.Candidate.Metrics)
		var enrichment []byte
		if it.Enrichment != nil {
			enrichment, _ = json.Marshal(it.Enrichment)
		}
		steps, _ := json.Marshal(it.Steps)
		batch.Queue(`INSERT INTO go_opportunities (id, run_id, organization_id, project_id, kind, query, page, dedupe_key, metrics, enrichment, impact_clicks, steps)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
			id, runID, org, projectID, string(it.Candidate.Kind), it.Candidate.Query, it.Candidate.Page, it.Candidate.DedupeKey,
			metrics, enrichment, it.Candidate.Impact, steps)
	}
	results := s.DB.SendBatch(ctx, batch)
	defer func() { _ = results.Close() }()
	for range items {
		if _, err := results.Exec(); err != nil {
			return fmt.Errorf("save opportunity: %w", err)
		}
	}
	return nil
}

const opportunityColumns = `id, run_id, kind, query, page, impact_clicks, metrics, enrichment, steps, status, status_at, created_at, COALESCE(draft_id, '')`

func scanOpportunity(r pgx.Row) (Opportunity, error) {
	var o Opportunity
	var metrics, enrichment, steps []byte
	var kind string
	if err := r.Scan(&o.ID, &o.RunID, &kind, &o.Query, &o.Page, &o.Impact, &metrics, &enrichment, &steps, &o.Status, &o.StatusAt, &o.CreatedAt, &o.DraftID); err != nil {
		return Opportunity{}, err
	}
	o.Kind = Kind(kind)
	if err := json.Unmarshal(metrics, &o.Metrics); err != nil {
		return Opportunity{}, fmt.Errorf("decode opportunity metrics: %w", err)
	}
	if len(enrichment) > 0 {
		o.Enrichment = new(Enrichment)
		if err := json.Unmarshal(enrichment, o.Enrichment); err != nil {
			return Opportunity{}, fmt.Errorf("decode opportunity enrichment: %w", err)
		}
	}
	if o.Kind == KindForeignHosts {
		// Use current guidance for existing reports that stored the old advice.
		o.Steps = foreignSteps()
	} else if err := json.Unmarshal(steps, &o.Steps); err != nil {
		return Opportunity{}, fmt.Errorf("decode opportunity steps: %w", err)
	}
	o.Action = Candidate{Kind: o.Kind, Page: o.Page}.Action()
	return o, nil
}

// OpportunitiesOfRun lists a run's cards, biggest impact first.
func (s Store) OpportunitiesOfRun(ctx context.Context, org, projectID, runID string) ([]Opportunity, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+opportunityColumns+` FROM go_opportunities
		WHERE run_id = $1 AND project_id = $2 AND organization_id = $3 ORDER BY impact_clicks DESC, id`, runID, projectID, org)
	if err != nil {
		return nil, fmt.Errorf("list opportunities: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Opportunity, error) { return scanOpportunity(r) })
}

// LatestOpportunities lists the cards of the website's newest run that has
// any (a skipped run has none, and must not hide last week's cards).
func (s Store) LatestOpportunities(ctx context.Context, org, projectID string) ([]Opportunity, error) {
	var runID string
	err := s.DB.QueryRow(ctx, `SELECT run_id FROM go_opportunities WHERE project_id = $1 AND organization_id = $2
		ORDER BY created_at DESC LIMIT 1`, projectID, org).Scan(&runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return []Opportunity{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find latest opportunities: %w", err)
	}
	return s.OpportunitiesOfRun(ctx, org, projectID, runID)
}

// SettledKeys are the dedupe keys of cards marked done or ignored since
// the given time, which are not suggested again.
func (s Store) SettledKeys(ctx context.Context, org, projectID string, since time.Time) (map[string]bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT DISTINCT dedupe_key FROM go_opportunities
		WHERE project_id = $1 AND organization_id = $2 AND status <> 'new' AND status_at >= $3`, projectID, org, since)
	if err != nil {
		return nil, fmt.Errorf("list settled opportunities: %w", err)
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("read settled opportunities: %w", err)
	}
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out, nil
}

// Opportunity reads one card of a website.
func (s Store) Opportunity(ctx context.Context, org, projectID, id string) (Opportunity, error) {
	o, err := scanOpportunity(s.DB.QueryRow(ctx, `SELECT `+opportunityColumns+` FROM go_opportunities
		WHERE id = $1 AND project_id = $2 AND organization_id = $3`, id, projectID, org))
	if errors.Is(err, pgx.ErrNoRows) {
		return Opportunity{}, ErrNotFound
	}
	return o, err
}

// SetStatus moves a card to new, done or ignored. A baseline is kept only for
// done. It reports ErrNotFound for another workspace's card.
func (s Store) SetStatus(ctx context.Context, org, projectID, id, status string, baseline *Baseline) error {
	var raw []byte
	if baseline != nil && status == StatusDone {
		raw, _ = json.Marshal(baseline)
	}
	var at any
	if status != StatusNew {
		at = time.Now().UTC()
	}
	tag, err := s.DB.Exec(ctx, `UPDATE go_opportunities SET status = $4, status_at = $5, baseline = $6
		WHERE id = $1 AND project_id = $2 AND organization_id = $3`, id, projectID, org, status, at, raw)
	if err != nil {
		return fmt.Errorf("set opportunity status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DoneItem is a card marked done, with the numbers it had then.
type DoneItem struct {
	Opportunity
	Baseline *Baseline
}

// DoneBefore lists cards marked done at or before cutoff, newest first.
func (s Store) DoneBefore(ctx context.Context, org, projectID string, cutoff time.Time, limit int) ([]DoneItem, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+opportunityColumns+`, baseline FROM go_opportunities
		WHERE project_id = $1 AND organization_id = $2 AND status = 'done' AND status_at <= $3
		ORDER BY status_at DESC LIMIT $4`, projectID, org, cutoff, limit)
	if err != nil {
		return nil, fmt.Errorf("list done opportunities: %w", err)
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DoneItem, error) {
		var item DoneItem
		var metrics, enrichment, steps, baseline []byte
		var kind string
		if err := r.Scan(&item.ID, &item.RunID, &kind, &item.Query, &item.Page, &item.Impact, &metrics, &enrichment, &steps,
			&item.Status, &item.StatusAt, &item.CreatedAt, &item.DraftID, &baseline); err != nil {
			return DoneItem{}, err
		}
		item.Kind = Kind(kind)
		if err := json.Unmarshal(metrics, &item.Metrics); err != nil {
			return DoneItem{}, fmt.Errorf("decode opportunity metrics: %w", err)
		}
		if len(baseline) > 0 {
			item.Baseline = new(Baseline)
			if err := json.Unmarshal(baseline, item.Baseline); err != nil {
				return DoneItem{}, fmt.Errorf("decode opportunity baseline: %w", err)
			}
		}
		return item, nil
	})
}

// CountDoneBefore says whether any card is old enough for a proof.
func (s Store) CountDoneBefore(ctx context.Context, org, projectID string, cutoff time.Time) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM go_opportunities
		WHERE project_id = $1 AND organization_id = $2 AND status = 'done' AND status_at <= $3`, projectID, org, cutoff).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count done opportunities: %w", err)
	}
	return n, nil
}

// CachedEnrichment returns the stored enrichment of keywords bought within
// maxAge for the same website and market, keyed by lower-case keyword.
func (s Store) CachedEnrichment(ctx context.Context, org, projectID string, keywords []string, location int, language string, maxAge time.Duration) (map[string]*Enrichment, error) {
	rows, err := s.DB.Query(ctx, `SELECT keyword, payload FROM go_opportunity_enrichment_cache
		WHERE project_id = $1 AND organization_id = $2 AND keyword = ANY($3) AND location_code = $4 AND language_code = $5
		  AND fetched_at > $6`, projectID, org, keywords, location, language, time.Now().Add(-maxAge))
	if err != nil {
		return nil, fmt.Errorf("read enrichment cache: %w", err)
	}
	defer rows.Close()
	out := map[string]*Enrichment{}
	for rows.Next() {
		var keyword string
		var payload []byte
		if err := rows.Scan(&keyword, &payload); err != nil {
			return nil, fmt.Errorf("read enrichment cache row: %w", err)
		}
		e := new(Enrichment)
		if json.Unmarshal(payload, e) == nil {
			out[keyword] = e
		}
	}
	return out, rows.Err()
}

// CacheEnrichment stores what was bought, so the same website, search and
// market within seven days is not bought twice.
func (s Store) CacheEnrichment(ctx context.Context, org, projectID, keyword string, location int, language string, e *Enrichment) error {
	payload, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("encode enrichment: %w", err)
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO go_opportunity_enrichment_cache (project_id, organization_id, keyword, location_code, language_code, payload)
		SELECT p.id, p.organization_id, $3, $4, $5, $6 FROM projects p WHERE p.id = $1 AND p.organization_id = $2
		ON CONFLICT (project_id, keyword, location_code, language_code)
		DO UPDATE SET payload = EXCLUDED.payload, fetched_at = now()`, projectID, org, keyword, location, language, payload)
	if err != nil {
		return fmt.Errorf("cache enrichment: %w", err)
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
