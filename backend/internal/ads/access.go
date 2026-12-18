package ads

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

// ErrAddonRequired means the workspace has no running Uplumo Ads add-on.
var ErrAddonRequired = errors.New("the Uplumo Ads add-on is required")

// Billing answers the account-level questions that live in billing.
type Billing interface {
	// IsUnlimited reports a staff workspace: no add-on needed, no limits.
	IsUnlimited(ctx context.Context, org string) (bool, error)
	// AdsCanBuy reports whether the workspace's plan lets it buy a tier.
	AdsCanBuy(ctx context.Context, org string) (bool, error)
}

// Access is a workspace's Uplumo Ads add-on now.
type Access struct {
	Active      bool
	Unlimited   bool
	Pack        plans.Pack
	PeriodStart time.Time
	ActiveUntil time.Time
	// Periods is how many 30-day purchases of this tier are running in a row;
	// each adds one period of ad spend allowance.
	Periods int
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func readAccess(ctx context.Context, q rowQuerier, org string, lock bool) (Access, error) {
	var a Access
	var packID string
	query := `SELECT pack_id, period_start, active_until, periods FROM go_ads_access WHERE organization_id = $1`
	if lock {
		query += ` FOR UPDATE`
	}
	err := q.QueryRow(ctx, query, org).Scan(&packID, &a.PeriodStart, &a.ActiveUntil, &a.Periods)
	if errors.Is(err, pgx.ErrNoRows) {
		return Access{}, nil
	}
	if err != nil {
		return Access{}, fmt.Errorf("read ads add-on: %w", err)
	}
	pack, ok := plans.GetPack(packID)
	a.Pack = pack
	a.Active = ok && pack.IsAds() && a.ActiveUntil.After(time.Now())
	return a, nil
}

// Access reads the workspace's add-on. A staff workspace is always active.
func (s Service) Access(ctx context.Context, org string) (Access, error) {
	unlimited, err := s.Billing.IsUnlimited(ctx, org)
	if err != nil {
		return Access{}, err
	}
	a, err := readAccess(ctx, s.Repo.DB, org, false)
	if err != nil {
		return Access{}, err
	}
	if unlimited {
		a.Active, a.Unlimited = true, true
	}
	return a, nil
}

func (s Service) requireAddon(ctx context.Context, org string) (Access, error) {
	a, err := s.Access(ctx, org)
	if err != nil {
		return Access{}, err
	}
	if !a.Active {
		return Access{}, ErrAddonRequired
	}
	return a, nil
}

// limitMicros is the ad budget the tier allows for periods periods in
// currency. INR and USD use the tier's own limit; any other currency converts
// the USD limit with the ECB daily rate, and fails when there is no rate.
func (s Service) limitMicros(ctx context.Context, pack plans.Pack, periods int, currency string) (int64, error) {
	if whole := pack.AdSpendLimit(currency); whole > 0 {
		return whole * int64(periods) * 1_000_000, nil
	}
	perUSD, err := s.FX.perUSD(ctx, currency)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(float64(pack.AdSpendUSD*int64(periods)) * perUSD * 1_000_000)), nil
}

// spendShare is the share of the tier's limit already counted, summed over
// the currencies of the campaigns launched since the period began.
func (s Service) spendShare(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, org string, a Access) (float64, error) {
	rows, err := q.Query(ctx, `SELECT launched_currency, sum(launched_budget_micros)::bigint FROM go_ads_campaigns
		WHERE organization_id=$1 AND launched_at >= $2 GROUP BY launched_currency`, org, a.PeriodStart)
	if err != nil {
		return 0, err
	}
	type spent struct {
		currency string
		micros   int64
	}
	used, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (spent, error) {
		var s spent
		return s, row.Scan(&s.currency, &s.micros)
	})
	if err != nil {
		return 0, err
	}
	var share float64
	for _, u := range used {
		limit, err := s.limitMicros(ctx, a.Pack, a.Periods, u.currency)
		if err != nil {
			return 0, err
		}
		share += float64(u.micros) / float64(limit)
	}
	return share, nil
}

// LimitError is a tier limit the customer reached.
type LimitError string

func (e LimitError) Error() string { return string(e) }

// reserveSpend counts a campaign's total budget against the tier's limit for
// the period. The workspace's add-on row is locked, so two launches at once
// cannot both pass. release undoes the count when the launch then fails
// without reaching Google. A campaign already counted in this period is not
// counted twice.
func (s Service) reserveSpend(ctx context.Context, scope Scope, c Campaign, connection Connection, a Access) (release func(), err error) {
	noop := func() {}
	if a.Unlimited {
		return noop, nil
	}
	budget := c.Draft.BudgetMicros
	// Warm the exchange rate before the lock so the lock is not held on the network.
	if _, err := s.limitMicros(ctx, a.Pack, a.Periods, connection.Currency); err != nil {
		return nil, LimitError("Uplumo cannot check the spend limit for " + connection.Currency + " right now. Try again later.")
	}
	tx, err := s.Repo.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	locked, err := readAccess(ctx, tx, scope.Organization, true)
	if err != nil {
		return nil, err
	}
	if !locked.Active {
		return nil, ErrAddonRequired
	}
	var previous struct {
		At       *time.Time
		Budget   *int64
		Currency *string
	}
	if err := tx.QueryRow(ctx, `SELECT launched_at, launched_budget_micros, launched_currency FROM go_ads_campaigns WHERE id=$1 AND organization_id=$2 FOR UPDATE`,
		c.ID, scope.Organization).Scan(&previous.At, &previous.Budget, &previous.Currency); err != nil {
		return nil, err
	}
	if previous.At != nil && !previous.At.Before(locked.PeriodStart) {
		return noop, nil
	}
	share, err := s.spendShare(ctx, tx, scope.Organization, locked)
	if err != nil {
		return nil, LimitError("Uplumo cannot check the spend limit right now. Try again later.")
	}
	limit, err := s.limitMicros(ctx, locked.Pack, locked.Periods, connection.Currency)
	if err != nil {
		return nil, LimitError("Uplumo cannot check the spend limit for " + connection.Currency + " right now. Try again later.")
	}
	if share+float64(budget)/float64(limit) > 1+1e-9 {
		left := max(0, int64((1-share)*float64(limit)))
		return nil, LimitError(fmt.Sprintf("This budget is over your %s limit of %s for this period; %s of it is left. Lower the budget or buy a bigger tier.",
			locked.Pack.Name, formatMoney(limit, connection.Currency), formatMoney(left, connection.Currency)))
	}
	if _, err := tx.Exec(ctx, `UPDATE go_ads_campaigns SET launched_at=now(), launched_budget_micros=$2, launched_currency=$3 WHERE id=$1`, c.ID, budget, connection.Currency); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = s.Repo.DB.Exec(cleanup, `UPDATE go_ads_campaigns SET launched_at=$2, launched_budget_micros=$3, launched_currency=$4 WHERE id=$1`,
			c.ID, previous.At, previous.Budget, previous.Currency)
	}, nil
}

// SpendUse is the ad budget counted this period, in the connected account's
// currency, against its limit.
type SpendUse struct {
	UsedMicros  int64 `json:"usedMicros"`
	LimitMicros int64 `json:"limitMicros"`
}

// spendUse reads the meter for currency; nil when it cannot be converted.
func (s Service) spendUse(ctx context.Context, org string, a Access, currency string) (*SpendUse, error) {
	if a.Unlimited || !a.Active {
		return nil, nil
	}
	limit, err := s.limitMicros(ctx, a.Pack, a.Periods, currency)
	if err != nil {
		if errors.Is(err, ErrRatesUnavailable) {
			return nil, nil
		}
		return nil, err
	}
	share, err := s.spendShare(ctx, s.Repo.DB, org, a)
	if err != nil {
		if errors.Is(err, ErrRatesUnavailable) {
			return nil, nil
		}
		return nil, err
	}
	return &SpendUse{UsedMicros: int64(share * float64(limit)), LimitMicros: limit}, nil
}

func formatMoney(micros int64, currency string) string {
	whole, cents := micros/1_000_000, micros%1_000_000/10_000
	return fmt.Sprintf("%s %d.%02d", currency, whole, cents)
}
