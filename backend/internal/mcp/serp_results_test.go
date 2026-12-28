package mcp

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/keywords"
)

// serpBatch answers a SERP only when every lookup of the batch is in flight.
type serpBatch struct {
	keywords.DataProvider
	calls   atomic.Int32
	want    int32
	release chan struct{}
}

func (s *serpBatch) SerpLive(_ context.Context, _ string, req keywords.SerpRequest) ([]keywords.SerpItem, error) {
	if s.calls.Add(1) == s.want {
		close(s.release)
	}
	select {
	case <-s.release:
	case <-time.After(5 * time.Second):
		return nil, errors.New("the lookups ran one after another")
	}
	if req.Keyword == "broken" {
		return nil, errors.New("provider failed")
	}
	return []keywords.SerpItem{{Type: "organic", Domain: req.Keyword + ".example"}}, nil
}

func TestSerpResultsBuysABatchTogetherOncePerKeyword(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	org, project := "org-"+rand.Text(), "project-"+rand.Text()
	if _, err := db.Exec(t.Context(), `INSERT INTO organization(id,name,slug,created_at) VALUES($1,'MCP',$1,now())`, org); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), `DELETE FROM organization WHERE id=$1`, org) })
	if _, err := db.Exec(t.Context(), `INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'MCP','acme.com')`, project, org); err != nil {
		t.Fatal(err)
	}

	data := &serpBatch{want: 3, release: make(chan struct{})}
	deps := Deps{DB: db, KeywordResearch: &keywords.ResearchService{Data: data}}
	env := &callEnv{h: &handler{deps: deps}, deps: deps, auth: Auth{OrganizationID: org}}
	raw, _ := json.Marshal(map[string]any{"projectId": project, "queries": []map[string]string{{"keyword": "one"}, {"keyword": "broken"}, {"keyword": "three"}}})
	res, err := handleGetSerpResults(t.Context(), raw, env)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(res)
	var got struct {
		StructuredContent struct {
			Results []serpToolQueryResult `json:"results"`
		} `json:"structuredContent"`
	}
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	r := got.StructuredContent.Results
	if data.calls.Load() != 3 || len(r) != 3 {
		t.Fatalf("paid calls = %d, results = %s; want one per keyword", data.calls.Load(), encoded)
	}
	if !r[0].OK || *r[0].Items[0].Domain != "one.example" || r[1].OK || r[1].Error == "" || !r[2].OK || *r[2].Items[0].Domain != "three.example" {
		t.Fatalf("results = %s; want them in the order asked, with only the failed one missing", encoded)
	}
}
