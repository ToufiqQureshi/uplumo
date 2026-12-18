package analyst

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/openrouter"
)

// fakeSite records what GrowMy read and changed on the website.
type fakeSite struct {
	mu      sync.Mutex
	read    []string
	applied []string
}

func (f *fakeSite) tools() SiteTools {
	return SiteTools{
		ReadPage: func(_ context.Context, pageURL, domain string) (any, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.read = append(f.read, pageURL+"@"+domain)
			return map[string]any{"title": "Pricing | Acme", "words": 420}, nil
		},
		FixPages: func(context.Context, string, string) (any, error) {
			return []map[string]any{{"id": "pg_1", "path": "/pricing", "title": "Pricing"}}, nil
		},
		SavedBacklinks: func(context.Context, string, string) (any, bool, error) { return nil, false, nil },
		ApplyFix: func(_ context.Context, _, _, _, pageID, title, description string) (any, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.applied = append(f.applied, pageID+"|"+title+"|"+description)
			return map[string]any{"ok": true}, nil
		},
	}
}

// The free reads run without asking and without buying anything.
func TestGrowMyReadsTheWebsiteForFree(t *testing.T) {
	c := newChatEnv(t,
		askTools(
			toolCall("read_page", `{"url":"/pricing"}`),
			toolCall("site_pages", `{}`),
			toolCall("backlinks", `{}`),
			toolCall("local_visibility", `{}`),
		),
		openrouter.Result{Text: "Your pricing page title is short.", Usage: openrouter.Usage{CostUSD: 0.001}},
	)
	site := &fakeSite{}
	c.svc.Site = site.tools()
	turn, err := c.ask(t, "k1", "Check my pricing page", false)
	if err != nil || turn.Status != "done" {
		t.Fatalf("turn = %+v, %v", turn, err)
	}
	if len(site.read) != 1 || site.read[0] != "https://acme.com/pricing@acme.com" {
		t.Fatalf("pages read = %v", site.read)
	}
	if len(c.dfs.paths) != 0 || len(c.meter.holds) != 2 {
		t.Fatalf("lookups %v, holds %d: free reads must not buy", c.dfs.paths, len(c.meter.holds))
	}
	var notConnected, noSaved bool
	for _, m := range c.llm.reqs[1].Messages {
		if m.Role == "tool" && strings.Contains(m.Content, "No data") {
			noSaved = noSaved || strings.Contains(m.Content, "No data")
			notConnected = true
		}
	}
	if !noSaved || !notConnected {
		t.Fatal("a source with nothing saved or not set up was not reported as such")
	}
}

// A website change waits for the owner, like a purchase; Not now changes
// nothing, and Approve changes it once.
func TestChangingATitleWaitsForTheOwner(t *testing.T) {
	change := toolCall("change_title", `{"page_id":"pg_1","path":"/pricing","title":"Pricing plans for small agencies | Acme"}`)
	for _, yes := range []bool{false, true} {
		c := newChatEnv(t,
			askTools(change),
			openrouter.Result{Text: "Done.", Usage: openrouter.Usage{CostUSD: 0.001}},
		)
		site := &fakeSite{}
		c.svc.Site = site.tools()
		waiting, err := c.ask(t, "k1", "Fix my pricing title", false)
		if err != nil || waiting.Status != TurnWaiting || len(site.applied) != 0 {
			t.Fatalf("turn = %+v, %v, applied %v", waiting, err, site.applied)
		}
		l := waiting.Approval.Lookups[0]
		if l.Tool != "change_title" || l.MaxCredits != 0 || !strings.Contains(l.Label, "Pricing plans for small agencies") || !strings.Contains(l.Label, "/pricing") {
			t.Fatalf("approval = %+v", l)
		}
		if _, err := c.svc.Approve(t.Context(), c.org, c.project, c.user, waiting.ID, yes); err != nil {
			t.Fatal(err)
		}
		want := 0
		if yes {
			want = 1
		}
		if len(site.applied) != want {
			t.Fatalf("approve=%v applied %v", yes, site.applied)
		}
		if yes && site.applied[0] != "pg_1|Pricing plans for small agencies | Acme|" {
			t.Fatalf("applied = %v", site.applied)
		}
	}
}

func TestAChangeWithNothingToWriteIsRefused(t *testing.T) {
	c := newChatEnv(t)
	c.svc.Site = (&fakeSite{}).tools()
	p, err := c.svc.project(t.Context(), c.org, c.project)
	if err != nil {
		t.Fatal(err)
	}
	_, handled, err := c.svc.runSiteTool(t.Context(), c.org, c.user, p, "change_title", `{"page_id":"pg_1"}`)
	if !handled || !errors.As(err, new(ValidationError)) {
		t.Fatalf("handled %v, err %v", handled, err)
	}
	if _, _, err := c.svc.runSiteTool(t.Context(), c.org, c.user, p, "read_page", `{"url":""}`); err == nil {
		t.Fatal("an empty page was read")
	}
}
