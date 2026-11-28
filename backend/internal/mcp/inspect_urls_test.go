package mcp

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

type inspectConnections struct{}

func (inspectConnections) GetByProjectID(context.Context, string, string) (gsc.Connection, error) {
	return gsc.Connection{SiteURL: "https://example.test/", ConnectedByUserID: "user-1"}, nil
}

type inspectGoogle struct {
	mu    sync.Mutex
	calls int
}

func (g *inspectGoogle) QuerySearchAnalytics(context.Context, string, gsc.SearchRequest) ([]gsc.SearchRow, error) {
	return nil, nil
}

func (g *inspectGoogle) InspectURL(context.Context, string, string, string) (map[string]any, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls++
	return map[string]any{"indexStatusResult": map[string]any{"verdict": "PASS", "coverageState": "Submitted and indexed"}}, nil
}

type inspectMemoryCache struct {
	mu       sync.Mutex
	values   map[string][]byte
	counters map[string]int64
}

func (c *inspectMemoryCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.values[key]
	return v, ok, nil
}
func (c *inspectMemoryCache) MGet(context.Context, []string) ([][]byte, error) { return nil, nil }
func (c *inspectMemoryCache) Set(_ context.Context, key string, value []byte, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = value
	return nil
}
func (c *inspectMemoryCache) Del(context.Context, ...string) error { return nil }
func (c *inspectMemoryCache) Incr(_ context.Context, key string, delta int64, _ time.Duration) (int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.counters[key] += delta
	return c.counters[key], nil
}

func TestMCPInspectUsesTheDailyCounterAndTheCache(t *testing.T) {
	google := &inspectGoogle{}
	service := &gsc.Service{
		Connections: inspectConnections{},
		NewClient:   func(string, string) gsc.SearchClient { return google },
		Cache:       &inspectMemoryCache{values: map[string][]byte{}, counters: map[string]int64{}},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	run := func() (*callResult, error) {
		return inspectIndexing(t.Context(), logger, service, "org-1", "project-1", []string{"https://example.test/a"}, "https://uplumo.test/connect", metaFields{})
	}
	first, err := run()
	if err != nil {
		t.Fatal(err)
	}
	if google.calls != 1 || !strings.Contains(first.Content[0].Text, "1799 of 1800") {
		t.Fatalf("first: google calls = %d, text = %q; want 1 call and the counter at 1799 of 1800", google.calls, first.Content[0].Text)
	}
	second, err := run()
	if err != nil {
		t.Fatal(err)
	}
	if google.calls != 1 {
		t.Fatalf("a cached URL called Google again: %d calls", google.calls)
	}
	if !strings.Contains(second.Content[0].Text, "Submitted and indexed") || !strings.Contains(second.Content[0].Text, "1799 of 1800") {
		t.Fatalf("second text = %q", second.Content[0].Text)
	}
}
