package google

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
)

func TestSearchConsoleConsentStaysReadOnlyUntilSitemapAccessIsAsked(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	service := &OAuthService{
		States:       StateStore{Pool: pool},
		Tokens:       &TokenService{ClientID: "client", ClientSecret: "secret"},
		PublicOrigin: "https://app.example.test",
	}
	query := func(raw string, err error) url.Values {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		parsed, parseErr := url.Parse(raw)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		return parsed.Query()
	}

	normal := query(service.Start(ctx, "user-scope-1", "gsc", "/settings"))
	if normal.Get("scope") != "openid email profile https://www.googleapis.com/auth/webmasters.readonly" || normal.Has("include_granted_scopes") {
		t.Fatalf("default connection scope = %q, include_granted_scopes = %v", normal.Get("scope"), normal.Has("include_granted_scopes"))
	}
	write := query(service.StartWriteAccess(ctx, "user-scope-1", "gsc", "/settings"))
	if !strings.Contains(write.Get("scope"), GSCWriteScope) || strings.Contains(write.Get("scope"), "readonly") || write.Get("include_granted_scopes") != "true" {
		t.Fatalf("write scope = %q, include_granted_scopes = %q", write.Get("scope"), write.Get("include_granted_scopes"))
	}
	if _, err := service.StartWriteAccess(ctx, "user-scope-1", "ga4", "/settings"); err == nil {
		t.Fatal("write access was started for Analytics")
	}
}

func TestWriteAccessIsRefusedForAnalytics(t *testing.T) {
	mux := http.NewServeMux()
	MountOAuth(mux, OAuthDeps{
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		WithSession: func(next http.Handler) http.Handler { return next },
	})
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/google/oauth/ga4/start", strings.NewReader(`{"callbackURL":"/settings","writeAccess":true}`))
	r = r.WithContext(auth.WithUser(r.Context(), auth.User{ID: "user_1", OrganizationID: "org_1", Role: "owner"}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d, body %s; want 400", rec.Code, rec.Body)
	}
}
