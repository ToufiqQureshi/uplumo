package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

// AdsAccess is a workspace's Uplumo Ads add-on: which tier, until when. Staff
// workspaces always have it.
type AdsAccess struct {
	Active      bool       `json:"active"`
	PackID      string     `json:"packId,omitempty"`
	PeriodStart *time.Time `json:"periodStart"`
	ActiveUntil *time.Time `json:"activeUntil"`
	Periods     int        `json:"periods"`
	Unlimited   bool       `json:"unlimited"`
}

// grantAdsTx starts or extends the Uplumo Ads add-on after a paid purchase.
// The same tier while it runs adds its days to the end and one period of ad
// spend allowance. Any other tier, or one that has ended, starts a new
// period now at the bought tier, at the full price: nothing is prorated.
func grantAdsTx(ctx context.Context, tx pgx.Tx, org string, pack plans.Pack) error {
	if pack.AdsDays <= 0 {
		return errors.New("ads add-on without days")
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO go_ads_access (organization_id, pack_id, period_start, active_until, periods)
		VALUES ($1, $2, now(), now() + make_interval(days => $3), 1)
		ON CONFLICT (organization_id) DO UPDATE SET
			period_start = CASE WHEN go_ads_access.pack_id = EXCLUDED.pack_id AND go_ads_access.active_until > now()
				THEN go_ads_access.period_start ELSE now() END,
			periods = CASE WHEN go_ads_access.pack_id = EXCLUDED.pack_id AND go_ads_access.active_until > now()
				THEN go_ads_access.periods + 1 ELSE 1 END,
			active_until = CASE WHEN go_ads_access.pack_id = EXCLUDED.pack_id AND go_ads_access.active_until > now()
				THEN go_ads_access.active_until ELSE now() END + make_interval(days => $3),
			pack_id = EXCLUDED.pack_id,
			updated_at = now()`, org, pack.ID, pack.AdsDays)
	if err != nil {
		return fmt.Errorf("grant ads add-on: %w", err)
	}
	return nil
}

// AdsStatus is orgID's Uplumo Ads add-on now.
func (s *Service) AdsStatus(ctx context.Context, orgID string) (AdsAccess, error) {
	unlimited, err := s.IsUnlimited(ctx, orgID)
	if err != nil {
		return AdsAccess{}, err
	}
	var out AdsAccess
	var start, until time.Time
	err = s.repo.db.QueryRow(ctx, `SELECT pack_id, period_start, active_until, periods FROM go_ads_access WHERE organization_id = $1`, orgID).
		Scan(&out.PackID, &start, &until, &out.Periods)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return AdsAccess{}, fmt.Errorf("read ads add-on: %w", err)
	default:
		out.PeriodStart, out.ActiveUntil = &start, &until
		out.Active = until.After(time.Now())
	}
	if unlimited {
		out.Active, out.Unlimited = true, true
	}
	return out, nil
}

// AdsOffer is the add-on now, the tiers on sale and whether this workspace
// can buy them: its plan must allow it and payments must be set up.
type AdsOffer struct {
	AdsAccess
	Tiers  []plans.Pack `json:"tiers"`
	CanBuy bool         `json:"canBuy"`
}

// EnableAds starts selling Uplumo Ads tiers. The server calls it only when
// Uplumo Ads runs.
func (s *Service) EnableAds() { s.adsOn = true }

// AdsCanBuy reports whether orgID may buy an Uplumo Ads tier.
func (s *Service) AdsCanBuy(ctx context.Context, orgID string) (bool, error) {
	if !s.adsOn || !s.PaymentsConfigured() {
		return false, nil
	}
	unlimited, err := s.IsUnlimited(ctx, orgID)
	if err != nil || unlimited {
		return false, err
	}
	return s.Allows(ctx, orgID, plans.AdsAddOn)
}

// AdsOffer reads orgID's add-on and whether it can buy or change tier.
func (s *Service) AdsOffer(ctx context.Context, orgID string) (AdsOffer, error) {
	access, err := s.AdsStatus(ctx, orgID)
	if err != nil {
		return AdsOffer{}, err
	}
	out := AdsOffer{AdsAccess: access, Tiers: plans.AdsPacks()}
	if out.CanBuy, err = s.AdsCanBuy(ctx, orgID); err != nil {
		return AdsOffer{}, err
	}
	return out, nil
}
