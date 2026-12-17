package cmd

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func initTestGitRepo(t *testing.T) (repo string, runGit func(...string), writeFile func(rel, body string)) {
	t.Helper()
	repo = t.TempDir()
	runGit = func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	writeFile = func(rel, body string) {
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
	return repo, runGit, writeFile
}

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

	flags := diffFlags{diffFile: diffPath}
	r, closeFn, err := flags.open(0, nil)
	if err != nil {
		t.Fatalf("open(--diff-file) error: %v", err)
	}
	defer closeFn()

	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read diff: %v", err)
	}
	if string(raw) != content {
		t.Errorf("got %q, want %q", string(raw), content)
	}
}

func TestDiffFlagsOpen_GitRepo(t *testing.T) {
	repo, runGit, write := initTestGitRepo(t)

	write("mmv1/third_party/terraform/services/compute/tracked.go", "package compute\n")
	write("docs/unrelated.md", "# docs\n")
	runGit("add", ".")
	runGit("commit", "-m", "initial")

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

	trackedFlags := diffFlags{gitFlags: gitFlags{repoDir: repo, baseRef: "main"}}
	r, closeFn, err := trackedFlags.open(0, checkedPathspecs)
	if err != nil {
		t.Fatalf("open(tracked) error: %v", err)
	}
	matches, err := CheckLegacyApiaryDiff(r)
	closeFn()
	if err != nil {
		t.Fatalf("CheckLegacyApiaryDiff(tracked) error: %v", err)
	}
	if len(matches) != 1 || matches[0].File != "mmv1/third_party/terraform/services/compute/tracked.go" {
		t.Fatalf("tracked matches = %+v, want 1 match in tracked.go", matches)
	}

	withUntracked := diffFlags{gitFlags: gitFlags{repoDir: repo, baseRef: "main", includeUntracked: true}}
	r2, closeFn2, err := withUntracked.open(0, checkedPathspecs)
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

func TestGitFlagsLoadChangedFiles(t *testing.T) {
	repo, runGit, write := initTestGitRepo(t)

	write("mmv1/products/foo/Mod.yaml", "name: ModOld\n")
	write("mmv1/products/foo/Del.yaml", "name: Del\n")
	write("mmv1/products/foo/OldName.yaml", "name: Moved\nproperties:\n  - name: a\n  - name: b\n")
	runGit("add", ".")
	runGit("commit", "-m", "initial")

	// Modify, delete, rename+edit, stage-add, and add untracked + out-of-scope files.
	write("mmv1/products/foo/Mod.yaml", "name: ModNew\n")
	runGit("rm", "mmv1/products/foo/Del.yaml")
	runGit("mv", "mmv1/products/foo/OldName.yaml", "mmv1/products/foo/NewName.yaml")
	write("mmv1/products/foo/NewName.yaml", "name: Moved\nproperties:\n  - name: a\n  - name: b\n  - name: c\n")
	write("mmv1/products/foo/Added.yaml", "name: Added\n")
	runGit("add", "mmv1/products/foo/Added.yaml")
	write("mmv1/products/foo/Untracked.yaml", "name: Untracked\n")
	write("docs/ignored.yaml", "name: Ignored\n")

	pathspecs := []string{"mmv1/products/*.yaml"}

	trackedOnly := gitFlags{repoDir: repo, baseRef: "main"}
	got, err := trackedOnly.loadChangedFiles(pathspecs)
	if err != nil {
		t.Fatalf("loadChangedFiles(tracked) error: %v", err)
	}
	wantTracked := []changedFile{
		{
			Path:   "mmv1/products/foo/Added.yaml",
			Before: nil,
			After:  []byte("name: Added\n"),
		},
		{
			Path:   "mmv1/products/foo/Mod.yaml",
			Before: []byte("name: ModOld\n"),
			After:  []byte("name: ModNew\n"),
		},
		{
			Path:   "mmv1/products/foo/NewName.yaml",
			Before: []byte("name: Moved\nproperties:\n  - name: a\n  - name: b\n"),
			After:  []byte("name: Moved\nproperties:\n  - name: a\n  - name: b\n  - name: c\n"),
		},
	}
	if diff := cmp.Diff(wantTracked, got); diff != "" {
		t.Errorf("loadChangedFiles(tracked) mismatch (-want +got):\n%s", diff)
	}

	withUntracked := gitFlags{repoDir: repo, baseRef: "main", includeUntracked: true}
	got2, err := withUntracked.loadChangedFiles(pathspecs)
	if err != nil {
		t.Fatalf("loadChangedFiles(includeUntracked) error: %v", err)
	}
	wantAll := append(wantTracked, changedFile{
		Path:   "mmv1/products/foo/Untracked.yaml",
		Before: nil,
		After:  []byte("name: Untracked\n"),
	})
	if diff := cmp.Diff(wantAll, got2); diff != "" {
		t.Errorf("loadChangedFiles(includeUntracked) mismatch (-want +got):\n%s", diff)
	}
}

func TestGitFlagsResolve_MergeBaseOnDivergedBranch(t *testing.T) {
	repo, runGit, write := initTestGitRepo(t)
	gitOutput := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v failed: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}

	write("mmv1/products/foo/Bar.yaml", "name: Bar\nproperties:\n  - name: mode\n    enum_values:\n      - 'OLD_UNSPECIFIED'\n      - 'ACTIVE'\n")
	write("mmv1/products/foo/Other.yaml", "name: Other\n")
	write("mmv1/third_party/terraform/services/compute/legacy.go", "package compute\nimport \"google.golang.org/api/compute/v1\"\n")
	runGit("add", ".")
	runGit("commit", "-m", "base")
	baseSHA := gitOutput("rev-parse", "HEAD")

	// Branch off base and make an unrelated change.
	runGit("checkout", "-b", "feature")
	write("mmv1/products/foo/Other.yaml", "name: Other\ndescription: updated\n")
	runGit("add", "mmv1/products/foo/Other.yaml")
	runGit("commit", "-m", "feature change")

	// Advance main by removing both OLD_UNSPECIFIED and the legacy Apiary import.
	runGit("checkout", "main")
	write("mmv1/products/foo/Bar.yaml", "name: Bar\nproperties:\n  - name: mode\n    enum_values:\n      - 'ACTIVE'\n")
	write("mmv1/third_party/terraform/services/compute/legacy.go", "package compute\n")
	runGit("add", ".")
	runGit("commit", "-m", "main cleanup")
	mainSHA := gitOutput("rev-parse", "HEAD")
	if mainSHA == baseSHA {
		t.Fatalf("expected main to advance past baseSHA")
	}

	// Switch back to feature (diverged from main).
	runGit("checkout", "feature")

	flags := gitFlags{repoDir: repo, baseRef: "main"}
	_, resolvedBase, err := flags.resolve()
	if err != nil {
		t.Fatalf("resolve error: %v", err)
	}
	if resolvedBase != baseSHA {
		t.Fatalf("resolvedBase = %q, want merge-base %q (main tip is %q)", resolvedBase, baseSHA, mainSHA)
	}

	changed, err := flags.loadChangedFiles([]string{"mmv1/products/*.yaml"})
	if err != nil {
		t.Fatalf("loadChangedFiles error: %v", err)
	}
	if len(changed) != 1 || changed[0].Path != "mmv1/products/foo/Other.yaml" {
		t.Fatalf("loadChangedFiles = %+v, want only mmv1/products/foo/Other.yaml", changed)
	}

	dFlags := diffFlags{gitFlags: flags}
	r, closeFn, err := dFlags.open(0, checkedPathspecs)
	if err != nil {
		t.Fatalf("diffFlags.open error: %v", err)
	}
	matches, err := CheckLegacyApiaryDiff(r)
	closeFn()
	if err != nil {
		t.Fatalf("CheckLegacyApiaryDiff error: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("expected 0 legacy apiary matches on diverged branch, got %+v", matches)
	}
}

func TestGitDiffHardening(t *testing.T) {
	repo, runGit, write := initTestGitRepo(t)
	write("README.md", "ok\n")
	runGit("add", ".")
	runGit("commit", "-m", "init")

	tmp := t.TempDir()
	existing := filepath.Join(tmp, "keep.txt")
	if err := os.WriteFile(existing, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(tmp, "should-not-exist")
	for _, bad := range []string{"--output=" + existing, "--output=" + missing, "no-such-ref"} {
		if _, _, err := (&gitFlags{repoDir: repo, baseRef: bad}).resolve(); err == nil {
			t.Errorf("resolve(%q) = nil, want error", bad)
		}
	}
	if data, err := os.ReadFile(existing); err != nil || string(data) != "keep" {
		t.Errorf("existing file modified: data=%q err=%v", data, err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Errorf("missing file unexpectedly created: err=%v", err)
	}

	outside := filepath.Join(tmp, "secret.md")
	if err := os.WriteFile(outside, []byte("SECRET_URL\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, "sym.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(tmp, "nope"), filepath.Join(repo, "broken.md")); err != nil {
		t.Fatal(err)
	}
	write("real.md", "VISIBLE\n")

	r, closeFn, err := (&diffFlags{gitFlags: gitFlags{repoDir: repo, baseRef: "main", includeUntracked: true}}).open(0, nil)
	if err != nil {
		t.Fatalf("open with symlinks failed: %v", err)
	}
	defer closeFn()
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "SECRET_URL") || !strings.Contains(string(raw), "VISIBLE") {
		t.Errorf("unexpected diff output: %q", raw)
	}

	for _, df := range []string{existing, "-"} {
		dr, closeDR, err := (&diffFlags{diffFile: df}).open(0, nil)
		if err != nil {
			t.Fatalf("open(%q) error: %v", df, err)
		}
		closeDR()
		if lr, ok := dr.(*limitErrReader); !ok || lr.limit != maxDiffBytes || lr.remaining != maxDiffBytes {
			t.Errorf("open(%q) = %#v, want *limitErrReader with limit=%d", df, dr, maxDiffBytes)
		}
	}
}

func TestLimitErrReader(t *testing.T) {
	t.Run("at limit", func(t *testing.T) {
		payload := "0123456789abcdef"
		got, err := io.ReadAll(newLimitErrReader(strings.NewReader(payload), int64(len(payload)), "diff"))
		if err != nil {
			t.Fatalf("ReadAll at exact limit failed: %v", err)
		}
		if string(got) != payload {
			t.Errorf("got %q, want %q", string(got), payload)
		}

		// Also verify chunked reads at exact limit terminate cleanly with EOF.
		r := newLimitErrReader(strings.NewReader(payload), int64(len(payload)), "diff")
		var chunked bytes.Buffer
		buf := make([]byte, 5)
		for {
			n, rerr := r.Read(buf)
			chunked.Write(buf[:n])
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				t.Fatalf("chunked Read at exact limit failed: %v", rerr)
			}
		}
		if chunked.String() != payload {
			t.Errorf("chunked got %q, want %q", chunked.String(), payload)
		}
	})

	t.Run("over limit by one byte", func(t *testing.T) {
		r := newLimitErrReader(strings.NewReader("0123456789abcdefX"), 16, "diff")
		_, err := io.ReadAll(r)
		if err == nil || !strings.Contains(err.Error(), "diff exceeds maximum size of 16 bytes") {
			t.Fatalf("ReadAll over limit = %v, want diff size limit error", err)
		}
		// Subsequent Read must continue returning the error rather than io.EOF.
		var b [1]byte
		if _, err2 := r.Read(b[:]); err2 == nil || !strings.Contains(err2.Error(), "diff exceeds maximum size of 16 bytes") {
			t.Fatalf("second Read after overflow = %v, want diff size limit error", err2)
		}
	})

	t.Run("zero limit", func(t *testing.T) {
		got, err := io.ReadAll(newLimitErrReader(strings.NewReader(""), 0, "diff"))
		if err != nil || len(got) != 0 {
			t.Fatalf("empty stream with limit 0: got %q, err=%v", got, err)
		}
		_, err = io.ReadAll(newLimitErrReader(strings.NewReader("x"), 0, "diff"))
		if err == nil || !strings.Contains(err.Error(), "diff exceeds maximum size of 0 bytes") {
			t.Fatalf("1-byte stream with limit 0 = %v, want size limit error", err)
		}
	})

	t.Run("propagates through CheckLegacyApiaryDiff", func(t *testing.T) {
		diff := "diff --git a/x.go b/x.go\n+++ b/x.go\n@@ -0,0 +1,1 @@\n+import \"google.golang.org/api/compute/v1\"\n"
		matches, err := CheckLegacyApiaryDiff(newLimitErrReader(strings.NewReader(diff), int64(len(diff)), "diff"))
		if err != nil {
			t.Fatalf("CheckLegacyApiaryDiff at exact limit error: %v", err)
		}
		if len(matches) != 1 {
			t.Fatalf("got %d matches, want 1", len(matches))
		}

		_, err = CheckLegacyApiaryDiff(newLimitErrReader(strings.NewReader(diff+"\n"), int64(len(diff)), "diff"))
		if err == nil || !strings.Contains(err.Error(), "diff exceeds maximum size") {
			t.Fatalf("CheckLegacyApiaryDiff over limit = %v, want size limit error", err)
		}
	})
}

func TestReadRegularFile(t *testing.T) {
	tmp := t.TempDir()
	exact := filepath.Join(tmp, "exact.txt")
	if err := os.WriteFile(exact, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, ok, err := readRegularFile(exact, 10)
	if err != nil || !ok || string(raw) != "0123456789" {
		t.Fatalf("readRegularFile(exact, 10) = (%q, %v, %v), want (\"0123456789\", true, nil)", raw, ok, err)
	}
	if _, ok, err := readRegularFile(exact, 9); err == nil || ok || !strings.Contains(err.Error(), "exceeds maximum size of 9 bytes") {
		t.Fatalf("readRegularFile(exact, 9) = (_, %v, %v), want size limit error", ok, err)
	}

	sym := filepath.Join(tmp, "sym.txt")
	if err := os.Symlink(exact, sym); err != nil {
		t.Fatal(err)
	}
	if raw, ok, err := readRegularFile(sym, 100); err != nil || ok || raw != nil {
		t.Fatalf("readRegularFile(sym) = (%q, %v, %v), want (nil, false, nil)", raw, ok, err)
	}

	broken := filepath.Join(tmp, "broken.txt")
	if err := os.Symlink(filepath.Join(tmp, "missing"), broken); err != nil {
		t.Fatal(err)
	}
	if raw, ok, err := readRegularFile(broken, 100); err != nil || ok || raw != nil {
		t.Fatalf("readRegularFile(broken) = (%q, %v, %v), want (nil, false, nil)", raw, ok, err)
	}

	subdir := filepath.Join(tmp, "dir")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatal(err)
	}
	if raw, ok, err := readRegularFile(subdir, 100); err != nil || ok || raw != nil {
		t.Fatalf("readRegularFile(dir) = (%q, %v, %v), want (nil, false, nil)", raw, ok, err)
	}

	if _, ok, err := readRegularFile(filepath.Join(tmp, "nope"), 100); err == nil || ok {
		t.Fatalf("readRegularFile(missing) = (_, %v, %v), want error", ok, err)
	}
}

func TestOversizedFilesFailClosed(t *testing.T) {
	makeSparseOversized := func(t *testing.T, fullPath string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(fullPath)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(fullPath, maxFileBytes+1); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("diffFlags.open untracked", func(t *testing.T) {
		repo, runGit, write := initTestGitRepo(t)
		write("README.md", "ok\n")
		runGit("add", ".")
		runGit("commit", "-m", "init")

		makeSparseOversized(t, filepath.Join(repo, "mmv1/third_party/terraform/services/compute/big.go"))
		_, closeFn, err := (&diffFlags{gitFlags: gitFlags{repoDir: repo, baseRef: "main", includeUntracked: true}}).open(0, checkedPathspecs)
		if closeFn != nil {
			closeFn()
		}
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum size") {
			t.Fatalf("open() with >10MiB untracked file = %v, want size limit error", err)
		}
	})

	t.Run("loadChangedFiles tracked modified", func(t *testing.T) {
		repo, runGit, write := initTestGitRepo(t)
		write("mmv1/products/foo/Mod.yaml", "a\n")
		runGit("add", ".")
		runGit("commit", "-m", "init")

		if err := os.Truncate(filepath.Join(repo, "mmv1/products/foo/Mod.yaml"), maxFileBytes+1); err != nil {
			t.Fatal(err)
		}
		_, err := (&gitFlags{repoDir: repo, baseRef: "main"}).loadChangedFiles([]string{"mmv1/products/*.yaml"})
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum size") {
			t.Fatalf("loadChangedFiles() with >10MiB tracked modified file = %v, want size limit error", err)
		}
	})

	t.Run("loadChangedFiles tracked added", func(t *testing.T) {
		repo, runGit, write := initTestGitRepo(t)
		write("mmv1/products/foo/Base.yaml", "a\n")
		runGit("add", ".")
		runGit("commit", "-m", "init")

		write("mmv1/products/foo/Added.yaml", "a\n")
		runGit("add", "mmv1/products/foo/Added.yaml")
		if err := os.Truncate(filepath.Join(repo, "mmv1/products/foo/Added.yaml"), maxFileBytes+1); err != nil {
			t.Fatal(err)
		}
		_, err := (&gitFlags{repoDir: repo, baseRef: "main"}).loadChangedFiles([]string{"mmv1/products/*.yaml"})
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum size") {
			t.Fatalf("loadChangedFiles() with >10MiB tracked added file = %v, want size limit error", err)
		}
	})

	t.Run("loadChangedFiles untracked", func(t *testing.T) {
		repo, runGit, write := initTestGitRepo(t)
		write("mmv1/products/foo/Base.yaml", "a\n")
		runGit("add", ".")
		runGit("commit", "-m", "init")

		makeSparseOversized(t, filepath.Join(repo, "mmv1/products/foo/UntrackedBig.yaml"))
		_, err := (&gitFlags{repoDir: repo, baseRef: "main", includeUntracked: true}).loadChangedFiles([]string{"mmv1/products/*.yaml"})
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum size") {
			t.Fatalf("loadChangedFiles() with >10MiB untracked file = %v, want size limit error", err)
		}
	})
}

func TestLoadChangedFiles_SkipsSymlinks(t *testing.T) {
	repo, runGit, write := initTestGitRepo(t)
	outsideDir := t.TempDir()
	outside1 := filepath.Join(outsideDir, "secret1.yaml")
	outside2 := filepath.Join(outsideDir, "secret2.yaml")
	if err := os.WriteFile(outside1, []byte("SECRET_1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outside2, []byte("SECRET_2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	write("mmv1/products/foo/Base.yaml", "name: Old\n")
	if err := os.Symlink(outside1, filepath.Join(repo, "mmv1/products/foo/ModSym.yaml")); err != nil {
		t.Fatal(err)
	}
	runGit("add", ".")
	runGit("commit", "-m", "init")

	// Tracked regular modification + tracked modified/added/broken symlinks.
	write("mmv1/products/foo/Base.yaml", "name: New\n")
	if err := os.Remove(filepath.Join(repo, "mmv1/products/foo/ModSym.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside2, filepath.Join(repo, "mmv1/products/foo/ModSym.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside2, filepath.Join(repo, "mmv1/products/foo/AddedSym.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outsideDir, "missing1.yaml"), filepath.Join(repo, "mmv1/products/foo/AddedBroken.yaml")); err != nil {
		t.Fatal(err)
	}
	runGit("add", "mmv1/products/foo/AddedSym.yaml", "mmv1/products/foo/AddedBroken.yaml")

	// Untracked valid symlink, untracked broken symlink, and untracked regular file.
	if err := os.Symlink(outside2, filepath.Join(repo, "mmv1/products/foo/UntrackedSym.yaml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outsideDir, "missing2.yaml"), filepath.Join(repo, "mmv1/products/foo/UntrackedBroken.yaml")); err != nil {
		t.Fatal(err)
	}
	write("mmv1/products/foo/UntrackedReal.yaml", "name: UntrackedReal\n")

	pathspecs := []string{"mmv1/products/*.yaml"}

	gotTracked, err := (&gitFlags{repoDir: repo, baseRef: "main"}).loadChangedFiles(pathspecs)
	if err != nil {
		t.Fatalf("loadChangedFiles(tracked) with symlinks failed: %v", err)
	}
	wantTracked := []changedFile{
		{
			Path:   "mmv1/products/foo/Base.yaml",
			Before: []byte("name: Old\n"),
			After:  []byte("name: New\n"),
		},
	}
	if diff := cmp.Diff(wantTracked, gotTracked); diff != "" {
		t.Errorf("loadChangedFiles(tracked) mismatch (-want +got):\n%s", diff)
	}

	gotAll, err := (&gitFlags{repoDir: repo, baseRef: "main", includeUntracked: true}).loadChangedFiles(pathspecs)
	if err != nil {
		t.Fatalf("loadChangedFiles(includeUntracked) with symlinks failed: %v", err)
	}
	wantAll := append(wantTracked, changedFile{
		Path:  "mmv1/products/foo/UntrackedReal.yaml",
		After: []byte("name: UntrackedReal\n"),
	})
	if diff := cmp.Diff(wantAll, gotAll); diff != "" {
		t.Errorf("loadChangedFiles(includeUntracked) mismatch (-want +got):\n%s", diff)
	}
}

func TestAppendUntrackedFileDiff_Quoting(t *testing.T) {
	for _, tc := range []struct {
		rel, wantA, wantB string
		quoted            bool
	}{
		{"docs/normal.md", "a/docs/normal.md", "b/docs/normal.md", false},
		{"foo_test.go\t.md", `"a/foo_test.go\t.md"`, `"b/foo_test.go\t.md"`, true},
		{"y\n+++ /dev/null", `"a/y\n+++ /dev/null"`, `"b/y\n+++ /dev/null"`, true},
		{"del\x7f.md", `"a/del\x7f.md"`, `"b/del\x7f.md"`, true},
		{"esc\x1b[31m.md", `"a/esc\x1b[31m.md"`, `"b/esc\x1b[31m.md"`, true},
	} {
		var buf bytes.Buffer
		appendUntrackedFileDiff(&buf, tc.rel, []byte("x\n"))
		want := "diff --git " + tc.wantA + " " + tc.wantB + "\n--- /dev/null\n+++ " + tc.wantB + "\n@@ -0,0 +1,1 @@\n+x\n"
		got := buf.String()
		if got != want {
			t.Errorf("appendUntrackedFileDiff(%q):\ngot:  %q\nwant: %q", tc.rel, got, want)
		}
		if tc.quoted {
			lines := strings.Split(got, "\n")
			gotB := strings.TrimPrefix(lines[2], "+++ ")
			unquoted, err := strconv.Unquote(gotB)
			if err != nil {
				t.Errorf("strconv.Unquote(%q) error: %v", gotB, err)
			} else if unquoted != "b/"+tc.rel {
				t.Errorf("strconv.Unquote(%q) = %q, want %q", gotB, unquoted, "b/"+tc.rel)
			}
		}
	}
}
