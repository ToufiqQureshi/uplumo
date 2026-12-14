package ads

import (
	"net/http"
	"net/url"
	"strings"
)

// DashboardOrigin is the canonical origin of the separate Uplumo Ads dashboard.
const DashboardOrigin = "https://ads.uplumo.com"

// RedirectDashboard sends a primary-origin deep link to the Ads dashboard.
func RedirectDashboard(w http.ResponseWriter, r *http.Request) {
	destination := DashboardOrigin + "/ads/" + url.PathEscape(r.PathValue("projectId"))
	if issue := r.URL.Query().Get("error"); issue != "" {
		destination += "?" + url.Values{"error": {issue}}.Encode()
	}
	http.Redirect(w, r, destination, http.StatusSeeOther)
}

// DashboardHost serves only the ads SPA routes and bundled assets on the
// dedicated host. Session cookies stay on the main origin.
func DashboardHost(next, app http.Handler, enabled bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.EqualFold(r.Host, "ads.uplumo.com") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("X-Robots-Tag", "noindex")
		if !enabled || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/" {
			http.Redirect(w, r, "https://uplumo.com", http.StatusSeeOther)
			return
		}
		project, ok := strings.CutPrefix(r.URL.Path, "/ads/")
		switch r.URL.Path {
		case "/logo.svg", "/favicon.ico", "/favicon-16x16.png", "/favicon-32x32.png", "/apple-touch-icon.png", "/site.webmanifest":
			app.ServeHTTP(w, r)
			return
		case "/site/analytics.js":
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") || (ok && project != "" && !strings.Contains(project, "/")) {
			app.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	})
}
