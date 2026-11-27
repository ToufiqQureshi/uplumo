package projects

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

func TestRepositoryConcurrentArchivePreservesOneActiveProject(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool := projectTestPool(ctx, t)
	orgID, userID := seedProjectOwner(ctx, t, pool)
	firstID, secondID := "first-"+orgID, "second-"+orgID
	for _, id := range []string{firstID, secondID} {
		if _, err := pool.Exec(ctx, `INSERT INTO projects (id, organization_id, name) VALUES ($1, $2, $3)`, id, orgID, id); err != nil {
			t.Fatalf("insert project: %v", err)
		}
	}

	svc := Service{Store: Repository{DB: pool}}
	start := make(chan struct{})
	errs := make(chan error, 2)
	var workers sync.WaitGroup
	for _, id := range []string{firstID, secondID} {
		workers.Add(1)
		go func(projectID string) {
			defer workers.Done()
			<-start
			errs <- svc.Archive(ctx, orgID, userID, projectID)
		}(id)
	}
	close(start)
	workers.Wait()
	close(errs)

	succeeded, conflicted := 0, 0
	for err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		var typed *Error
		if !errors.As(err, &typed) || typed.Code != "CONFLICT" {
			t.Fatalf("Archive() error = %v, want only a last-project conflict", err)
		}
		conflicted++
	}
	if succeeded != 1 || conflicted != 1 {
		t.Fatalf("archive results: succeeded=%d conflicted=%d, want 1 each", succeeded, conflicted)
	}

	var active, archived int
	if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE archived_at IS NULL), count(*) FILTER (WHERE archived_at IS NOT NULL) FROM projects WHERE organization_id=$1`, orgID).Scan(&active, &archived); err != nil {
		t.Fatalf("count projects after concurrent archive: %v", err)
	}
	if active != 1 || archived != 1 {
		t.Fatalf("active=%d archived=%d after concurrent archive, want 1 each", active, archived)
	}
}

func TestRepositoryConcurrentCreateEnforcesSiteLimit(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool := projectTestPool(ctx, t)
	orgID, _ := seedProjectOwner(ctx, t, pool)
	if _, err := pool.Exec(ctx, `INSERT INTO projects (id, organization_id, name) VALUES ($1, $2, 'Existing')`, "existing-"+orgID, orgID); err != nil {
		t.Fatalf("insert existing site: %v", err)
	}
	repo := Repository{DB: pool}
	start := make(chan struct{})
	errs := make(chan error, 2)
	var workers sync.WaitGroup
	for i := range 2 {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			<-start
			_, err := repo.CreateLimited(ctx, orgID, Input{Name: fmt.Sprintf("New site %d", i)}, 2)
			errs <- err
		}(i)
	}
	close(start)
	workers.Wait()
	close(errs)
	succeeded, limited := 0, 0
	for err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		var typed *Error
		if !errors.As(err, &typed) || typed.Code != "LIMIT_REACHED" {
			t.Fatalf("CreateLimited() error = %v, want LIMIT_REACHED", err)
		}
		limited++
	}
	if succeeded != 1 || limited != 1 {
		t.Fatalf("create results: succeeded=%d limited=%d, want 1 each", succeeded, limited)
	}
	count, err := repo.Count(ctx, orgID)
	if err != nil || count != 2 {
		t.Fatalf("active sites=%d err=%v, want exactly 2", count, err)
	}
}

func TestRepositoryRestoreDefaultConflictKeepsProjectArchived(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pool := projectTestPool(ctx, t)
	orgID, _ := seedProjectOwner(ctx, t, pool)
	activeID, archivedID := "active-default-"+orgID, "archived-default-"+orgID
	if _, err := pool.Exec(ctx, `INSERT INTO projects (id, organization_id, name, domain, archived_at) VALUES ($1, $2, 'Default', NULL, NULL), ($3, $2, 'Default', NULL, now())`, activeID, orgID, archivedID); err != nil {
		t.Fatalf("insert default projects: %v", err)
	}

	err := (Repository{DB: pool}).Restore(ctx, orgID, archivedID)
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != "CONFLICT" {
		t.Fatalf("Restore() error = %v, want CONFLICT", err)
	}
	var archivedAt *string
	if err := pool.QueryRow(ctx, `SELECT archived_at FROM projects WHERE id=$1`, archivedID).Scan(&archivedAt); err != nil {
		t.Fatalf("read restored project: %v", err)
	}
	if archivedAt == nil {
		t.Fatal("project became active despite the conflicting active Default project")
	}
}

func projectTestPool(ctx context.Context, t *testing.T) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	pool, err := pgdb.Open(ctx, databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	return pool
}

func seedProjectOwner(ctx context.Context, t *testing.T, pool *pgxpool.Pool) (string, string) {
	t.Helper()
	suffix := rand.Text()
	orgID, userID := "projects-test-org-"+suffix, "projects-test-user-"+suffix
	if _, err := pool.Exec(ctx, `INSERT INTO organization (id, name, slug, created_at) VALUES ($1, 'Project test', $2, now())`, orgID, orgID); err != nil {
		t.Fatalf("insert organization: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO "user" (id, name, email) VALUES ($1, 'Project test', $2)`, userID, userID+"@example.com"); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO member (id, organization_id, user_id, role, created_at) VALUES ($1, $2, $3, 'owner', now())`, "projects-test-member-"+suffix, orgID, userID); err != nil {
		t.Fatalf("insert owner membership: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cleanupCancel()
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM organization WHERE id=$1`, orgID); err != nil {
			t.Errorf("delete test organization: %v", err)
		}
		if _, err := pool.Exec(cleanupCtx, `DELETE FROM "user" WHERE id=$1`, userID); err != nil {
			t.Errorf("delete test user: %v", err)
		}
	})
	return orgID, userID
}

func TestPaidPlanCreateAndRestoreEnforceWebsiteAllowance(t *testing.T) {
	for _, test := range []struct {
		plan  string
		sites int
	}{{plans.Pro, 3}, {plans.Business, 10}} {
		t.Run(test.plan, func(t *testing.T) {
			ctx := t.Context()
			pool := projectTestPool(ctx, t)
			org, user := seedProjectOwner(ctx, t, pool)
			definition, _ := plans.Get(test.plan)
			repo := Repository{DB: pool}
			svc := Service{Store: repo, Plans: fixedSiteLimit(definition.Sites)}
			first, err := svc.Create(ctx, org, user, Input{Name: "First"})
			if err != nil {
				t.Fatal(err)
			}
			for i := 1; i < test.sites; i++ {
				if _, err := svc.Create(ctx, org, user, Input{Name: fmt.Sprintf("Site %d", i)}); err != nil {
					t.Fatal(err)
				}
			}
			assertLimited := func(err error) {
				t.Helper()
				var typed *Error
				if !errors.As(err, &typed) || typed.Code != "LIMIT_REACHED" {
					t.Fatalf("error = %v, want LIMIT_REACHED", err)
				}
			}
			_, err = svc.Create(ctx, org, user, Input{Name: "Over limit"})
			assertLimited(err)
			if err := svc.Archive(ctx, org, user, first.ID); err != nil {
				t.Fatal(err)
			}
			replacement, err := svc.Create(ctx, org, user, Input{Name: "Replacement"})
			if err != nil {
				t.Fatal(err)
			}
			assertLimited(svc.Restore(ctx, org, user, first.ID))
			if err := svc.Archive(ctx, org, user, replacement.ID); err != nil {
				t.Fatal(err)
			}
			if err := svc.Restore(ctx, org, user, first.ID); err != nil {
				t.Fatal(err)
			}
			if count, err := repo.Count(ctx, org); err != nil || count != test.sites {
				t.Fatalf("active sites = %d, %v; want %d", count, err, test.sites)
			}
		})
	}
}

func TestDefaultPlaceholderBecomesFirstSiteAndIsNotCounted(t *testing.T) {
	ctx := t.Context()
	pool := projectTestPool(ctx, t)
	org, user := seedProjectOwner(ctx, t, pool)
	repo := Repository{DB: pool}
	svc := Service{Store: repo, Plans: fixedSiteLimit(2)}
	domain := func(d string) *string { return &d }

	// A workspace with no sites gets the placeholder; it holds no allowance.
	rows, err := svc.List(ctx, org, false, true)
	if err != nil || len(rows) != 1 || rows[0].Name != "Default" || rows[0].Domain != nil {
		t.Fatalf("List() = %+v, %v; want Default placeholder", rows, err)
	}
	placeholder := rows[0].ID

	// The first real website takes over the placeholder and keeps its ID, so
	// research saved there stays with the site.
	first, err := svc.Create(ctx, org, user, Input{Name: "Shop", Domain: domain("shopexample.com")})
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != placeholder || first.Name != "Shop" || first.Domain == nil || *first.Domain != "shopexample.com" {
		t.Fatalf("first site = %+v, want placeholder %s renamed to Shop", first, placeholder)
	}
	if count, _ := repo.Count(ctx, org); count != 1 {
		t.Fatalf("active projects = %d, want 1", count)
	}

	// A placeholder created beside real sites never uses up the allowance.
	if _, err := pool.Exec(ctx, `INSERT INTO projects(id,organization_id,name) VALUES($1,$2,'Default')`, "default-"+org, org); err != nil {
		t.Fatal(err)
	}
	second, err := svc.Create(ctx, org, user, Input{Name: "Blog", Domain: domain("blogexample.com")})
	if err != nil {
		t.Fatalf("second site with placeholder present: %v", err)
	}
	if second.ID == "default-"+org {
		t.Fatal("placeholder was adopted although real sites already exist")
	}
	_, err = svc.Create(ctx, org, user, Input{Name: "Third", Domain: domain("thirdexample.com")})
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != "LIMIT_REACHED" {
		t.Fatalf("third site error = %v, want LIMIT_REACHED", err)
	}
}

// A Default project that already holds work is not renamed into another
// website: the work stays where it was saved and the new site is its own.
func TestDefaultWithSavedWorkIsNotTakenOverByANewSite(t *testing.T) {
	ctx := t.Context()
	pool := projectTestPool(ctx, t)
	org, user := seedProjectOwner(ctx, t, pool)
	svc := Service{Store: Repository{DB: pool}, Plans: fixedSiteLimit(3)}
	rows, err := svc.List(ctx, org, false, true)
	if err != nil || len(rows) != 1 {
		t.Fatalf("List() = %+v, %v", rows, err)
	}
	placeholder := rows[0].ID
	if _, err := pool.Exec(ctx, `INSERT INTO go_ai_trackers(project_id,organization_id,configuration) VALUES($1,$2,'{"brand":"Café Łódź","domain":"cafe-lodz.example"}')`, placeholder, org); err != nil {
		t.Fatal(err)
	}
	domain := "uplumo-test.com"
	created, err := svc.Create(ctx, org, user, Input{Name: "Uplumo", Domain: &domain})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == placeholder {
		t.Fatal("the Default project with saved work was renamed into the new site")
	}
	var name string
	if err := pool.QueryRow(ctx, `SELECT name FROM projects WHERE id=$1`, placeholder).Scan(&name); err != nil || name != "Default" {
		t.Fatalf("placeholder name = %q, %v; want it left as Default", name, err)
	}
}

// One project is one website: its domain can move between hosts of that site
// but never to another site, and a domain-less project gains one only within
// the plan's allowance. Only admins change it.
func TestProjectDomainStaysOneWebsite(t *testing.T) {
	ctx := t.Context()
	pool := projectTestPool(ctx, t)
	org, user := seedProjectOwner(ctx, t, pool)
	svc := Service{Store: Repository{DB: pool}, Plans: fixedSiteLimit(1)}
	d := func(s string) *string { return &s }
	site, err := svc.Create(ctx, org, user, Input{Name: "Shop", Domain: d("shop-one-test.com")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, org, user, site.ID, Input{Name: "Shop", Domain: d("www.shop-one-test.com")}); err != nil {
		t.Fatalf("moving to the www host of the same site: %v", err)
	}
	_, err = svc.Update(ctx, org, user, site.ID, Input{Name: "Shop", Domain: d("another-site-test.com")})
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != "CONFLICT" {
		t.Fatalf("switching to another website: err = %v, want CONFLICT", err)
	}
	// A Default placeholder beside a real site cannot become a second site
	// past the allowance of one.
	if _, err := pool.Exec(ctx, `INSERT INTO projects(id,organization_id,name) VALUES($1,$2,'Default')`, "default-"+org, org); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(ctx, org, user, "default-"+org, Input{Name: "Blog", Domain: d("blog-two-test.com")})
	if !errors.As(err, &typed) || typed.Code != "LIMIT_REACHED" {
		t.Fatalf("giving the placeholder a second website: err = %v, want LIMIT_REACHED", err)
	}
	member := "projects-test-viewer-" + org
	if _, err := pool.Exec(ctx, `INSERT INTO "user"(id,name,email) VALUES($1,'Viewer',$2)`, member, member+"@example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO member(id,organization_id,user_id,role,created_at) VALUES($1,$2,$3,'member',now())`, "m-"+member, org, member); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, org, member, site.ID, Input{Name: "Renamed", Domain: d("shop-one-test.com")}); err == nil {
		t.Fatal("a non-admin member changed the project")
	}
}
