package billing

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// holdRifza sets credits aside from the workspace's GrowMy add-on for one
// paid call (DataForSEO or a model) GrowMy makes. The daily limits are checked
// under the same per-workspace lock as any other hold. The workspace's own
// credits are not touched; a running add-on without enough GrowMy credits is
// refused with spend.ErrNoRifzaCredits so GrowMy can ask first.
func (g *SpendGuard) holdRifza(ctx context.Context, req spend.Request, h *creditHold, credits int64) (spend.Hold, error) {
	tx, err := g.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin rifza hold: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('spend:' || $1, 0))`, req.OrganizationID); err != nil {
		return nil, fmt.Errorf("lock workspace spend: %w", err)
	}
	if err := g.checkDaily(ctx, tx, req.EstimateUSD); err != nil {
		return nil, err
	}
	if err := g.checkWorkspaceDaily(ctx, tx, req.OrganizationID, req.EstimateUSD); err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `UPDATE go_rifza_access SET credits_left = credits_left - $2, updated_at = now()
		WHERE organization_id = $1 AND active_until > now() AND credits_left >= $2`, req.OrganizationID, credits)
	if err != nil {
		return nil, fmt.Errorf("hold rifza credits: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return nil, spend.ErrNoRifzaCredits
	}
	id := generateID("rzh")
	if _, err := tx.Exec(ctx, `INSERT INTO go_rifza_holds (id, organization_id, feature, endpoint, held_credits) VALUES ($1, $2, $3, $4, $5)`,
		id, req.OrganizationID, string(req.Feature), req.Endpoint, credits); err != nil {
		return nil, fmt.Errorf("record rifza hold: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit rifza hold: %w", err)
	}
	h.rifzaHoldID, h.reserved = id, credits
	return h, nil
}

// settleRifza charges the call's real cost to the GrowMy hold, gives the rest
// back to the add-on and records the provider spend. A hold already settled
// or released changes nothing, so it can never refund twice.
func (g *SpendGuard) settleRifza(ctx context.Context, h *creditHold, providerCostUSD, customerCostUSD float64, endpoint string) error {
	charged := min(CreditsForUSD(customerCostUSD), h.reserved)
	if CreditsForUSD(customerCostUSD) > h.reserved {
		g.logger.WarnContext(ctx, "provider cost exceeded the rifza hold",
			"organization", h.org, "feature", h.feature, "endpoint", endpoint,
			"held_credits", h.reserved, "actual_credits", CreditsForUSD(customerCostUSD))
	}
	err := pgdb.InTx(ctx, g.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE go_rifza_holds SET status = 'settled', charged_credits = $2, settled_at = now()
			WHERE id = $1 AND status = 'held'`, h.rifzaHoldID, charged)
		if err != nil {
			return fmt.Errorf("settle rifza hold: %w", err)
		}
		if tag.RowsAffected() == 1 && h.reserved > charged {
			if _, err := tx.Exec(ctx, `UPDATE go_rifza_access SET credits_left = credits_left + $2, updated_at = now()
				WHERE organization_id = $1`, h.org, h.reserved-charged); err != nil {
				return fmt.Errorf("give back unused rifza credits: %w", err)
			}
		}
		if providerCostUSD > 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO go_provider_spend (organization_id, feature, cost_usd) VALUES ($1, $2, $3)`,
				h.org, string(h.feature), providerCostUSD); err != nil {
				return fmt.Errorf("log rifza provider spend: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	spend.RecordRifzaCredits(ctx, charged)
	return nil
}

// rifzaHoldStaleAge is how long a GrowMy hold may stay open. GrowMy calls are
// bounded far below it; one still open was cut off by a restart.
const rifzaHoldStaleAge = time.Hour

// ReleaseStaleRifzaHolds gives back the GrowMy credits of holds a restart
// left open. GrowMy credits are an allowance, not money, so the customer gets
// the benefit of the doubt; the provider cost of such a call, if any, is
// Uplumo's. It returns how many holds it released.
func (s *CreditLedgerService) ReleaseStaleRifzaHolds(ctx context.Context) (int64, error) {
	var released int64
	err := pgdb.InTx(ctx, s.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE go_rifza_holds SET status = 'released', settled_at = now()
			WHERE status = 'held' AND created_at < $1 RETURNING organization_id, held_credits`, time.Now().Add(-rifzaHoldStaleAge))
		if err != nil {
			return fmt.Errorf("release stale rifza holds: %w", err)
		}
		back := map[string]int64{}
		for rows.Next() {
			var org string
			var credits int64
			if err := rows.Scan(&org, &credits); err != nil {
				rows.Close()
				return fmt.Errorf("read stale rifza hold: %w", err)
			}
			back[org] += credits
			released++
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("release stale rifza holds: %w", err)
		}
		for org, credits := range back {
			if _, err := tx.Exec(ctx, `UPDATE go_rifza_access SET credits_left = credits_left + $2, updated_at = now() WHERE organization_id = $1`, org, credits); err != nil {
				return fmt.Errorf("give back stale rifza credits: %w", err)
			}
		}
		return nil
	})
	return released, err
}
