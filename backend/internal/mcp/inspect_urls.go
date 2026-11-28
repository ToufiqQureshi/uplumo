package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

func inspectURLsTool() *tool {
	return &tool{
		Name: "inspect_urls", Title: "Inspect URLs in Google Search Console",
		Description:  "Read Google Search Console's index status for up to 10 URLs of the connected property. Results are kept 24 hours; each new URL counts as one of 1,800 free Google checks a day per property. Per-URL errors are reported inline; uses no credits.",
		InputSchema:  json.RawMessage(`{"type":"object","properties":{"projectId":{"type":"string","minLength":1},"urls":{"type":"array","items":{"type":"string","format":"uri"},"minItems":1,"maxItems":10}},"required":["projectId","urls"],"additionalProperties":false}`),
		OutputSchema: json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"},"reason":{"type":"string"},"connectUrl":{"type":"string"},"siteUrl":{"type":"string"},"results":{"type":"array","items":{"type":"object"}}},"required":["ok"],"additionalProperties":true}`),
		Annotations:  readOnlyAnnotations(), Handler: handleInspectURLs,
	}
}
func handleInspectURLs(ctx context.Context, raw json.RawMessage, env *callEnv) (*callResult, error) {
	var a struct {
		ProjectID string   `json:"projectId"`
		URLs      []string `json:"urls"`
	}
	if e := json.Unmarshal(raw, &a); e != nil || strings.TrimSpace(a.ProjectID) == "" {
		return nil, newAppErrorf("VALIDATION_ERROR", "projectId and urls are required")
	}
	if len(a.URLs) < 1 || len(a.URLs) > 10 {
		return nil, newAppErrorf("VALIDATION_ERROR", "urls must contain 1 to 10 items")
	}
	for _, raw := range a.URLs {
		u, e := url.Parse(raw)
		if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
			return nil, newAppErrorf("VALIDATION_ERROR", "Each URL must be an absolute HTTP or HTTPS URL.")
		}
	}
	access, e := env.h.authorizeProject(ctx, env.auth, a.ProjectID)
	if e != nil {
		return nil, e
	}
	meta := metaFields{ProjectID: access.Project.ID, URL: buildDashboardURL(env.auth.BaseURL, "/p/"+access.Project.ID+"/settings/integrations", nil)}
	connect := connectSearchConsoleURL(env.auth.BaseURL, access.Project.ID)
	if env.deps.GSC == nil {
		return nil, newAppErrorf("SERVICE_UNAVAILABLE", "Search Console is not available on this server.")
	}
	return inspectIndexing(ctx, env.deps.Logger, env.deps.GSC, access.Project.OrganizationID, access.Project.ID, a.URLs, connect, meta)
}

// indexInspector is the Search Console service call MCP uses: the same one the
// Indexing tab uses, so the 1,800 a day counter, the 24 hour cache and the
// shared in-flight calls apply here too.
type indexInspector interface {
	InspectIndexing(ctx context.Context, org, project string, urls []string) (gsc.InspectOutput, error)
}

func inspectIndexing(ctx context.Context, logger *slog.Logger, service indexInspector, org, project string, urls []string, connect string, meta metaFields) (*callResult, error) {
	out, e := service.InspectIndexing(ctx, org, project, urls)
	if e != nil {
		if errors.Is(e, gsc.ErrConnectionNotFound) {
			return mcpResponse("Search Console is not connected for this project. Connect it at "+connect, map[string]any{"ok": false, "reason": "gsc_not_connected", "connectUrl": connect}, meta), nil
		}
		if gsc.IsValidationError(e) {
			return nil, newAppErrorf("INVALID_REQUEST", e.Error())
		}
		if code, msg, ok := gsc.PublicError(e); ok {
			if code == "gsc_reconnect_required" {
				msg += " (reconnect at " + connect + ")"
			}
			return mcpResponse(msg, map[string]any{"ok": false, "reason": code, "connectUrl": connect}, meta), nil
		}
		logger.ErrorContext(ctx, "MCP GSC URL inspection", "project_id", project, "err", e)
		return mcpResponse("Search Console URL inspection is temporarily unavailable.", map[string]any{"ok": false, "reason": "api_error", "connectUrl": connect}, meta), nil
	}
	lines := []string{fmt.Sprintf("%s · inspected %d URLs · %d of %d Google checks left today", out.SiteURL, len(out.Results), out.InspectionsRemaining, out.InspectionsLimit)}
	for _, r := range out.Results {
		if r.Error != "" || r.Inspection == nil {
			lines = append(lines, "  "+r.URL+" — error: "+r.Error)
			continue
		}
		verdict, coverage := r.Inspection.Verdict, r.Inspection.CoverageState
		if verdict == "" {
			verdict = "UNKNOWN"
		}
		if coverage == "" {
			coverage = "—"
		}
		if canonical := r.Inspection.GoogleCanonical; canonical != "" {
			coverage += ", google-canonical " + canonical
		}
		lines = append(lines, "  "+r.URL+" — "+verdict+": "+coverage)
	}
	return mcpResponse(strings.Join(lines, "\n"), map[string]any{"ok": true, "siteUrl": out.SiteURL, "results": out.Results, "inspectionsRemaining": out.InspectionsRemaining}, meta), nil
}
