package google

import (
	"context"
	"encoding/base64"
	"fmt"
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
	if !strings.Contains(write.Get("scope"), GSCWriteScope) || strings.Contains(write.Get("scope"), "readonly") || write.Has("include_granted_scopes") || write.Get("scope") != "openid email profile "+GSCWriteScope {
		t.Fatalf("write scope = %q, include_granted_scopes = %v", write.Get("scope"), write.Has("include_granted_scopes"))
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

// Asking for sitemap access must update the grant the user already has, not
// add a second one, and keep the scope Google returned (webmasters, which also
// covers every read).
func TestWriteConsentReplacesTheScopeOnTheSameSearchConsoleGrant(t *testing.T) {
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
	cipher, err := NewTokenCipher("v1", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	if err != nil {
		t.Fatal(err)
	}
	service := &OAuthService{Tokens: &TokenService{Pool: pool, Cipher: cipher}}
	user := fmt.Sprintf("user-write-scope-%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, `INSERT INTO "user" (id, name, email) VALUES ($1, $1, $2)`, user, user+"@example.test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM account WHERE user_id=$1`, user)
		_, _ = pool.Exec(context.WithoutCancel(ctx), `DELETE FROM "user" WHERE id=$1`, user)
	})
	gsc, err := integrationFor("gsc")
	if err != nil {
		t.Fatal(err)
	}
	readScope := "openid https://www.googleapis.com/auth/userinfo.email https://www.googleapis.com/auth/userinfo.profile https://www.googleapis.com/auth/webmasters.readonly"
	writeScope := "openid https://www.googleapis.com/auth/userinfo.email https://www.googleapis.com/auth/userinfo.profile " + GSCWriteScope
	for _, scope := range []string{readScope, writeScope} {
		if err := service.upsertGrant(ctx, user, gsc, "google-account-1", tokenResponse{AccessToken: "access", RefreshToken: "refresh", ExpiresIn: 3600, Scope: scope}); err != nil {
			t.Fatal(err)
		}
	}
	var rows int
	var saved string
	if err := pool.QueryRow(ctx, `SELECT count(*), max(scope) FROM account WHERE user_id=$1 AND provider_id='google-search-console'`, user).Scan(&rows, &saved); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || !strings.Contains(saved, GSCWriteScope) || strings.Contains(saved, "readonly") {
		t.Fatalf("grant rows = %d, scope = %q; want one row holding the write scope", rows, saved)
	}
}
