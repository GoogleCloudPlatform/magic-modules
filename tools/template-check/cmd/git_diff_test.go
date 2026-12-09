package cmd

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppendUntrackedFileDiff(t *testing.T) {
	var buf bytes.Buffer
	appendUntrackedFileDiff(&buf, "mmv1/empty.go", nil)
	if buf.Len() != 0 {
		t.Fatalf("expected empty buffer for empty file, got %q", buf.String())
	}

	appendUntrackedFileDiff(&buf, "mmv1/third_party/terraform/services/compute/x.go", []byte("package compute\nimport \"google.golang.org/api/compute/v1\"\n"))
	got := buf.String()
	want := "diff --git a/mmv1/third_party/terraform/services/compute/x.go b/mmv1/third_party/terraform/services/compute/x.go\n" +
		"--- /dev/null\n" +
		"+++ b/mmv1/third_party/terraform/services/compute/x.go\n" +
		"@@ -0,0 +1,2 @@\n" +
		"+package compute\n" +
		"+import \"google.golang.org/api/compute/v1\"\n"
	if got != want {
		t.Fatalf("appendUntrackedFileDiff mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}

	matches, err := CheckLegacyApiaryDiff(strings.NewReader(got))
	if err != nil {
		t.Fatalf("CheckLegacyApiaryDiff error: %v", err)
	}
	if len(matches) != 1 || matches[0].File != "mmv1/third_party/terraform/services/compute/x.go" {
		t.Fatalf("got %+v, want 1 legacy apiary match", matches)
	}

	// Ensure appending after content without a trailing newline inserts one.
	var noNL bytes.Buffer
	noNL.WriteString("existing line")
	appendUntrackedFileDiff(&noNL, "mmv1/a.go", []byte("line1"))
	if !strings.Contains(noNL.String(), "existing line\ndiff --git a/mmv1/a.go b/mmv1/a.go\n") {
		t.Fatalf("expected newline separator before appended diff, got %q", noNL.String())
	}
}

func TestDiffFlagsOpen_DiffFile(t *testing.T) {
	tmp := t.TempDir()
	diffPath := filepath.Join(tmp, "sample.diff")
	content := "diff --git a/a.go b/a.go\n+++ b/a.go\n@@ -0,0 +1,1 @@\n+import \"google.golang.org/api/compute/v1\"\n"
	if err := os.WriteFile(diffPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write diff file: %v", err)
	}

	flags := diffFlags{diffFile: diffPath, repoDir: tmp}
	r, closeFn, repoDir, err := flags.open(0, nil)
	if err != nil {
		t.Fatalf("open(--diff-file) error: %v", err)
	}
	defer closeFn()

	if repoDir != tmp {
		t.Errorf("repoDir = %q, want %q", repoDir, tmp)
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read diff: %v", err)
	}
	if string(raw) != content {
		t.Errorf("got %q, want %q", string(raw), content)
	}
}

func TestDiffFlagsOpen_GitRepo(t *testing.T) {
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

	write("mmv1/third_party/terraform/services/compute/tracked.go", "package compute\n")
	write("docs/unrelated.md", "# docs\n")
	runGit("add", ".")
	runGit("commit", "-m", "initial")

	// Modify tracked file and add untracked file under checked pathspecs plus an unrelated untracked file.
	write("mmv1/third_party/terraform/services/compute/tracked.go", "package compute\nimport \"google.golang.org/api/compute/v1\"\n")
	write("mmv1/third_party/terraform/services/compute/untracked.go", "package compute\nvar _ = tpgcompute.NewClient(cfg)\n")
	write("docs/untracked.md", "import \"google.golang.org/api/compute/v1\"\n")

	if gotRoot, err := findRepoRoot(filepath.Join(repo, "mmv1")); err != nil {
		t.Fatalf("findRepoRoot error: %v", err)
	} else if gotRoot != repo {
		t.Errorf("findRepoRoot = %q, want %q", gotRoot, repo)
	}

	if gotBase := resolveDefaultBaseRef(repo); gotBase != "main" {
		t.Errorf("resolveDefaultBaseRef = %q, want main", gotBase)
	}

	// Tracked only.
	trackedFlags := diffFlags{repoDir: repo, baseRef: "main"}
	r, closeFn, resolvedDir, err := trackedFlags.open(0, checkedPathspecs)
	if err != nil {
		t.Fatalf("open(tracked) error: %v", err)
	}
	matches, err := CheckLegacyApiaryDiff(r)
	closeFn()
	if err != nil {
		t.Fatalf("CheckLegacyApiaryDiff(tracked) error: %v", err)
	}
	if resolvedDir != repo {
		t.Errorf("resolvedDir = %q, want %q", resolvedDir, repo)
	}
	if len(matches) != 1 || matches[0].File != "mmv1/third_party/terraform/services/compute/tracked.go" {
		t.Fatalf("tracked matches = %+v, want 1 match in tracked.go", matches)
	}

	// Tracked + untracked.
	withUntracked := diffFlags{repoDir: repo, baseRef: "main", includeUntracked: true}
	r2, closeFn2, _, err := withUntracked.open(0, checkedPathspecs)
	if err != nil {
		t.Fatalf("open(includeUntracked) error: %v", err)
	}
	matches2, err := CheckLegacyApiaryDiff(r2)
	closeFn2()
	if err != nil {
		t.Fatalf("CheckLegacyApiaryDiff(includeUntracked) error: %v", err)
	}
	if len(matches2) != 2 {
		t.Fatalf("tracked+untracked matches = %+v, want 2 matches", matches2)
	}
	if matches2[0].File != "mmv1/third_party/terraform/services/compute/tracked.go" ||
		matches2[1].File != "mmv1/third_party/terraform/services/compute/untracked.go" {
		t.Errorf("unexpected matched files: %+v", matches2)
	}
}
