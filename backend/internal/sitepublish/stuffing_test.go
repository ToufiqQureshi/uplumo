package sitepublish

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/contenteditor"
)

// The editor runs the same cases (scoring-parity.test.ts), so the server and
// the "Publish now" block the editor shows always agree.
func TestKeywordStuffed(t *testing.T) {
	raw, err := os.ReadFile("testdata/stuffing.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Topics, Body string
		Stuffed            bool
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no cases")
	}
	for _, tt := range cases {
		if got := keywordStuffed(primaryTopic(tt.Topics), tt.Body); got != tt.Stuffed {
			t.Errorf("%s: keywordStuffed = %v, want %v", tt.Name, got, tt.Stuffed)
		}
	}
}

func TestPublishNowChecksTheFirstOfSeveralTopics(t *testing.T) {
	wp := newFakeWordPress(t)
	stuffed := contenteditor.Draft{ID: "d", ProjectID: "p", Title: "SEO tools", TargetKeyword: "seo tools, site audit", Content: strings.Repeat("seo tools are the best seo tools. ", 40)}
	service, _ := newTestService(t, wp, memoryDrafts{"d": stuffed})
	connect(t, service, wp, "p")
	if _, _, err := service.Publish(t.Context(), "p", "d", StatusPublish, SchemaOptions{}); !errors.Is(err, ErrKeywordStuffing) {
		t.Fatalf("publish a stuffed draft with two topics: err = %v, want ErrKeywordStuffing", err)
	}
}

// The editor's FAQ check reads the same titles.
func TestFAQTitles(t *testing.T) {
	raw, err := os.ReadFile("testdata/faq_titles.json")
	if err != nil {
		t.Fatal(err)
	}
	var titles map[string]bool
	if err := json.Unmarshal(raw, &titles); err != nil {
		t.Fatal(err)
	}
	if len(titles) == 0 {
		t.Fatal("no titles")
	}
	for title, want := range titles {
		if got := isFAQTitle(title); got != want {
			t.Errorf("isFAQTitle(%q) = %v, want %v", title, got, want)
		}
	}
}

func TestPublishNowRefusesAStuffedDraftButSendAsDraftWorks(t *testing.T) {
	wp := newFakeWordPress(t)
	stuffed := contenteditor.Draft{ID: "d", ProjectID: "p", Title: "SEO tools", TargetKeyword: "seo tools", Content: strings.Repeat("seo tools are the best seo tools. ", 40)}
	service, _ := newTestService(t, wp, memoryDrafts{"d": stuffed})
	connect(t, service, wp, "p")

	if _, _, err := service.Publish(t.Context(), "p", "d", StatusPublish, SchemaOptions{}); !errors.Is(err, ErrKeywordStuffing) {
		t.Fatalf("publish a stuffed draft: err = %v, want ErrKeywordStuffing", err)
	}
	if len(wp.posts) != 0 {
		t.Fatalf("a stuffed draft reached the site: %d posts", len(wp.posts))
	}
	if _, _, err := service.Publish(t.Context(), "p", "d", StatusDraft, SchemaOptions{Article: true, FAQ: true}); err != nil {
		t.Fatalf("send a stuffed draft as a WordPress draft: %v", err)
	}
}
