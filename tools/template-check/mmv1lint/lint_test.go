package mmv1lint

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
)

func TestCollectPathspecs_DeduplicatesInOrder(t *testing.T) {
	rules := []Rule{
		{Name: "r1", Pathspecs: []string{"mmv1/products/*.yaml", "mmv1/products/*.yml"}},
		{Name: "r2", Pathspecs: []string{"mmv1/products/*.yaml", "mmv1/templates/terraform/*.tmpl"}},
	}
	got := collectPathspecs(rules)
	want := []string{
		"mmv1/products/*.yaml",
		"mmv1/products/*.yml",
		"mmv1/templates/terraform/*.tmpl",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("collectPathspecs mismatch (-want +got):\n%s", diff)
	}
}

func TestRunRules(t *testing.T) {
	raw := `diff --git a/mmv1/products/foo/Bar.yaml b/mmv1/products/foo/Bar.yaml
+++ b/mmv1/products/foo/Bar.yaml
@@ -1,1 +1,2 @@
 name: Bar
+bad: true
`
	files, err := ParseUnifiedDiff(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("ParseUnifiedDiff error: %v", err)
	}

	repoFS := fstest.MapFS{
		"mmv1/products/foo/Bar.yaml": {Data: []byte("name: Bar\nbad: true\n")},
	}
	dummy := Rule{
		Name: "dummy",
		Check: func(files []FileDiff, fsys fs.FS) []Finding {
			var out []Finding
			for _, f := range files {
				if _, err := fs.ReadFile(fsys, f.Path); err != nil {
					t.Errorf("expected %s to exist in repoFS: %v", f.Path, err)
				}
				for _, h := range f.Hunks {
					for _, l := range h.Lines {
						if l.Added {
							out = append(out, Finding{
								Rule:    "dummy",
								File:    f.Path,
								LineNum: l.Number,
								Line:    l.Text,
								Message: "bad line",
							})
						}
					}
				}
			}
			return out
		},
	}

	got := runRules([]Rule{dummy}, files, repoFS)
	want := []Finding{
		{
			Rule:    "dummy",
			File:    "mmv1/products/foo/Bar.yaml",
			LineNum: 2,
			Line:    "bad: true",
			Message: "bad line",
		},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("runRules mismatch (-want +got):\n%s", diff)
	}
}

func TestCheckDiff_EmptyInput(t *testing.T) {
	findings, err := CheckDiff(strings.NewReader(""), nil)
	if err != nil {
		t.Fatalf("CheckDiff error: %v", err)
	}
	if len(findings) != 0 {
		t.Fatalf("expected 0 findings, got %+v", findings)
	}
}

func assertRuleFindings(t *testing.T, rule Rule, rawDiff string, repoFS fs.FS, wantRules []string) []Finding {
	t.Helper()
	files, err := ParseUnifiedDiff(strings.NewReader(rawDiff))
	if err != nil {
		t.Fatalf("ParseUnifiedDiff error: %v", err)
	}
	got := rule.Check(files, repoFS)
	if len(got) != len(wantRules) {
		t.Fatalf("got %d findings (%+v), want %d (%v)", len(got), got, len(wantRules), wantRules)
	}
	for i, want := range wantRules {
		if got[i].Rule != want {
			t.Errorf("finding[%d].Rule = %q, want %q (%+v)", i, got[i].Rule, want, got[i])
		}
	}
	return got
}
