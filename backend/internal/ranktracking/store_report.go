package ranktracking

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Report returns the stored report of a config, or nil when none was bought.
func (s Store) Report(ctx context.Context, configID string) (*StoredReport, error) {
	var r StoredReport
	err := s.DB.QueryRow(ctx, `SELECT domain, location_code, language_code, status, payload, error_message, started_at, fetched_at
		FROM go_rank_domain_reports WHERE config_id = $1`, configID).
		Scan(&r.Domain, &r.LocationCode, &r.LanguageCode, &r.Status, &r.Payload, &r.Error, &r.StartedAt, &r.FetchedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read domain report: %w", err)
	}
	return &r, nil
}

// ClaimReport starts a purchase unless one is running (and not abandoned) or a
// fresh report for the same market is stored. The row lock makes concurrent
// clicks take turns, so only one of them buys.
func (s Store) ClaimReport(ctx context.Context, cfg Config, now time.Time) (time.Time, bool, error) {
	var claimedAt time.Time
	err := s.DB.QueryRow(ctx, `INSERT INTO go_rank_domain_reports (config_id, project_id, domain, location_code, language_code, status, started_at)
		VALUES ($1, $2, $8, $3, $4, 'pending', $5)
		ON CONFLICT (config_id) DO UPDATE SET status = 'pending', started_at = EXCLUDED.started_at,
			domain = EXCLUDED.domain, location_code = EXCLUDED.location_code, language_code = EXCLUDED.language_code, error_message = NULL
		WHERE NOT (go_rank_domain_reports.status = 'pending' AND go_rank_domain_reports.started_at > $5 - make_interval(secs => $6))
			AND NOT (go_rank_domain_reports.status = 'ready' AND go_rank_domain_reports.fetched_at > $5 - make_interval(secs => $7)
				AND go_rank_domain_reports.domain = EXCLUDED.domain
				AND go_rank_domain_reports.location_code = EXCLUDED.location_code
				AND go_rank_domain_reports.language_code = EXCLUDED.language_code)
		RETURNING started_at`,
		cfg.ID, cfg.ProjectID, cfg.LocationCode, cfg.LanguageCode, now.UTC(), reportClaimTTL.Seconds(), ReportMaxAge.Seconds(), reportTarget(cfg.Domain)).Scan(&claimedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("claim domain report: %w", err)
	}
	return claimedAt, true, nil
}

// FinishReport stores the outcome of the claim that started at claimedAt.
func (s Store) FinishReport(ctx context.Context, configID string, claimedAt, finishedAt time.Time, status string, report *DomainReport, message *string) error {
	_, err := s.DB.Exec(ctx, `UPDATE go_rank_domain_reports
		SET status = $3, payload = COALESCE($4, payload), error_message = $5,
			fetched_at = CASE WHEN $3 = 'ready' THEN $6 ELSE fetched_at END
		WHERE config_id = $1 AND started_at = $2`, configID, claimedAt, status, report, message, finishedAt.UTC())
	if err != nil {
		return fmt.Errorf("store domain report: %w", err)
	}
	return nil
}
