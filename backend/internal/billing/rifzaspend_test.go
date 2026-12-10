package billing

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// rifzaGuard is a charging guard and a workspace with a GrowMy add-on that
// has rifzaCredits left and workspaceCredits of its own.
func rifzaGuard(t *testing.T, rifzaCredits, workspaceCredits int64) (*SpendGuard, string) {
	t.Helper()
	pool := setupTestDB(t)
	ledger := NewCreditLedgerService(pool)
	guard, err := NewSpendGuard(pool, ledger, noDailyLimit, true, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	org := spendOrg(t.Context(), t, pool, workspaceCredits)
	if _, err := pool.Exec(t.Context(), `INSERT INTO go_rifza_access (organization_id, active_until, credits_left) VALUES ($1, now() + interval '10 days', $2)`, org, rifzaCredits); err != nil {
		t.Fatal(err)
	}
	return guard, org
}

func rifzaLeft(t *testing.T, g *SpendGuard, org string) int64 {
	t.Helper()
	var left int64
	if err := g.db.QueryRow(t.Context(), `SELECT credits_left FROM go_rifza_access WHERE organization_id = $1`, org).Scan(&left); err != nil {
		t.Fatal(err)
	}
	return left
}

func TestRifzaWorkSpendsRifzaCreditsNotTheWorkspaces(t *testing.T) {
	g, org := rifzaGuard(t, 1000, 700)
	ctx := spend.WithRifzaMeter(spend.WithRifzaCredits(t.Context()))
	hold, err := g.Hold(ctx, spend.Request{OrganizationID: org, Feature: spend.AIAssistant, EstimateUSD: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	if got := rifzaLeft(t, g, org); got != 1000-640 {
		t.Fatalf("rifza credits while held = %d, want 1000 less the 640-credit ceiling", got)
	}
	if err := spend.SettleProviderCost(ctx, hold, 0.1, 0.1, "chat"); err != nil {
		t.Fatal(err)
	}
	if got := rifzaLeft(t, g, org); got != 1000-128 {
		t.Fatalf("rifza credits after settle = %d, want 872: only the real 128 credits kept", got)
	}
	if got := spend.RifzaCreditsCharged(ctx); got != 128 {
		t.Fatalf("meter = %d, want 128", got)
	}
	if bal, _ := g.ledger.GetBalance(t.Context(), org); bal != 700 {
		t.Fatalf("workspace credits = %d, want untouched 700", bal)
	}
	var spent float64
	if err := g.db.QueryRow(t.Context(), `SELECT COALESCE(sum(cost_usd),0)::float8 FROM go_provider_spend WHERE organization_id = $1`, org).Scan(&spent); err != nil || spent < 0.099 {
		t.Fatalf("provider spend recorded = %v, %v; want the $0.10 for the daily limits", spent, err)
	}
	if err := spend.SettleProviderCost(ctx, hold, 0.1, 0.1, "chat"); err == nil {
		t.Fatal("a hold settled twice")
	}
	if got := rifzaLeft(t, g, org); got != 872 {
		t.Fatalf("double settle changed rifza credits to %d", got)
	}
}

func TestRifzaWorkIsRefusedWhenRifzaCreditsRunOut(t *testing.T) {
	g, org := rifzaGuard(t, 100, 5000)
	ctx := spend.WithRifzaCredits(t.Context())
	if _, err := g.Hold(ctx, spend.Request{OrganizationID: org, Feature: spend.AIAssistant, EstimateUSD: 0.5}); !errors.Is(err, spend.ErrNoRifzaCredits) || !spend.Refused(err) {
		t.Fatalf("hold over the rifza credits = %v, want ErrNoRifzaCredits", err)
	}
	if bal, _ := g.ledger.GetBalance(t.Context(), org); bal != 5000 {
		t.Fatalf("workspace credits used without asking: %d", bal)
	}
	if _, err := g.db.Exec(t.Context(), `UPDATE go_rifza_access SET credits_left = 9999, active_until = now() - interval '1 hour' WHERE organization_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Hold(ctx, spend.Request{OrganizationID: org, Feature: spend.AIAssistant, EstimateUSD: 0.5}); !errors.Is(err, spend.ErrNoRifzaCredits) {
		t.Fatalf("hold on an ended add-on = %v, want ErrNoRifzaCredits", err)
	}
	// The customer said yes to the plan's credits: the same work without the
	// GrowMy mark spends workspace credits.
	hold, err := g.Hold(t.Context(), spend.Request{OrganizationID: org, Feature: spend.AIAssistant, EstimateUSD: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	if err := hold.Settle(t.Context(), 0.1); err != nil {
		t.Fatal(err)
	}
	if bal, _ := g.ledger.GetBalance(t.Context(), org); bal != 5000-128 {
		t.Fatalf("workspace credits = %d, want 128 spent", bal)
	}
}

func TestParallelRifzaHoldsNeverSpendPastTheCredits(t *testing.T) {
	g, org := rifzaGuard(t, 640*3, 0)
	ctx := spend.WithRifzaCredits(t.Context())
	var wg sync.WaitGroup
	var mu sync.Mutex
	held := 0
	for range 8 {
		wg.Go(func() {
			if _, err := g.Hold(ctx, spend.Request{OrganizationID: org, Feature: spend.AIAssistant, EstimateUSD: 0.5}); err == nil {
				mu.Lock()
				held++
				mu.Unlock()
			} else if !errors.Is(err, spend.ErrNoRifzaCredits) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if held != 3 || rifzaLeft(t, g, org) != 0 {
		t.Fatalf("held %d with %d left; want exactly 3 and nothing below zero", held, rifzaLeft(t, g, org))
	}
}

func TestStaleRifzaHoldsAreGivenBack(t *testing.T) {
	g, org := rifzaGuard(t, 1000, 0)
	if _, err := g.Hold(spend.WithRifzaCredits(t.Context()), spend.Request{OrganizationID: org, Feature: spend.AIAssistant, EstimateUSD: 0.5}); err != nil {
		t.Fatal(err)
	}
	if n, err := g.ledger.ReleaseStaleRifzaHolds(t.Context()); err != nil || n != 0 {
		t.Fatalf("fresh hold released: %d, %v", n, err)
	}
	if _, err := g.db.Exec(t.Context(), `UPDATE go_rifza_holds SET created_at = now() - interval '2 hours' WHERE organization_id = $1`, org); err != nil {
		t.Fatal(err)
	}
	if n, err := g.ledger.ReleaseStaleRifzaHolds(context.Background()); err != nil || n != 1 {
		t.Fatalf("stale hold released: %d, %v", n, err)
	}
	if got := rifzaLeft(t, g, org); got != 1000 {
		t.Fatalf("rifza credits = %d, want all 1000 back", got)
	}
	if n, _ := g.ledger.ReleaseStaleRifzaHolds(t.Context()); n != 0 {
		t.Fatalf("released again: %d", n)
	}
}

func TestRifzaHoldsCountTowardTheDailyLimit(t *testing.T) {
	g, org := rifzaGuard(t, 100000, 0)
	g.dailyLimitUSD = 1
	ctx := spend.WithRifzaCredits(t.Context())
	if _, err := g.Hold(ctx, spend.Request{OrganizationID: org, Feature: spend.AIAssistant, EstimateUSD: 0.6}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Hold(ctx, spend.Request{OrganizationID: org, Feature: spend.AIAssistant, EstimateUSD: 0.6}); !errors.Is(err, spend.ErrPaused) {
		t.Fatalf("second hold past the daily limit = %v, want ErrPaused", err)
	}
}
