package rules

import (
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint/internal/diff"
)

func assertRules(t *testing.T, rule Rule, rawDiff string, wantRules []string) {
	t.Helper()
	files, err := diff.ParseUnifiedDiff(strings.NewReader(rawDiff))
	if err != nil {
		t.Fatalf("ParseUnifiedDiff error: %v", err)
	}
	got := rule(files, "")
	if len(got) != len(wantRules) {
		t.Fatalf("got %d findings (%+v), want %d (%v)", len(got), got, len(wantRules), wantRules)
	}
	for i, want := range wantRules {
		if got[i].Rule != want {
			t.Errorf("finding[%d].Rule = %q, want %q (%+v)", i, got[i].Rule, want, got[i])
		}
	}
}
