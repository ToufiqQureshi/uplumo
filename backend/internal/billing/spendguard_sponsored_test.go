package billing

import (
	"bytes"
	"context"
	"log/slog"
	"math"
	"strings"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

func loggedGuard(t *testing.T, buf *bytes.Buffer) (*SpendGuard, *CreditLedgerService) {
	t.Helper()
	pool := setupTestDB(t)
	ledger := NewCreditLedgerService(pool)
	guard, err := NewSpendGuard(pool, ledger, noDailyLimit, true, slog.New(slog.NewTextHandler(buf, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return guard, ledger
}

// A free run is paid by Uplumo: a workspace with no credits still gets it,
// nothing is charged, the provider cost is recorded, and the log says so at
// Info, not as the error a real unrecovered cost is.
func TestSponsoredWorkNeedsNoCreditsChargesNothingAndLogsInfo(t *testing.T) {
	var logs bytes.Buffer
	guard, ledger := loggedGuard(t, &logs)
	ctx := t.Context()
	org := spendOrg(ctx, t, guard.db, 0)

	hold, err := guard.Hold(spend.WithSponsored(ctx), spend.Request{OrganizationID: org, Feature: spend.KeywordResearch, Endpoint: "multi", EstimateUSD: 0.0156})
	if err != nil {
		t.Fatalf("a sponsored hold was refused for lack of credits: %v", err)
	}
	if err := spend.SettleProviderCost(ctx, hold, 0.0156, 0.0156, "multi"); err != nil {
		t.Fatal(err)
	}
	if got := balanceOf(ctx, t, ledger, org); got != 0 {
		t.Fatalf("balance = %d, want 0 untouched", got)
	}
	if usd, feature := providerSpend(t, guard.db, org); math.Abs(usd-0.0156) > 1e-9 || feature != string(spend.KeywordResearch) {
		t.Fatalf("recorded provider spend = $%v for %q, want $0.0156 for keyword_research", usd, feature)
	}
	if strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "level=INFO") {
		t.Fatalf("log = %q, want Info only", logs.String())
	}
	// The daily brake still counts sponsored spend.
	var tight bytes.Buffer
	limited, err := NewSpendGuard(guard.db, ledger, 0.01, true, slog.New(slog.NewTextHandler(&tight, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := limited.Hold(spend.WithSponsored(context.WithoutCancel(ctx)), spend.Request{OrganizationID: org, Feature: spend.KeywordResearch, EstimateUSD: 0.5}); err == nil {
		t.Fatal("sponsored work skipped the global daily limit")
	}
}

// A real mismatch (not sponsored) keeps its Error.
func TestUnsponsoredUnrecoveredCostStillLogsAnError(t *testing.T) {
	var logs bytes.Buffer
	guard, _ := loggedGuard(t, &logs)
	ctx := t.Context()
	org := spendOrg(ctx, t, guard.db, 1000)
	hold, err := guard.Hold(ctx, spend.Request{OrganizationID: org, Feature: spend.KeywordResearch, EstimateUSD: 0.0156})
	if err != nil {
		t.Fatal(err)
	}
	if err := spend.SettleProviderCost(ctx, hold, 0.01, 0, "x"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "level=ERROR") {
		t.Fatalf("log = %q, want the Error for unrecovered provider cost", logs.String())
	}
}
