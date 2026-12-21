package httpapi

import "strings"

// spaRoutes lists every page route of the React app, as the router declares
// them (frontend/src/routeTree.gen.ts, `fullPath`). A segment starting with
// "$" is a parameter and matches any one non-empty segment.
// TestSPARoutesMatchRouteTree fails when this list and the generated route
// tree disagree, so a new screen cannot silently start answering 404.
var spaRoutes = []string{
	"/ads/$projectId",
	"/accept-invitation/$id",
	"/ai",
	"/auth-error",
	"/billing",
	"/billing/fix-payment",
	"/billing/plan",
	"/billing/receipts/$paymentId",
	"/forgot-password",
	"/oauth-consent",
	"/onboarding",
	"/p/$projectId",
	"/p/$projectId/ai-opportunities",
	"/p/$projectId/ai-sentiment",
	"/p/$projectId/ai-visibility",
	"/p/$projectId/ai-visibility/ideas",
	"/p/$projectId/ai-visibility/opportunities",
	"/p/$projectId/ai-visibility/prompts",
	"/p/$projectId/ai-visibility/research",
	"/p/$projectId/ai-visibility/sentiment",
	"/p/$projectId/ai-visibility/setup",
	"/p/$projectId/ai-visibility/test",
	"/p/$projectId/analytics",
	"/p/$projectId/audit",
	"/p/$projectId/audit/issues/$resultId",
	"/p/$projectId/backlinks",
	"/p/$projectId/brand-lookup",
	"/p/$projectId/content-editor",
	"/p/$projectId/context",
	"/p/$projectId/domain",
	"/p/$projectId/fix-it",
	"/p/$projectId/growmy",
	"/p/$projectId/keywords",
	"/p/$projectId/local-visibility",
	"/p/$projectId/next-actions",
	"/p/$projectId/prompt-explorer",
	"/p/$projectId/prompt-ideas",
	"/p/$projectId/prompt-tracking",
	"/p/$projectId/rank-tracking",
	"/p/$projectId/rank-tracking/$configId",
	"/p/$projectId/reports",
	"/p/$projectId/reports/$reportId",
	"/p/$projectId/reports/new",
	"/p/$projectId/reports/templates",
	"/p/$projectId/rifza",
	"/p/$projectId/sam",
	"/p/$projectId/saved",
	"/p/$projectId/search-performance",
	"/p/$projectId/settings",
	"/p/$projectId/settings/context",
	"/p/$projectId/settings/integrations",
	"/projects",
	"/r/audit/$token",
	"/referrals",
	"/reset-password",
	"/settings",
	"/settings/branding",
	"/settings/organization",
	"/sign-in",
	"/sign-up",
	"/staff",
	"/staff/activity",
	"/staff/careers",
	"/staff/customers",
	"/staff/finance",
	"/staff/marketing",
	"/staff/payouts",
	"/staff/subscriptions",
	"/staff/support",
	"/subscribe",
	"/support",
	"/verify-email",
}

// isSPARoute reports whether name, a cleaned request path without its leading
// slash, is a page the React router renders. The empty name is the root.
func isSPARoute(name string) bool {
	if name == "" {
		return true
	}
	segments := strings.Split(name, "/")
	for _, route := range spaRoutes {
		if routeMatches(strings.Split(route[1:], "/"), segments) {
			return true
		}
	}
	return false
}

func routeMatches(pattern, segments []string) bool {
	if len(pattern) != len(segments) {
		return false
	}
	for i, want := range pattern {
		if strings.HasPrefix(want, "$") {
			if segments[i] == "" {
				return false
			}
		} else if segments[i] != want {
			return false
		}
	}
	return true
}
