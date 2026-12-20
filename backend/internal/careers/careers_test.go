package careers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/emailauth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

var pdf = []byte("%PDF-1.4\n1 0 obj << >> endobj\ntrailer << >>\n%%EOF\n")

func valid() Application {
	return Application{
		Role: "golang-developer", Name: "Asha Verma", Email: "asha@example.test", Phone: "+91 98765 43210",
		City: "Pune", Experience: 3, Links: "https://github.com/example\nhttps://example.test/work",
		Note: "I have built and run Go services for three years.",
	}
}

func TestValidateRefusesWhatStaffCannotTrust(t *testing.T) {
	cases := map[string]func(*Application){
		"unknown role":       func(a *Application) { a.Role = "astronaut" },
		"empty name":         func(a *Application) { a.Name = "  " },
		"long name":          func(a *Application) { a.Name = strings.Repeat("a", maxNameRunes+1) },
		"name on two lines":  func(a *Application) { a.Name = "Asha\nVerma" },
		"bad email":          func(a *Application) { a.Email = "asha@" },
		"email with a name":  func(a *Application) { a.Email = "Asha <asha@example.test>" },
		"short phone":        func(a *Application) { a.Phone = "12345" },
		"phone with letters": func(a *Application) { a.Phone = "98765abcde" },
		"long phone":         func(a *Application) { a.Phone = "12345678901" + strings.Repeat("-", 22) },
		"empty city":         func(a *Application) { a.City = "" },
		"negative years":     func(a *Application) { a.Experience = -1 },
		"too many years":     func(a *Application) { a.Experience = maxExperienceYears + 1 },
		"script link":        func(a *Application) { a.Links = "javascript:alert(1)" },
		"link without host":  func(a *Application) { a.Links = "https://" },
		"long links":         func(a *Application) { a.Links = "https://example.test/" + strings.Repeat("a", maxLinksRunes) },
		"short note":         func(a *Application) { a.Note = "Hire me." },
		"long note":          func(a *Application) { a.Note = strings.Repeat("a", maxNoteRunes+1) },
		"control character":  func(a *Application) { a.Note = "I have built Go services\x00 for years." },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			a := valid()
			mutate(&a)
			if _, _, err := validate(a); !errors.Is(err, ErrInvalid) {
				t.Fatalf("accepted %+v", a)
			}
		})
	}
	ok := map[string]func(*Application){
		"as sent": func(*Application) {},
		"unicode name": func(a *Application) {
			a.Name, a.City = "अनन्या शर्मा", "बेंगलुरु"
		},
		"longest name":         func(a *Application) { a.Name = strings.Repeat("ा", maxNameRunes) },
		"no links":             func(a *Application) { a.Links = "" },
		"open application":     func(a *Application) { a.Role = OpenApplication },
		"fresher":              func(a *Application) { a.Experience = 0 },
		"note on many lines":   func(a *Application) { a.Note = "Line one of my note.\r\nLine two\tof it." },
		"longest note":         func(a *Application) { a.Note = strings.Repeat("a", maxNoteRunes) },
		"phone without spaces": func(a *Application) { a.Phone = "919876543210" },
	}
	for name, mutate := range ok {
		t.Run(name, func(t *testing.T) {
			a := valid()
			mutate(&a)
			if _, _, err := validate(a); err != nil {
				t.Fatalf("refused %+v: %v", a, err)
			}
		})
	}
}

func TestValidateCVAcceptsOnlyAPDFUpTo5MB(t *testing.T) {
	big := append(append([]byte{}, pdf...), make([]byte, MaxCVBytes)...)
	for name, cv := range map[string][]byte{"none": nil, "too big": big, "word file": []byte("PK\x03\x04word"), "html": []byte("<html>%PDF-")} {
		if err := validateCV(cv); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s accepted", name)
		}
	}
	if err := validateCV(append([]byte{}, pdf...)); err != nil {
		t.Fatal(err)
	}
	if err := validateCV(append(append([]byte{}, pdf...), make([]byte, MaxCVBytes-len(pdf))...)); err != nil {
		t.Fatalf("5 MB PDF refused: %v", err)
	}
}

// Every role on the page has a slug the form can send, and no two share one.
func TestRolesHaveUniqueSlugsAndFullDescriptions(t *testing.T) {
	seen := map[string]bool{OpenApplication: true}
	for _, team := range Roles() {
		for _, r := range team.Roles {
			if seen[r.Slug] {
				t.Errorf("slug %q used twice", r.Slug)
			}
			seen[r.Slug] = true
			if title, ok := roleTitle(r.Slug); !ok || title != r.Title {
				t.Errorf("roleTitle(%q) = %q, %v", r.Slug, title, ok)
			}
			if r.Pay == "" || r.Summary == "" || len(r.Do) < 3 || len(r.First90) < 2 || len(r.Must) < 2 {
				t.Errorf("%s lacks a full description", r.Slug)
			}
		}
	}
	if len(seen) != len(roles)+1 {
		t.Errorf("Roles() lists %d roles, want %d", len(seen)-1, len(roles))
	}
}

type env struct {
	db       *pgxpool.Pool
	mux      *http.ServeMux
	ip       string
	staff    auth.User
	customer auth.User
}

func newEnv(t *testing.T) env {
	t.Helper()
	dsn, redisURL := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_REDIS_URL")
	if dsn == "" || redisURL == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL and TEST_REDIS_URL required")
		}
		t.Skip("TEST_DATABASE_URL or TEST_REDIS_URL not set")
	}
	db, err := pgdb.Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opts)
	t.Cleanup(func() { _ = rdb.Close() })
	e := env{
		db: db, mux: http.NewServeMux(), ip: "203.0.113." + rand.Text()[:6],
		staff:    auth.User{ID: "staff-1", Email: "staff@example.test"},
		customer: auth.User{ID: "customer-1", Email: "customer@example.test"},
	}
	header := "X-Test-User"
	users := map[string]auth.User{"staff": e.staff, "customer": e.customer}
	Mount(e.mux, Deps{
		Service: &Service{DB: db}, Logger: slog.New(slog.DiscardHandler),
		WithSession: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if u, ok := users[r.Header.Get(header)]; ok {
					r = r.WithContext(auth.WithUser(r.Context(), u))
				}
				next.ServeHTTP(w, r)
			})
		},
		IsStaff:  func(_ context.Context, u auth.User) (bool, error) { return u.ID == e.staff.ID, nil },
		Limiter:  emailauth.RedisLimiter{Client: rdb},
		ClientIP: func(r *http.Request) string { return r.Header.Get("X-Test-IP") },
	})
	return e
}

// form builds a multipart application; cv nil sends no file.
func form(t *testing.T, a Application, cv []byte, extra map[string]string) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fields := map[string]string{"role": a.Role, "name": a.Name, "email": a.Email, "phone": a.Phone, "city": a.City,
		"experience": "3", "links": a.Links, "note": a.Note}
	for k, v := range extra {
		fields[k] = v
	}
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if cv != nil {
		f, err := w.CreateFormFile("cv", "cv.pdf")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(cv); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, w.FormDataContentType()
}

func (e env) apply(t *testing.T, a Application, cv []byte, extra map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	body, contentType := form(t, a, cv, extra)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/careers/applications", body)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Test-IP", e.ip)
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func (e env) call(t *testing.T, who, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("X-Test-User", who)
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

// unique gives each test its own email so tests never collide.
func unique(a Application) Application {
	a.Email = strings.ToLower(rand.Text()) + "@example.test"
	return a
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return body.Error.Code
}

func TestApplySavesTheApplicationAndCVOnce(t *testing.T) {
	e := newEnv(t)
	a := unique(valid())
	t.Cleanup(func() {
		_, _ = e.db.Exec(context.Background(), `DELETE FROM go_job_applications WHERE lower(email)=lower($1)`, a.Email)
	})
	if rec := e.apply(t, a, pdf, nil); rec.Code != http.StatusCreated {
		t.Fatalf("apply = %d %s", rec.Code, rec.Body)
	}
	var saved []byte
	var title, status string
	if err := e.db.QueryRow(t.Context(), `SELECT cv,role_title,status FROM go_job_applications WHERE email=$1`, a.Email).Scan(&saved, &title, &status); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(saved, pdf) || title != "Golang Developer" || status != "new" {
		t.Fatalf("saved cv %d bytes, title %q, status %q", len(saved), title, status)
	}
	// Same person, same role, different letter case: one application only.
	again := a
	again.Email = strings.ToUpper(a.Email)
	if rec := e.apply(t, again, pdf, nil); rec.Code != http.StatusConflict || errorCode(t, rec) != "already_applied" {
		t.Fatalf("second application = %d %s", rec.Code, rec.Body)
	}
	// A different role is a new application.
	other := a
	other.Role = OpenApplication
	if rec := e.apply(t, other, pdf, nil); rec.Code != http.StatusCreated {
		t.Fatalf("open application = %d %s", rec.Code, rec.Body)
	}
}

func TestConcurrentDoubleSubmitSavesOneApplication(t *testing.T) {
	e := newEnv(t)
	a := unique(valid())
	t.Cleanup(func() {
		_, _ = e.db.Exec(context.Background(), `DELETE FROM go_job_applications WHERE email=$1`, a.Email)
	})
	const n = 5
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() { codes <- e.apply(t, a, pdf, nil).Code })
	}
	wg.Wait()
	close(codes)
	created := 0
	for code := range codes {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
		default:
			t.Errorf("unexpected status %d", code)
		}
	}
	var rows int
	if err := e.db.QueryRow(t.Context(), `SELECT count(*) FROM go_job_applications WHERE email=$1`, a.Email).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if created != 1 || rows != 1 {
		t.Fatalf("created %d, rows %d, want 1 and 1", created, rows)
	}
}

func TestApplyRefusesBadUploadsWithAFieldTheFormCanMark(t *testing.T) {
	e := newEnv(t)
	tooBig := append(append([]byte{}, pdf...), make([]byte, MaxCVBytes+128<<10)...)
	cases := []struct {
		name   string
		cv     []byte
		extra  map[string]string
		status int
		code   string
	}{
		{"no cv", nil, nil, http.StatusBadRequest, "invalid_cv"},
		{"word file", []byte("PK\x03\x04 not a pdf"), nil, http.StatusBadRequest, "invalid_cv"},
		{"cv over 5 MB", tooBig, nil, http.StatusRequestEntityTooLarge, "invalid_cv"},
		{"years not a number", pdf, map[string]string{"experience": "three"}, http.StatusBadRequest, "invalid_experience"},
		{"unknown role", pdf, map[string]string{"role": "ceo"}, http.StatusBadRequest, "invalid_role"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := unique(valid())
			rec := e.apply(t, a, c.cv, c.extra)
			if rec.Code != c.status || errorCode(t, rec) != c.code {
				t.Fatalf("= %d %s, want %d %s", rec.Code, rec.Body, c.status, c.code)
			}
			var rows int
			if err := e.db.QueryRow(t.Context(), `SELECT count(*) FROM go_job_applications WHERE email=$1`, a.Email).Scan(&rows); err != nil || rows != 0 {
				t.Fatalf("rows = %d, %v", rows, err)
			}
		})
	}
}

func TestBotsAndFloodsAreStopped(t *testing.T) {
	e := newEnv(t)
	bot := unique(valid())
	if rec := e.apply(t, bot, pdf, map[string]string{honeypotField: "https://spam.test"}); rec.Code != http.StatusCreated {
		t.Fatalf("honeypot = %d", rec.Code)
	}
	var rows int
	if err := e.db.QueryRow(t.Context(), `SELECT count(*) FROM go_job_applications WHERE email=$1`, bot.Email).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("bot application saved: %d %v", rows, err)
	}
	// The honeypot request counted; the rest of the window is for refusals.
	for i := 1; i < submitLimit; i++ {
		if rec := e.apply(t, unique(valid()), nil, nil); rec.Code != http.StatusBadRequest {
			t.Fatalf("request %d = %d", i+1, rec.Code)
		}
	}
	if rec := e.apply(t, unique(valid()), pdf, nil); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("request over the limit = %d %s", rec.Code, rec.Body)
	}
}

func TestStaffSeeManageAndDeleteApplications(t *testing.T) {
	e := newEnv(t)
	a := unique(valid())
	a.Name = "Asha / Verma"
	t.Cleanup(func() {
		_, _ = e.db.Exec(context.Background(), `DELETE FROM go_job_applications WHERE email=$1`, a.Email)
	})
	if rec := e.apply(t, a, pdf, nil); rec.Code != http.StatusCreated {
		t.Fatalf("apply = %d %s", rec.Code, rec.Body)
	}
	find := func() StaffApplication {
		t.Helper()
		rec := e.call(t, "staff", http.MethodGet, "/api/v1/staff/careers", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("list = %d %s", rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), "%PDF") {
			t.Fatal("list sends CV bytes")
		}
		var body struct{ Applications []StaffApplication }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		for _, got := range body.Applications {
			if got.Email == a.Email {
				return got
			}
		}
		t.Fatalf("application %s not listed", a.Email)
		return StaffApplication{}
	}
	got := find()
	if got.Name != a.Name || got.RoleTitle != "Golang Developer" || got.Phone != a.Phone || got.City != a.City ||
		got.Experience != 3 || got.Links != a.Links || got.Note != a.Note || got.CVBytes != len(pdf) || got.Status != "new" {
		t.Fatalf("listed %+v", got)
	}

	// Customers and visitors get the same not-found as a missing route.
	for _, who := range []string{"customer", ""} {
		for _, req := range [][2]string{{http.MethodGet, "/api/v1/staff/careers"}, {http.MethodGet, "/api/v1/staff/careers/" + got.ID + "/cv"},
			{http.MethodPost, "/api/v1/staff/careers/" + got.ID + "/status"}, {http.MethodDelete, "/api/v1/staff/careers/" + got.ID}} {
			if rec := e.call(t, who, req[0], req[1], `{"status":"hired"}`); rec.Code != http.StatusNotFound {
				t.Fatalf("%q %s %s = %d", who, req[0], req[1], rec.Code)
			}
		}
	}

	rec := e.call(t, "staff", http.MethodGet, "/api/v1/staff/careers/"+got.ID+"/cv", "")
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), pdf) {
		t.Fatalf("cv = %d, %d bytes", rec.Code, rec.Body.Len())
	}
	if h := rec.Header(); h.Get("Content-Type") != "application/pdf" || h.Get("Content-Disposition") != `attachment; filename="Asha-Verma-cv.pdf"` ||
		h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("cv headers %v", h)
	}

	if rec := e.call(t, "staff", http.MethodPost, "/api/v1/staff/careers/"+got.ID+"/status", `{"status":"maybe"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown status = %d", rec.Code)
	}
	if rec := e.call(t, "staff", http.MethodPost, "/api/v1/staff/careers/"+got.ID+"/status", `{"status":"shortlisted"}`); rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	if got = find(); got.Status != "shortlisted" || got.StatusChangedBy != e.staff.Email || got.StatusChangedAt == nil || time.Since(*got.StatusChangedAt) > time.Minute {
		t.Fatalf("after status %+v", got)
	}

	if rec := e.call(t, "staff", http.MethodDelete, "/api/v1/staff/careers/"+got.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d", rec.Code)
	}
	for _, req := range [][2]string{{http.MethodGet, "/api/v1/staff/careers/" + got.ID + "/cv"}, {http.MethodDelete, "/api/v1/staff/careers/" + got.ID},
		{http.MethodPost, "/api/v1/staff/careers/" + got.ID + "/status"}} {
		if rec := e.call(t, "staff", req[0], req[1], `{"status":"hired"}`); rec.Code != http.StatusNotFound {
			t.Fatalf("after delete %s = %d", req[0], rec.Code)
		}
	}
}
