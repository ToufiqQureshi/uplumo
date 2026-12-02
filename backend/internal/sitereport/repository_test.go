package sitereport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/toufiqqureshi/uplumo/backend/internal/localvisibility"
	"github.com/toufiqqureshi/uplumo/backend/internal/reports"
)

func TestLocalReportUsesTheCurrentProjectListingAndPreviousReviewCheck(t *testing.T) {
	db := reportDB(t)
	if _, err := db.Exec(t.Context(), `
		CREATE TABLE go_local_businesses (
			project_id text, cid text, place_id text, title text, address text, category text,
			latitude float8, longitude float8, search_term text, language_code text, updated_at timestamptz
		);
		CREATE TABLE go_local_runs (
			id text, project_id text, organization_id text, kind text, input_hash text, input jsonb,
			status text, result jsonb, error text, created_at timestamptz, finished_at timestamptz
		);
		INSERT INTO go_local_businesses VALUES ('p','123','','Example Hotel','','',0,0,'hotel','en','2026-11-01T10:00Z');
		INSERT INTO go_local_runs VALUES
			('1','p','o','reviews','','{"cid":"123"}','done','{"total":12}','', '2026-11-01T10:00Z','2026-11-01T10:01Z'),
			('2','p','o','reviews','','{"cid":"123"}','done','{"total":17}','', '2026-11-02T10:00Z','2026-11-02T10:01Z'),
			('3','p','o','reviews','','{"cid":"456"}','done','{"total":99}','', '2026-11-03T10:00Z','2026-11-03T10:01Z'),
			('4','p','other','reviews','','{"cid":"123"}','done','{"total":98}','', '2026-11-04T10:00Z','2026-11-04T10:01Z'),
			('5','p','o','reviews','','{"cid":"123"}','failed',null,'', '2026-11-05T10:00Z','2026-11-05T10:01Z'),
			('6','p','o','reviews','','{"cid":"123"}','done','{"total":97}','', '2026-11-05T11:00Z','2026-11-07T10:01Z');
	`); err != nil {
		t.Fatal(err)
	}
	got, err := (LocalSnapshots{Store: localvisibility.Store{DB: db}}).Read(t.Context(), "o", "p", fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.Reviews == nil || got.Reviews.Total != 17 || got.PreviousReviews == nil || got.PreviousReviews.Total != 12 {
		t.Fatalf("unexpected local snapshot: %+v", got)
	}
}

func reportDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("site_report_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	for _, sql := range []string{
		`CREATE TABLE projects(id text, organization_id text, name text, domain text, archived_at timestamptz)`,
		`CREATE TABLE go_audits(id text PRIMARY KEY, project_id text, start_url text, status text, pages_crawled int, started_at timestamptz, completed_at timestamptz)`,
		`CREATE TABLE go_audit_issues(id text PRIMARY KEY, audit_id text, page_url text, issue_type text, severity text)`,
		`CREATE TABLE go_audit_lighthouse_results(id text PRIMARY KEY, audit_id text, strategy text, performance_score int, accessibility_score int, best_practices_score int, seo_score int, lcp_ms double precision, cls double precision, inp_ms double precision, error_message text)`,
		`CREATE TABLE backlink_snapshots(id serial, project_id text, domain text, rank int, backlinks int, referring_domains int, new_backlinks int, lost_backlinks int, new_referring_domains int, lost_referring_domains int, captured_at text)`,
		`INSERT INTO projects VALUES ('p','o','Acme','example.com',NULL), ('gone','o','Old','old.com',now()), ('nodomain','o','No domain',NULL,NULL)`,
		`INSERT INTO go_audits VALUES
			('done','p','https://www.example.com/path','completed',40,'2026-11-01T10:00:00Z','2026-11-01T10:20:00Z'),
			('wrong-domain','p','https://example.org','completed',173,'2026-11-08T10:00:00Z',NULL),
			('running','p','https://www.example.com/path','running',3,'2026-11-05T10:00:00Z',NULL),
			('other','p2','https://www.example.com/path','completed',9,'2026-11-06T10:00:00Z',NULL)`,
		`INSERT INTO go_audit_issues VALUES
			('1','done','https://example.com/f','broken-page','critical'),
			('2','done','https://example.com/a','broken-page','critical'),
			('3','done','https://example.com/a','broken-page','critical'),
			('4','done','https://example.com/b','missing-h1','warning'),
			('5','done','https://example.com/c','images-missing-alt','info'),
			('6','done','https://example.com/d','images-missing-alt','info'),
			('7','done','https://example.com/e','images-missing-alt','info'),
			('8','done','https://example.com/g','images-missing-alt','info'),
			('9','done','https://example.com/h','images-missing-alt','info'),
			('10','done','https://example.com/i','images-missing-alt','info'),
			('11','running','https://example.com/x','server-error','critical')`,
		`INSERT INTO go_audit_lighthouse_results VALUES
			('l1','done','mobile',70,90,100,80,2000,0.1,200,NULL),
			('l2','done','mobile',81,95,100,91,3000,0.0,100,NULL),
			('l3','done','mobile',NULL,NULL,NULL,NULL,NULL,NULL,NULL,'timeout'),
			('l4','done','desktop',10,10,10,10,1,1,1,NULL)`,
		`INSERT INTO backlink_snapshots(project_id,domain,rank,backlinks,referring_domains,new_referring_domains,lost_referring_domains,captured_at) VALUES
			('p','example.com',100,500,40,2,1,'2026-11-01T00:00:00.000Z'),
			('p','example.com',120,600,45,6,2,'2026-11-04T00:00:00.000Z'),
			('p','other.com',999,9,9,9,9,'2026-11-05T00:00:00.000Z')`,
	} {
		if _, err := db.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func TestRepositoryReadsOnlyThisProjectsFinishedData(t *testing.T) {
	repo := Repository{DB: reportDB(t)}
	ctx := t.Context()
	baseEnd := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)

	project, err := repo.Project(ctx, "o", "p")
	if err != nil || project != (Project{Name: "Acme", Domain: "example.com"}) {
		t.Fatalf("project = %+v, %v", project, err)
	}
	for _, tc := range []struct{ org, id string }{{"other-org", "p"}, {"o", "gone"}, {"o", "missing"}} {
		if _, err := repo.Project(ctx, tc.org, tc.id); !errors.Is(err, ErrProjectNotFound) {
			t.Errorf("project %s/%s err = %v", tc.org, tc.id, err)
		}
	}
	if p, err := repo.Project(ctx, "o", "nodomain"); err != nil || p.Domain != "" {
		t.Errorf("no-domain project = %+v, %v", p, err)
	}

	audit, err := repo.LatestAudit(ctx, "p", "example.com", time.Time{}, baseEnd)
	if err != nil || audit == nil {
		t.Fatalf("audit = %+v, %v", audit, err)
	}
	if audit.PagesCrawled != 40 || audit.CompletedAt.UTC().Format(time.RFC3339) != "2026-11-01T10:20:00Z" {
		t.Errorf("a running audit must not replace the finished one: %+v", audit)
	}
	if audit.Critical != 2 || audit.Warning != 1 || audit.Info != 6 || len(audit.Issues) != 3 {
		t.Fatalf("counts = %d/%d/%d issues=%d", audit.Critical, audit.Warning, audit.Info, len(audit.Issues))
	}
	first := audit.Issues[0]
	if first.Type != "broken-page" || first.Pages != 2 || fmt.Sprint(first.Examples) != "[https://example.com/a https://example.com/f]" {
		t.Errorf("first issue = %+v", first)
	}
	if last := audit.Issues[2]; last.Pages != 6 || len(last.Examples) != examplesPerIssue {
		t.Errorf("examples must cap at %d: %+v", examplesPerIssue, last)
	}
	lh := audit.Lighthouse
	if lh == nil || lh.Pages != 2 || *lh.Performance != 76 || *lh.SEO != 86 || *lh.LCPMillis != 2500 {
		t.Errorf("lighthouse = %+v", lh)
	}
	if none, err := repo.LatestAudit(ctx, "p", "new-domain.example", time.Time{}, baseEnd); err != nil || none != nil {
		t.Errorf("no audit = %+v, %v", none, err)
	}
	// A crawl that failed late still found real issues, and a project
	// domain saved with a scheme and www still matches the crawl's host.
	if _, err := repo.DB.Exec(ctx, `INSERT INTO go_audits VALUES
		('late-fail','p3','https://shop.test/','failed',35,'2026-11-21T10:00:00Z','2026-11-21T10:30:00Z'),
		('empty-fail','p3','https://shop.test/','failed',0,'2026-11-22T10:00:00Z','2026-11-22T10:01:00Z')`); err != nil {
		t.Fatal(err)
	}
	partial, err := repo.LatestAudit(ctx, "p3", "https://www.shop.test", time.Time{}, baseEnd)
	if err != nil || partial == nil || partial.PagesCrawled != 35 {
		t.Errorf("failed audit with crawled pages = %+v, %v", partial, err)
	}

	links, err := repo.LatestBacklinks(ctx, "p", "example.com", time.Time{}, baseEnd)
	if err != nil || links == nil || *links.ReferringDomains != 45 || *links.NewReferringDomains != 6 || links.CapturedAt.IsZero() {
		t.Fatalf("backlinks = %+v, %v", links, err)
	}
	if none, err := repo.LatestBacklinks(ctx, "p", "missing.com", time.Time{}, baseEnd); err != nil || none != nil {
		t.Errorf("missing domain = %+v, %v", none, err)
	}
}

func TestConcurrentReportsWithSameTitleSaveOnlyOne(t *testing.T) {
	db := reportDB(t)
	ctx := t.Context()
	createReportsTable(t, db)

	results := make(chan error, 2)
	var workers sync.WaitGroup
	start := make(chan struct{})
	for _, summary := range []string{"Seven days", "Ninety days"} {
		workers.Go(func() {
			<-start
			// Separate services model requests sent to different replicas.
			service := reports.Service{Store: reports.Repository{DB: db}}
			_, err := service.Save(ctx, reports.SaveInput{
				ProjectID: "p", OrganizationID: "o", Title: "Monthly report",
				Summary: summary, HTML: "<html><body>Results</body></html>",
			})
			results <- err
		})
	}
	close(start)
	workers.Wait()
	close(results)

	saved, conflicts := 0, 0
	for err := range results {
		var reportErr *reports.Error
		switch {
		case err == nil:
			saved++
		case errors.As(err, &reportErr) && reportErr.Code == "VALIDATION_ERROR":
			conflicts++
		default:
			t.Fatal(err)
		}
	}
	if saved != 1 || conflicts != 1 {
		t.Fatalf("saved %d reports and refused %d duplicate titles", saved, conflicts)
	}
}

func TestSavedBuilderInputSurvivesUpdatesFromTheBuilderOnly(t *testing.T) {
	db := reportDB(t)
	createReportsTable(t, db)
	store := &reports.Service{Store: reports.Repository{DB: db}}
	svc := &Service{Reports: store}
	ctx := t.Context()
	html := "<html><body>Report</body></html>"
	in := Input{Title: "Edit me", PeriodDays: 28, Layout: Layout{Pages: []LayoutPage{{ID: "p", Title: "P", Widgets: []Widget{{ID: "w", Type: WidgetText, Options: WidgetOptions{Text: "Héllo 👋"}}}}}}}
	builder, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.Save(ctx, reports.SaveInput{ProjectID: "p", OrganizationID: "o", Title: in.Title, Summary: "s", HTML: html, CreatedBy: "A", CreatedByUserID: "u", BuilderInput: builder})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Load(ctx, "p", saved.ReportID)
	if err != nil || got.ReportID != saved.ReportID || got.Layout.Pages[0].Widgets[0].Options.Text != "Héllo 👋" {
		t.Fatalf("load = %+v, %v", got, err)
	}
	if _, err := svc.Load(ctx, "other-project", saved.ReportID); err == nil {
		t.Error("another project's report must not load")
	}
	// An agent or the hand-written editor rewrites the HTML: the builder
	// input no longer describes it, so it is cleared.
	if _, err := store.Save(ctx, reports.SaveInput{ProjectID: "p", OrganizationID: "o", ReportID: saved.ReportID, Title: in.Title, Summary: "s", HTML: html, CreatedBy: "A", CreatedByUserID: "u"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Load(ctx, "p", saved.ReportID); err == nil || !strings.Contains(err.Error(), "not made with the report builder") {
		t.Errorf("after a save without builder input, err = %v", err)
	}
}

// createReportsTable adds the reports table, as migrations build it, to a
// test schema.
func createReportsTable(t *testing.T, db *pgxpool.Pool) {
	t.Helper()
	_, err := db.Exec(t.Context(), `CREATE TABLE reports(
        id text PRIMARY KEY, project_id text, title text, summary text, html text,
        skill text, template_id text, created_by text, created_by_user_id text,
        size_bytes int, share_token text, shared_at text, created_at text, updated_at text,
        builder_input jsonb
    )`)
	if err != nil {
		t.Fatal(err)
	}
}
