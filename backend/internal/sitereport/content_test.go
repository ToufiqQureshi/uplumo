package sitereport

import (
	"slices"
	"strings"
	"testing"
)

func TestReportContentEditsSurviveSavingAndReopening(t *testing.T) {
	saver := &fakeSaver{}
	search := &fakeSearch{data: fullSearch()}
	svc := newService(search, saver)
	in := validInput()
	in.EditContent = true
	in.Layout.Pages[0].Widgets = append(in.Layout.Pages[0].Widgets,
		widget("queries", WidgetGSCQueries, WidgetOptions{}),
		widget("pages", WidgetGSCPages, WidgetOptions{}),
		widget("trend", WidgetGSCTrend, WidgetOptions{}),
	)
	preview, err := svc.Preview(t.Context(), "org", "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	in.ContentEdits = map[string]string{}
	linkID := ""
	for _, field := range preview.Content.Fields {
		switch {
		case field.WidgetID == "queries" && field.Value == "medical billing services":
			in.ContentEdits[field.ID] = "Búsqueda <b>updated</b>"
		case field.WidgetID == "pages" && field.Kind == "url" && field.Value == "https://example.com/services/billing":
			in.ContentEdits[field.ID] = "https://client.example/billing"
			linkID = field.ID
		case field.WidgetID == "trend" && field.Kind == "number" && field.Label == "Clicks · 2026-10-07":
			in.ContentEdits[field.ID] = "8000"
		}
	}
	if len(in.ContentEdits) != 3 {
		t.Fatalf("want an editable table cell, link and chart point, got %v", in.ContentEdits)
	}
	updated, err := svc.Preview(t.Context(), "org", "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.Generate(t.Context(), "org", "proj", Author{UserID: "u1"}, in)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range []string{updated.HTML, saver.saved[0].HTML} {
		for _, want := range []string{"Búsqueda &lt;b&gt;updated&lt;/b&gt;", `href="https://client.example/billing"`, "8,000 clicks", "includes manual edits"} {
			if !strings.Contains(doc, want) {
				t.Errorf("missing %q in rendered report", want)
			}
		}
	}
	loaded, err := svc.Load(t.Context(), "proj", result.ReportID)
	if err != nil || len(loaded.ContentEdits) != 3 {
		t.Fatalf("saved content edits did not reopen: %v, %v", loaded.ContentEdits, err)
	}
	if search.data.Daily[0].Clicks != 50 {
		t.Fatal("editing the report changed the source data")
	}
	if loaded.StartDate == "" || loaded.EndDate == "" || loaded.PeriodDays != 0 {
		t.Fatalf("edited report did not retain its exact dates: %+v", loaded)
	}

	loaded.ContentEdits[linkID] = "file:///client/report.html"
	if _, err := svc.Generate(t.Context(), "org", "proj", Author{UserID: "u1"}, loaded); err == nil || !strings.Contains(err.Error(), "HTTP or HTTPS") {
		t.Fatalf("invalid report link: %v", err)
	}

	loaded.ContentEdits[linkID] = "https://client.example/billing"
	loaded.Layout.Pages[0].Widgets = loaded.Layout.Pages[0].Widgets[:1]
	stale, err := svc.Preview(t.Context(), "org", "proj", loaded)
	if err != nil || stale.Content == nil || len(stale.Content.Missing) != 3 {
		t.Fatalf("unavailable edits: %+v, %v", stale.Content, err)
	}
	if _, err := svc.Generate(t.Context(), "org", "proj", Author{UserID: "u1"}, loaded); err == nil || len(saver.saved) != 1 {
		t.Fatalf("saving with unavailable edits should preserve the original report, got %v", err)
	}
}

const labelDoc = `<html><head><title>x</title></head><body>
<header class="cover"><h1>Cover title</h1></header>
<section id="page-p1"><h2>Search traffic</h2><p>372 website visitors</p>
<div class="w" id="w-top"><h3>Top pages</h3><table><thead><tr><th>Page</th></tr></thead><tbody><tr><td>/home</td><td><a href="https://example.com/home">link</a></td></tr></tbody></table></div>
<div class="w" id="w-plain"><p>No title here</p></div>
</section>
<section id="page-p2"><p>No heading text</p><div class="w" id="w-lonely"><figcaption>Cap</figcaption><svg><title>Tip</title></svg></div></section>
<footer><p>Thanks</p></footer></body></html>`

func previewFields(t *testing.T, doc string) []contentField {
	t.Helper()
	e := &contentEditor{edits: map[string]string{}, used: map[string]bool{}, preview: true}
	if _, err := e.editDocument(doc, nil); err != nil {
		t.Fatal(err)
	}
	return e.fields
}

func TestContentFieldIDsDoNotDependOnLabels(t *testing.T) {
	// Saved reports store edits by ID; these were computed before labels changed.
	want := []string{
		"e4cb4db0b7fb54026b85ab595d697997", "39ab812ceaec004e35cf9e9836552225", "8300973c3f2af4cdc22026a8593d1159",
		"79a5b746e0e401fa512d3d084512e2f6", "f691b894098cd2fe995a4c1d0d085278", "20509d45f100e16031df841698e6124d",
		"fbcf445d9abfbf362dbf0e11c56a138a", "badb9d834fa6f4622935fe2d4a65d73f", "fc676fa2c6f24967c64db24b471bf3ba",
		"014e298a7d447988a21b0482c54e45a9", "9ae6a1d741ad5441af5337bc0cd802dd", "5ae3356eacd7cc0ca415aba7de0d1141",
		"d494890e5fdc71f155616fa6411997e2",
	}
	var got []string
	for _, f := range previewFields(t, labelDoc) {
		got = append(got, f.ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("field IDs changed: got %v, want %v", got, want)
	}
}

func TestContentFieldLabels(t *testing.T) {
	long := strings.Repeat("a", 200)
	tests := []struct {
		name, doc, value, label string
	}{
		{"page paragraph", labelDoc, "372 website visitors", "Search traffic"},
		{"page heading", labelDoc, "Search traffic", "Search traffic · Heading"},
		{"widget column", labelDoc, "Page", "Top pages · Column heading"},
		{"widget row", labelDoc, "/home", "Top pages · /home"},
		{"widget link", labelDoc, "https://example.com/home", "Top pages · /home · Link URL"},
		{"widget without title", labelDoc, "No title here", "Search traffic"},
		{"page without h2", labelDoc, "No heading text", "Page"},
		{"unicode", `<section id="page-a"><h2>  Búsqueda   orgánica 日本語 </h2><p>texto</p></section>`, "texto", "Búsqueda orgánica 日本語"},
		{"page number before the name", `<section id="page-a"><h2><span>01</span>Summary</h2><p>texto</p></section>`, "texto", "Summary"},
		{"stat card value", `<section id="page-a"><h2><span>01</span>Summary</h2><div class="w" id="w-k"><div class="kpi"><span class="k">Website visitors</span><div class="row"><span class="v">372</span></div></div></div></section>`, "372", "Website visitors"},
		{"stat tile value", `<section id="page-a"><h2>Summary</h2><div class="w" id="w-k"><div class="tile"><span class="k">Clicks</span><span class="v">9</span></div></div></section>`, "9", "Clicks"},
		{"truncated", `<section id="page-a"><h2>` + long + `</h2><p>texto</p></section>`, "texto", strings.Repeat("a", 60) + "…"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, f := range previewFields(t, tt.doc) {
				if f.Value == tt.value {
					if f.Label != tt.label {
						t.Fatalf("label = %q, want %q", f.Label, tt.label)
					}
					return
				}
			}
			t.Fatalf("no field with value %q", tt.value)
		})
	}
}
