package plagiarism

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// fakeSearch answers exact-phrase searches: a phrase in copied is found on
// copier.example (and on the website itself, which must not count).
type fakeSearch struct {
	mu       sync.Mutex
	searched []string
	copied   map[string]bool
	fail     bool
	charged  []float64
}

func (f *fakeSearch) DoBudgetedWithDelivery(_ context.Context, _ string, _ spend.Feature, ceilingUSD float64, work func(dataforseo.DoBudgetedRequest) (float64, error)) error {
	usd, err := work(func(_, _ string, body []byte, _ bool) (json.RawMessage, error) {
		var task []struct {
			Keyword string `json:"keyword"`
		}
		_ = json.Unmarshal(body, &task)
		f.mu.Lock()
		f.searched = append(f.searched, task[0].Keyword)
		fail := f.fail
		f.mu.Unlock()
		if fail {
			return nil, errors.New("provider down")
		}
		phrase := strings.Trim(task[0].Keyword, `"`)
		// Google answers every quoted phrase with loosely related pages, as
		// the live API does (shape from a real response, 18 Dec 2026).
		loose := `{"type":"organic","url":"https://google.com/goto?url=CAES1","domain":"google.com","breadcrumb":"https://www.studocu.com › document","title":"Agencies and rankings notes","description":"On Studocu you find all the lecture notes for agencies tracking rankings.","highlighted":["agencies","rankings"]}`
		items := `[` + loose + `]`
		if f.copied[phrase] {
			snippet, _ := json.Marshal("12 Mar 2026 — ... " + strings.ToLower(phrase[10:]) + " ...")
			items = `[` + loose + `,
				{"type":"organic","url":"https://google.com/goto?url=CAES2","domain":"google.com","breadcrumb":"https://copier.example › blog › post","title":"Copied","description":` + string(snippet) + `},
				{"type":"organic","url":"https://www.acme.test/blog","domain":"www.acme.test","title":"Ours","description":` + string(snippet) + `},
				{"type":"paid","url":"https://ads.example/","domain":"ads.example","title":"Ad","description":` + string(snippet) + `}]`
		}
		return json.RawMessage(`{"tasks":[{"result":[{"items":` + items + `}]}]}`), nil
	})
	if errors.Is(err, dataforseo.ErrNothingDelivered) {
		usd = 0
	}
	f.mu.Lock()
	f.charged = append(f.charged, min(usd, ceilingUSD))
	f.mu.Unlock()
	return err
}

type env struct {
	db             *pgxpool.Pool
	svc            *Service
	dfs            *fakeSearch
	org, project   string
	other, foreign string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL required")
	}
	ctx := t.Context()
	db, err := pgdb.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	e := &env{db: db, dfs: &fakeSearch{copied: map[string]bool{}}, org: "org-" + rand.Text(), other: "org-" + rand.Text(), project: "p-" + rand.Text(), foreign: "p-" + rand.Text()}
	for _, org := range []string{e.org, e.other} {
		if _, err := db.Exec(ctx, `INSERT INTO organization (id, name, slug, created_at) VALUES ($1, $1, $1, now())`, org); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.WithoutCancel(ctx), `DELETE FROM organization WHERE id = ANY($1)`, []string{e.org, e.other})
	})
	if _, err := db.Exec(ctx, `INSERT INTO projects (id, organization_id, name, domain) VALUES ($1, $2, 'Acme', 'https://www.acme.test/'), ($3, $4, 'Other', 'other.test')`,
		e.project, e.org, e.foreign, e.other); err != nil {
		t.Fatal(err)
	}
	e.svc = &Service{DB: db, DFS: e.dfs, PriceUSD: 40.0 / 1280, Now: func() time.Time { return time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC) }}
	return e
}

// article is a text of eight long sentences.
func article() (string, []string) {
	var sentences []string
	for i := range 8 {
		sentences = append(sentences, fmt.Sprintf("Sentence number %d explains how small agencies track their clients' rankings every single week without spreadsheets", i))
	}
	return strings.Join(sentences, ". ") + ".", sentences
}

func TestACheckFindsCopiedSentencesAndChargesOnce(t *testing.T) {
	e := newEnv(t)
	text, sentences := article()
	picked := pickSentences(text, maxSentences)
	e.dfs.copied[picked[0]] = true
	e.dfs.copied[picked[3]] = true
	got, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	if len(e.dfs.searched) != maxSentences || len(sentences) <= maxSentences {
		t.Fatalf("searched %d sentences", len(e.dfs.searched))
	}
	for _, k := range e.dfs.searched {
		if !strings.HasPrefix(k, `"`) || !strings.HasSuffix(k, `"`) {
			t.Fatalf("search %q is not an exact phrase", k)
		}
		// Google matches a quoted phrase of about 15 words; longer ones come
		// back with loose matches only.
		if words := len(strings.Fields(k)); words > 15 {
			t.Fatalf("search %q has %d words", k, words)
		}
	}
	if got.Checked != 6 || got.Found != 2 || got.Original != 66 {
		t.Fatalf("result = checked %d found %d original %d", got.Checked, got.Found, got.Original)
	}
	if len(got.Sources) != 1 || got.Sources[0].Domain != "copier.example" || got.Sources[0].URL != "https://copier.example" || got.Sources[0].Sentences != 2 {
		t.Fatalf("sources = %+v (loose matches, the website's own page and ads must not count)", got.Sources)
	}
	if len(e.dfs.charged) != 1 || e.dfs.charged[0] != e.svc.PriceUSD {
		t.Fatalf("charged = %v, want one charge of the flat price", e.dfs.charged)
	}
	// The same text again is answered from the saved check: free.
	again, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: "  " + strings.ToUpper(text) + "\n"})
	if err != nil || !again.Reused || again.Credits != 0 || again.Found != 2 || len(e.dfs.searched) != maxSentences || len(e.dfs.charged) != 1 {
		t.Fatalf("again = %+v, %v; searches %d, charges %d", again, err, len(e.dfs.searched), len(e.dfs.charged))
	}
	// A week later it is checked again.
	e.svc.Now = func() time.Time { return time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC) }
	if _, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: text}); err != nil || len(e.dfs.charged) != 2 {
		t.Fatalf("after a week: %v, charges %d", err, len(e.dfs.charged))
	}
}

func TestNothingIsChargedWhenNoSearchAnswers(t *testing.T) {
	e := newEnv(t)
	e.dfs.fail = true
	text, _ := article()
	if _, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: text}); !errors.Is(err, dataforseo.ErrNothingDelivered) {
		t.Fatalf("err = %v", err)
	}
	if len(e.dfs.charged) != 1 || e.dfs.charged[0] != 0 {
		t.Fatalf("charged = %v, want 0", e.dfs.charged)
	}
	var saved int
	_ = e.db.QueryRow(t.Context(), `SELECT count(*) FROM go_plagiarism_checks WHERE project_id = $1`, e.project).Scan(&saved)
	if saved != 0 {
		t.Fatal("a failed check was saved and would be reused")
	}
}

func TestChecksThatCannotRunBuyNothing(t *testing.T) {
	e := newEnv(t)
	text, _ := article()
	cases := []struct {
		name, org, project, text string
	}{
		{"too short", e.org, e.project, "A short note about rankings."},
		{"no sentences", e.org, e.project, strings.Repeat("Short line here. ", 30)},
		{"too long", e.org, e.project, strings.Repeat("a", maxTextRunes+1) + " " + text},
		{"another workspace's website", e.org, e.foreign, text},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := e.svc.Check(t.Context(), tc.org, tc.project, Input{Text: tc.text})
			if !errors.As(err, new(ValidationError)) {
				t.Fatalf("err = %v", err)
			}
		})
	}
	if len(e.dfs.searched) != 0 || len(e.dfs.charged) != 0 {
		t.Fatalf("searched %d, charged %v", len(e.dfs.searched), e.dfs.charged)
	}
}

func TestPickSentences(t *testing.T) {
	text := "Short one. See https://acme.test/pricing for every plan and price we sell today. " +
		`He said "this is a quote with many words in it" to us. ` +
		"यह एक लंबा वाक्य है जो हिंदी में लिखा गया है और इसमें आठ से अधिक शब्द हैं। " +
		"The same long sentence about rankings and agencies appears here twice in a row. " +
		"The same long sentence about rankings and agencies appears here twice in a row."
	got := pickSentences(text, 6)
	if len(got) != 2 || !strings.HasPrefix(got[0], "यह एक लंबा") || !strings.HasPrefix(got[1], "The same long sentence") {
		t.Fatalf("picked = %q", got)
	}
	long := strings.Repeat("word ", 50) + "end."
	if words := len(strings.Fields(pickSentences(long, 6)[0])); words != phraseWords {
		t.Fatalf("a long sentence is searched with %d words, want %d", words, phraseWords)
	}
}
