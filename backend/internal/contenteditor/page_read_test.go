package contenteditor

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// GrowMy reads one page of the website: its title, description, headings
// and the start of its visible text, never scripts or another website.
func TestReadSummarisesOnePageOfTheSite(t *testing.T) {
	site := newImportSite(t)
	site.pages["example.test/crm"] = html200(importArticle)
	p := &PageImporter{Client: site.client(5 * time.Second)}
	got, err := p.Read(t.Context(), "http://example.test/crm", "example.test")
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "Old tab title" || got.Description != "How to pick a CRM." || len(got.H1) != 1 || got.H1[0] != "Best CRM for small teams" {
		t.Fatalf("summary = %+v", got)
	}
	if len(got.Headings) != 2 || got.Headings[1] != "मूल्य और योजना" {
		t.Fatalf("headings = %v", got.Headings)
	}
	if strings.Contains(got.Excerpt, "alert(1)") || !strings.Contains(got.Excerpt, "Picking a CRM is hard") || got.Words == 0 {
		t.Fatalf("excerpt = %q (%d words)", got.Excerpt, got.Words)
	}
	for _, other := range []string{"https://other.test/crm", "http://169.254.169.254/latest/meta-data", "not a url"} {
		if _, err := p.Read(t.Context(), other, "example.test"); err == nil {
			t.Errorf("read %q, a page that is not on the website", other)
		}
	}
	if _, err := p.Read(t.Context(), "http://example.test/missing", "example.test"); !errors.Is(err, ErrImportUnreadable) {
		t.Fatalf("missing page = %v", err)
	}
}

func TestReadKeepsALongPageShort(t *testing.T) {
	site := newImportSite(t)
	site.pages["example.test/long"] = html200("<html><body><p>" + strings.Repeat("word ", 5000) + "</p></body></html>")
	p := &PageImporter{Client: site.client(5 * time.Second)}
	got, err := p.Read(t.Context(), "http://example.test/long", "example.test")
	if err != nil {
		t.Fatal(err)
	}
	if got.Words != 5000 || len([]rune(got.Excerpt)) > maxPageExcerpt+1 {
		t.Fatalf("words %d, excerpt %d runes", got.Words, len([]rune(got.Excerpt)))
	}
}
