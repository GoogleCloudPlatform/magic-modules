package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint"
)

func TestFormatMmv1LintFindings(t *testing.T) {
	findings := []mmv1lint.Finding{
		{
			Rule:    "example-rule",
			File:    "mmv1/products/foo/Bar.yaml",
			LineNum: 42,
			Line:    "    bad_field: true",
			Message: "example message",
		},
		{
			Rule:    "another-rule",
			File:    "mmv1/products/foo/Bar.yaml",
			LineNum: 0,
			Line:    "      - 'VALUE'",
			Message: "missing line number",
		},
	}

	var localBuf bytes.Buffer
	formatMmv1LintFindings(&localBuf, findings, false)
	wantLocal := "[example-rule] mmv1/products/foo/Bar.yaml:42: example message\n" +
		"  bad_field: true\n" +
		"[another-rule] mmv1/products/foo/Bar.yaml: missing line number\n" +
		"  - 'VALUE'\n"
	if localBuf.String() != wantLocal {
		t.Errorf("local output mismatch:\ngot:\n%s\nwant:\n%s", localBuf.String(), wantLocal)
	}

	var ghaBuf bytes.Buffer
	formatMmv1LintFindings(&ghaBuf, findings, true)
	wantGHA := "::error file=mmv1/products/foo/Bar.yaml,line=42::[example-rule] example message\n" +
		"  bad_field: true\n" +
		"::error file=mmv1/products/foo/Bar.yaml::[another-rule] missing line number\n" +
		"  - 'VALUE'\n"
	if ghaBuf.String() != wantGHA {
		t.Errorf("GHA output mismatch:\ngot:\n%s\nwant:\n%s", ghaBuf.String(), wantGHA)
	}
}

func TestMmv1Lint_EndToEnd(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	repo, runGit, write := initTestGitRepo(t)

	write("mmv1/products/direct.yaml", "name: Direct\nproperties:\n  - name: mode\n    enum_values:\n      - 'ACTIVE'\n")
	write("mmv1/products/foo/Bar.yaml", "name: Bar\nproperties:\n  - name: mode\n    enum_values:\n      - 'ACTIVE'\n")
	write("mmv1/products/foo/Legacy.yaml", "name: Legacy\nproperties:\n  - name: mode\n    enum_values:\n      - 'LEGACY_UNSPECIFIED'\n      - 'ACTIVE'\n")
	runGit("add", ".")
	runGit("commit", "-m", "initial")

	// Tracked direct and nested modifications, renamed file with legacy *_UNSPECIFIED,
	// untracked new product YAML, and an unrelated YAML outside mmv1/products/.
	write("mmv1/products/direct.yaml", "name: Direct\nproperties:\n  - name: mode\n    enum_values:\n      - 'DIRECT_UNSPECIFIED'\n      - 'ACTIVE'\n")
	write("mmv1/products/foo/Bar.yaml", "name: Bar\nproperties:\n  - name: mode\n    description: |\n      - DOC_UNSPECIFIED\n    enum_values:\n      - 'MODE_UNSPECIFIED'\n      - 'ACTIVE'\n")
	runGit("mv", "mmv1/products/foo/Legacy.yaml", "mmv1/products/foo/LegacyRenamed.yaml")
	write("mmv1/products/bar/New.yaml", "name: New\nproperties:\n  - name: state\n    enum_values: ['STATE_UNSPECIFIED', 'READY']\n")
	write("docs/other.yaml", "enum_values:\n  - 'OTHER_UNSPECIFIED'\n")

	var stdout, stderr bytes.Buffer
	opts := &mmv1LintOptions{
		stdout: &stdout,
		stderr: &stderr,
		git: gitFlags{
			repoDir:          repo,
			baseRef:          "main",
			includeUntracked: true,
		},
	}

	err := opts.run()
	if err == nil {
		t.Fatalf("expected lint error, got nil")
	}

	out := stderr.String()
	for _, want := range []string{
		"[unspecified-enum] mmv1/products/direct.yaml:5:",
		"[unspecified-enum] mmv1/products/foo/Bar.yaml:7:",
		"[unspecified-enum] mmv1/products/bar/New.yaml:4:",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stderr missing %q;\nfull stderr:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{"LEGACY_UNSPECIFIED", "DOC_UNSPECIFIED", "OTHER_UNSPECIFIED"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("stderr unexpectedly matched %q;\nfull stderr:\n%s", forbidden, out)
		}
	}
}

func TestMmv1Lint_DivergedMainRemovalNotFlagged(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	repo, runGit, write := initTestGitRepo(t)

	write("mmv1/products/foo/Bar.yaml", "name: Bar\nproperties:\n  - name: mode\n    enum_values:\n      - 'OLD_UNSPECIFIED'\n      - 'ACTIVE'\n")
	write("mmv1/products/foo/Other.yaml", "name: Other\n")
	runGit("add", ".")
	runGit("commit", "-m", "base")

	runGit("checkout", "-b", "feature")
	write("mmv1/products/foo/Other.yaml", "name: Other\ndescription: updated\n")
	runGit("add", "mmv1/products/foo/Other.yaml")
	runGit("commit", "-m", "feature change")

	runGit("checkout", "main")
	write("mmv1/products/foo/Bar.yaml", "name: Bar\nproperties:\n  - name: mode\n    enum_values:\n      - 'ACTIVE'\n")
	runGit("add", "mmv1/products/foo/Bar.yaml")
	runGit("commit", "-m", "remove unspecified enum on main")

	runGit("checkout", "feature")

	var stdout, stderr bytes.Buffer
	opts := &mmv1LintOptions{
		stdout: &stdout,
		stderr: &stderr,
		git: gitFlags{
			repoDir: repo,
			baseRef: "main",
		},
	}

	if err := opts.run(); err != nil {
		t.Fatalf("expected no lint violations on diverged branch, got %v\nstderr:\n%s", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("expected empty stderr, got:\n%s", stderr.String())
	}
}
