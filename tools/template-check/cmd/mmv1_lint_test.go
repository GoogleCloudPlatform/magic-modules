package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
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

func TestMmv1Lint_EndToEndGitPathspecs(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "")
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(repo, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	runGit("init", "-b", "main")
	runGit("config", "user.name", "Test User")
	runGit("config", "user.email", "test@example.com")

	write("mmv1/products/direct.yaml", "name: Direct\n")
	write("mmv1/products/foo/Bar.yaml", "name: Bar\n")
	runGit("add", ".")
	runGit("commit", "-m", "initial")

	// Tracked changes in both direct and nested product YAMLs, plus an untracked .yml
	// and an unrelated YAML outside mmv1/products/.
	write("mmv1/products/direct.yaml", "name: Direct\nenum_values:\n  - 'DIRECT_UNSPECIFIED'\n")
	write("mmv1/products/foo/Bar.yaml", "name: Bar\nenum_values:\n  - 'MODE_UNSPECIFIED'\ndescription: |\n  - DOC_UNSPECIFIED\n")
	write("mmv1/products/bar/Baz.yml", "name: Baz\nenum_values: ['STATE_UNSPECIFIED', 'READY']\n")
	write("docs/other.yaml", "enum_values:\n  - 'OTHER_UNSPECIFIED'\n")

	var stdout, stderr bytes.Buffer
	opts := &mmv1LintOptions{
		stdout: &stdout,
		stderr: &stderr,
		diff: diffFlags{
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
		"[unspecified-enum] mmv1/products/direct.yaml:3:",
		"[unspecified-enum] mmv1/products/foo/Bar.yaml:3:",
		"[unspecified-enum] mmv1/products/bar/Baz.yml:2:",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("stderr missing %q;\nfull stderr:\n%s", want, out)
		}
	}
	for _, forbidden := range []string{"DOC_UNSPECIFIED", "OTHER_UNSPECIFIED"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("stderr unexpectedly matched %q;\nfull stderr:\n%s", forbidden, out)
		}
	}
}
