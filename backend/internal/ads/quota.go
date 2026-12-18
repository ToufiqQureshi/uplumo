package ads

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

// QuotaError means the day's Google Ads operations are used up.
type QuotaError struct{ Global bool }

func (e QuotaError) Error() string {
	if e.Global {
		return "Google Ads is at its daily limit for all Uplumo workspaces; it resets at 00:00 UTC."
	}
	return "Daily Google Ads limit reached for this workspace; resets at 00:00 UTC."
}

// Quota counts Google Ads API operations per UTC day in Postgres: one row per
// workspace and one total row (an empty organization_id). Google counts every
// operation of a request, failed or not, so reserved operations are never
// given back.
type Quota struct {
	DB *pgxpool.Pool
	// PerWorkspace and Total override the catalog limits; tests only.
	PerWorkspace, Total int
	Now                 func() time.Time
}

func (q Quota) limits() (int, int) {
	perOrg, total := q.PerWorkspace, q.Total
	if perOrg == 0 {
		perOrg = plans.AdsGoogleDailyOpsPerWorkspace
	}
	if total == 0 {
		total = plans.AdsGoogleDailyOpsTotal
	}
	return perOrg, total
}

func (q Quota) day() string {
	now := time.Now
	if q.Now != nil {
		now = q.Now
	}
	return now().UTC().Format(time.DateOnly)
}

// Reserve takes ops from the workspace's and the total day's allowance in one
// transaction, or takes nothing and returns a QuotaError.
func (q Quota) Reserve(ctx context.Context, org, provider string, ops int) error {
	if ops <= 0 {
		return errors.New("reserve Google Ads operations: none requested")
	}
	perOrg, total := q.limits()
	day := q.day()
	tx, err := q.DB.Begin(ctx)
	if err != nil {
		return fmt.Errorf("reserve Google Ads operations: %w", err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	for _, row := range []struct {
		org    string
		limit  int
		global bool
	}{{org, perOrg, false}, {"", total, true}} {
		if _, err := tx.Exec(ctx, `INSERT INTO go_ads_api_usage (organization_id,provider,day,ops) VALUES ($1,$2,$3,0) ON CONFLICT DO NOTHING`, row.org, provider, day); err != nil {
			return fmt.Errorf("reserve Google Ads operations: %w", err)
		}
		tag, err := tx.Exec(ctx, `UPDATE go_ads_api_usage SET ops=ops+$4 WHERE organization_id=$1 AND provider=$2 AND day=$3 AND ops+$4<=$5`, row.org, provider, day, ops, row.limit)
		if err != nil {
			return fmt.Errorf("reserve Google Ads operations: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return QuotaError{Global: row.global}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("reserve Google Ads operations: %w", err)
	}
	return nil
}

// Left is how many operations the workspace can still use today, which is
// never more than the total day's remainder, and the workspace's daily limit.
func (q Quota) Left(ctx context.Context, org, provider string) (left, limit int, err error) {
	perOrg, total := q.limits()
	var usedOrg, usedTotal int
	err = q.DB.QueryRow(ctx, `SELECT coalesce(sum(ops) FILTER (WHERE organization_id=$1),0),coalesce(sum(ops) FILTER (WHERE organization_id=''),0)
		FROM go_ads_api_usage WHERE provider=$2 AND day=$3 AND organization_id IN ($1,'')`, org, provider, q.day()).Scan(&usedOrg, &usedTotal)
	if err != nil {
		return 0, 0, err
	}
	return max(0, min(perOrg-usedOrg, total-usedTotal)), perOrg, nil
}
