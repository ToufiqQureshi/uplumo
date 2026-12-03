package sitereport

import (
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
