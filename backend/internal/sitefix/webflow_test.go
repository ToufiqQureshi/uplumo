package sitefix

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestWebflowListsEveryPageAcrossPagesOfResults(t *testing.T) {
	f, wf := newFakeWebflow(t, 230)
	template := "col1"
	f.pages["page001"].CollectionID = &template
	f.pages["page002"].Archived = true
	f.pages["page003"].SEO = webflowSEO{Title: "SEO title", Description: "About us"}
	pages, err := wf.Pages(t.Context(), Credentials{SiteID: "site1", Secret: fakeToken})
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 229 {
		t.Fatalf("pages = %d, want 229 (archived left out)", len(pages))
	}
	byID := map[string]Page{}
	for _, p := range pages {
		byID[p.ID] = p
	}
	if p := byID["page000"]; p.Title != "Page 0" || p.SEOTitle != "" || !p.Editable || p.URL != "https://acme.com/p-0" {
		t.Fatalf("fallback title page = %+v", p)
	}
	if byID["page001"].Editable {
		t.Fatal("a collection template must not be editable")
	}
	if p := byID["page003"]; p.Title != "SEO title" || p.Description != "About us" {
		t.Fatalf("seo page = %+v", p)
	}
}

func TestWebflowUpdateKeepsTheOtherField(t *testing.T) {
	f, wf := newFakeWebflow(t, 1)
	f.pages["page000"].SEO = webflowSEO{Title: "Old title", Description: "Keep me"}
	c := Credentials{SiteID: "site1", Secret: fakeToken}
	page, err := wf.Page(t.Context(), c, "page000")
	if err != nil {
		t.Fatal(err)
	}
	title := "New title"
	if err := wf.Update(t.Context(), c, page, SEO{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if got := f.page("page000").SEO; got.Title != "New title" || got.Description != "Keep me" {
		t.Fatalf("seo = %+v", got)
	}
}

func TestWebflowPublishesToEveryDomain(t *testing.T) {
	f, wf := newFakeWebflow(t, 1)
	if err := wf.Publish(t.Context(), Credentials{SiteID: "site1", Secret: fakeToken}); err != nil {
		t.Fatal(err)
	}
	if len(f.publishes) != 1 || f.publishes[0]["publishToWebflowSubdomain"] != true {
		t.Fatalf("publishes = %+v", f.publishes)
	}
	if domains, _ := f.publishes[0]["customDomains"].([]any); len(domains) != 1 || domains[0] != "dom1" {
		t.Fatalf("domains = %+v", f.publishes[0]["customDomains"])
	}
}

func TestWebflowErrorsAreMappedAndBodiesHidden(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   error
	}{
		{http.StatusUnauthorized, ErrBadToken},
		{http.StatusForbidden, ErrMissingScope},
		{http.StatusTooManyRequests, ErrRateLimited},
		{http.StatusInternalServerError, ErrPlatformDown},
	} {
		f, wf := newFakeWebflow(t, 1)
		f.status = tc.status
		_, err := wf.Sites(t.Context(), fakeToken)
		if !errors.Is(err, tc.want) {
			t.Errorf("status %d: err = %v", tc.status, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret detail") {
			t.Errorf("status %d: provider body leaked: %v", tc.status, err)
		}
	}
	_, wf := newFakeWebflow(t, 1)
	if _, err := wf.Sites(t.Context(), "wrong"); !errors.Is(err, ErrBadToken) {
		t.Fatalf("wrong token err = %v", err)
	}
}
