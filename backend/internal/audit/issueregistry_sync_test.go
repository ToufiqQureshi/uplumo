package audit

import (
	"os"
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
