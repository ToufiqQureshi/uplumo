package audit

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The issues screen reads titles and fixes from the frontend registry. An
// issue type the server reports but the frontend lacks shows as a raw key.
func TestEveryIssueTypeHasAFrontendEntry(t *testing.T) {
	var frontend strings.Builder
	for _, path := range []string{
		"../../../frontend/src/shared/audit-issues.ts",
		"../../../frontend/src/shared/audit-technical-issues.ts",
	} {
		body, err := os.ReadFile(path) //nolint:gosec // fixed repo paths in a test
		if err != nil {
			t.Fatal(err)
		}
		frontend.Write(body)
	}
	for it := range issueRegistry {
		if !strings.Contains(frontend.String(), `"`+string(it)+`":`) {
			t.Errorf("issue type %q has no entry in frontend/src/shared/audit-issues.ts", it)
		}
	}
}

// The issues screen filters by owner and the action plan names who fixes each
// issue from frontend/src/shared/audit-issue-owners.ts; the shared reports use
// roleMap. They must agree, or a developer's list and their shared report
// would differ.
func TestIssueOwnersMatchTheFrontend(t *testing.T) {
	body, err := os.ReadFile("../../../frontend/src/shared/audit-issue-owners.ts")
	if err != nil {
		t.Fatal(err)
	}
	frontend := map[string]string{}
	for _, match := range regexp.MustCompile(`(?m)^\s*"([a-z0-9-]+)": \[([^\]]*)\],$`).FindAllStringSubmatch(string(body), -1) {
		frontend[match[1]] = strings.ReplaceAll(match[2], `"`, "")
	}
	if len(frontend) != len(roleMap) {
		t.Errorf("frontend lists %d issue types, roleMap %d", len(frontend), len(roleMap))
	}
	for issueType, roles := range roleMap {
		names := make([]string, len(roles))
		for i, role := range roles {
			names[i] = string(role)
		}
		if got, want := frontend[string(issueType)], strings.Join(names, ", "); got != want {
			t.Errorf("%s owners: frontend %q, roleMap %q", issueType, got, want)
		}
	}
}
