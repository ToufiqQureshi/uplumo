package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

// RifzaAccess is a workspace's GrowMy add-on: until when it runs and the
// GrowMy credits left. Staff workspaces always have it.
type RifzaAccess struct {
	Active      bool       `json:"active"`
	ActiveUntil *time.Time `json:"activeUntil"`
	CreditsLeft int64      `json:"creditsLeft"`
	Unlimited   bool       `json:"unlimited"`
}

// grantRifzaTx starts or extends the GrowMy add-on after a paid purchase:
// the days count from the end of the time already bought when that is
// later than now, so renewing early loses nothing. Unused credits of a
// running period are kept; an ended period's are not.
func grantRifzaTx(ctx context.Context, tx pgx.Tx, org string, days int, credits int64) error {
	if days <= 0 {
		return errors.New("rifza add-on without days")
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO go_rifza_access (organization_id, active_until, credits_left)
		VALUES ($1, now() + make_interval(days => $2), $3)
		ON CONFLICT (organization_id) DO UPDATE SET
			credits_left = CASE WHEN go_rifza_access.active_until > now()
				THEN go_rifza_access.credits_left ELSE 0 END + EXCLUDED.credits_left,
			active_until = GREATEST(go_rifza_access.active_until, now()) + make_interval(days => $2),
			updated_at = now()`, org, days, credits)
	if err != nil {
		return fmt.Errorf("grant rifza add-on: %w", err)
	}
	return nil
}

// RifzaStatus is orgID's GrowMy add-on now.
func (s *Service) RifzaStatus(ctx context.Context, orgID string) (RifzaAccess, error) {
	unlimited, err := s.IsUnlimited(ctx, orgID)
	if err != nil {
		return RifzaAccess{}, err
	}
	var out RifzaAccess
	var until time.Time
	err = s.repo.db.QueryRow(ctx, `SELECT active_until, credits_left FROM go_rifza_access WHERE organization_id = $1`, orgID).Scan(&until, &out.CreditsLeft)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return RifzaAccess{}, fmt.Errorf("read rifza add-on: %w", err)
	default:
		out.ActiveUntil = &until
		out.Active = until.After(time.Now())
		if !out.Active {
			out.CreditsLeft = 0
		}
	}
	if unlimited {
		out.Active, out.Unlimited = true, true
	}
	return out, nil
}

// RifzaOffer is the add-on now and whether this workspace can buy it: its
// plan must allow it and payments must be set up.
type RifzaOffer struct {
	RifzaAccess
	Pack   plans.Pack `json:"pack"`
	CanBuy bool       `json:"canBuy"`
}

// RifzaOffer reads orgID's add-on and whether it can buy or renew it.
func (s *Service) RifzaOffer(ctx context.Context, orgID string) (RifzaOffer, error) {
	access, err := s.RifzaStatus(ctx, orgID)
	if err != nil {
		return RifzaOffer{}, err
	}
	pack, _ := plans.GetPack(plans.RifzaPackID)
	out := RifzaOffer{RifzaAccess: access, Pack: pack}
	if !access.Unlimited && s.PaymentsConfigured() {
		if out.CanBuy, err = s.Allows(ctx, orgID, pack.Feature); err != nil {
			return RifzaOffer{}, err
		}
	}
	return out, nil
}

// RifzaGate answers whether a workspace has the GrowMy add-on; it is what
// GrowMy checks before every brief, email and chat.
type RifzaGate struct{ svc *Service }

// RifzaGate returns the gate for the GrowMy add-on.
func (s *Service) RifzaGate() RifzaGate { return RifzaGate{svc: s} }

// HasPaidPlan reports whether orgID's GrowMy add-on is running.
func (g RifzaGate) HasPaidPlan(ctx context.Context, orgID string) (bool, error) {
	access, err := g.svc.RifzaStatus(ctx, orgID)
	return access.Active, err
}
