package sitereport

import (
	"testing"
	"time"
)

func TestRepositoryReadsThePreviousAuditAndBacklinkSnapshot(t *testing.T) {
	repo := Repository{DB: reportDB(t)}
	ctx := t.Context()
	for _, sql := range []string{
		`INSERT INTO go_audits VALUES
			('sep','p5','https://shop.test/','completed',30,'2026-09-20T10:00:00Z','2026-09-20T10:30:00Z'),
			('aug','p5','https://shop.test/','completed',20,'2026-08-20T10:00:00Z','2026-08-20T10:30:00Z'),
			('oct','p5','https://shop.test/','completed',40,'2026-10-20T10:00:00Z','2026-10-20T10:30:00Z')`,
		`INSERT INTO go_audit_issues VALUES
			('a1','sep','https://shop.test/a','missing-h1','warning'),
			('a2','sep','https://shop.test/b','broken-page','critical'),
			('a3','oct','https://shop.test/a','missing-h1','warning'),
			('a4','oct','https://shop.test/c','images-missing-alt','info')`,
		`INSERT INTO backlink_snapshots(project_id,domain,rank,backlinks,referring_domains,captured_at) VALUES
			('p5','shop.test',10,100,20,'2026-08-30T00:00:00.000Z'),
			('p5','shop.test',11,150,30,'2026-09-30T12:00:00.000Z'),
			('p5','shop.test',12,200,40,'2026-10-25T00:00:00.000Z')`,
	} {
		if _, err := repo.DB.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	baseEnd := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	audit, err := repo.LatestAudit(ctx, "p5", "shop.test", time.Time{}, baseEnd)
	if err != nil || audit == nil || audit.PagesCrawled != 40 || audit.Previous == nil {
		t.Fatalf("audit = %+v, %v", audit, err)
	}
	// The audit of 20 Sep is the last one finished on or before 30 Sep.
	if audit.Previous.PagesCrawled != 30 || audit.Previous.Critical != 1 || audit.Previous.Warning != 1 {
		t.Errorf("previous audit = %+v", audit.Previous)
	}
	fixed, added := auditChanges(audit)
	if len(fixed) != 1 || fixed[0] != "Broken page" || len(added) != 1 {
		t.Errorf("fixed %v, new %v", fixed, added)
	}
	// A base window that ended before any audit has no comparison, and the
	// newest audit is never compared with itself.
	if early, _ := repo.LatestAudit(ctx, "p5", "shop.test", time.Time{}, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)); early == nil || early.Previous != nil {
		t.Errorf("early = %+v", early)
	}
	if only, _ := repo.LatestAudit(ctx, "p", "example.com", time.Time{}, baseEnd); only == nil || only.Previous != nil {
		t.Errorf("a single audit has no previous: %+v", only)
	}
	links, err := repo.LatestBacklinks(ctx, "p5", "shop.test", time.Time{}, baseEnd)
	if err != nil || links == nil || *links.ReferringDomains != 40 || links.Previous == nil || *links.Previous.ReferringDomains != 30 {
		t.Fatalf("links = %+v, %v", links, err)
	}
	if early, _ := repo.LatestBacklinks(ctx, "p5", "shop.test", time.Time{}, time.Date(2026, 8, 31, 0, 0, 0, 0, time.UTC)); early.Previous == nil || *early.Previous.ReferringDomains != 20 {
		t.Errorf("early previous = %+v", early.Previous)
	}
	if none, _ := repo.LatestBacklinks(ctx, "p5", "shop.test", time.Time{}, time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)); none == nil || none.Previous != nil {
		t.Errorf("no earlier snapshot = %+v", none)
	}
	// A report for a past period shows the check as it was at the period's
	// end, not one run afterwards.
	asOf := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	past, err := repo.LatestAudit(ctx, "p5", "shop.test", asOf, baseEnd)
	if err != nil || past == nil || past.PagesCrawled != 30 || past.Previous == nil || past.Previous.PagesCrawled != 20 {
		t.Errorf("audit as of 15 Oct = %+v, %v", past, err)
	}
	pastLinks, err := repo.LatestBacklinks(ctx, "p5", "shop.test", asOf, baseEnd)
	if err != nil || pastLinks == nil || *pastLinks.ReferringDomains != 30 || pastLinks.Previous == nil || *pastLinks.Previous.ReferringDomains != 20 {
		t.Errorf("backlinks as of 15 Oct = %+v, %v", pastLinks, err)
	}
	if before, err := repo.LatestAudit(ctx, "p5", "shop.test", time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), baseEnd); err != nil || before != nil {
		t.Errorf("no audit before the period end = %+v, %v", before, err)
	}
}
