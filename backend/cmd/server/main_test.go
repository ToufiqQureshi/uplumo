package main

import (
	"slices"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/keywords"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/site"
)

func TestWriteTimeoutOutlastsTwoSlowProviderCalls(t *testing.T) {
	if writeTimeout <= 2*dataforseo.RequestTimeout {
		t.Fatalf("writeTimeout = %v, want more than two provider calls (%v) so a slow provider is answered, not a closed connection", writeTimeout, 2*dataforseo.RequestTimeout)
	}
	// An MCP batch may start its SERPs at the end of its 30 s and waits for them.
	if longest := 30*time.Second + keywords.SerpTimeout; writeTimeout <= longest {
		t.Fatalf("writeTimeout = %v, want more than an MCP request plus a live SERP (%v)", writeTimeout, longest)
	}
}

func TestLivePlanGatesRemainActiveWithoutCheckout(t *testing.T) {
	payments := &billing.Service{}
	readOnly := &billing.Service{}
	if got := planGateService("production", nil, readOnly); got != readOnly {
		t.Fatal("live site without checkout must use read-only subscription gates")
	}
	if got := planGateService("production", payments, readOnly); got != payments {
		t.Fatal("live site with checkout must use payment service gates")
	}
	if got := planGateService("development", nil, readOnly); got != nil {
		t.Fatal("self-hosted development retains open feature gates")
	}
}

func TestDashboardOverviewHasNoBacklinkProviderWithoutDataForSEO(t *testing.T) {
	if svc := newDashboardOverview(nil, nil); svc.Backlinks != nil {
		t.Fatal("a nil *backlinks.Service must leave the interface nil, or the dashboard refresh panics")
	}
}

func TestSiteIntegrations(t *testing.T) {
	tests := []struct {
		name string
		live []string
		want site.Integrations
	}{
		{"only webflow without app review", nil, site.Integrations{{ID: "webflow", Name: "Webflow"}, {ID: "wix", Name: "Wix", Soon: true}, {ID: "shopify", Name: "Shopify", Soon: true}}},
		{"wix listed", []string{"wix"}, site.Integrations{{ID: "webflow", Name: "Webflow"}, {ID: "wix", Name: "Wix"}, {ID: "shopify", Name: "Shopify", Soon: true}}},
		{"all listed", []string{"wix", "shopify"}, site.Integrations{{ID: "webflow", Name: "Webflow"}, {ID: "wix", Name: "Wix"}, {ID: "shopify", Name: "Shopify"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := siteIntegrations(tt.live); !slices.Equal(got, tt.want) {
				t.Errorf("siteIntegrations(%v) = %v, want %v", tt.live, got, tt.want)
			}
		})
	}
}
