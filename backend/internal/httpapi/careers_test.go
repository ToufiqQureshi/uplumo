package httpapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/careers"
	"github.com/toufiqqureshi/uplumo/backend/internal/site"
)

type allowAll struct{}

func (allowAll) Allow(context.Context, string, int, time.Duration) (bool, time.Duration, error) {
	return true, 0, nil
}

// Candidates apply without an Uplumo account, so the apply route sits
// outside the session wall; the staff routes stay hidden behind it.
func TestCareersApplyIsPublicAndStaffRoutesAreHidden(t *testing.T) {
	pages, err := site.New(&url.URL{Scheme: "https", Host: "uplumo.com"}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(Deps{
		Logger: discardLogger, DB: healthy, Redis: healthy, Auth: auth.NewService(nil, testSecret), Site: pages,
		Careers: &careers.Service{}, CareersLimiter: allowAll{},
	})
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	_ = w.WriteField("role", "astronaut")
	_ = w.WriteField("experience", "1")
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/careers/applications", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_role") {
		t.Fatalf("apply without a session = %d %s, want the form's own validation", rec.Code, rec.Body)
	}
	for _, path := range []string{"/api/v1/staff/careers", "/api/v1/staff/careers/x/cv"} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Fatalf("%s without a session = %d", path, rec.Code)
		}
	}
}
