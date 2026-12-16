package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

const (
	maxDiffBytes = 50 << 20
	maxFileBytes = 10 << 20
)

type limitErrReader struct {
	r         io.Reader
	remaining int64
	limit     int64
	label     string
	exceeded  bool
}

func newLimitErrReader(r io.Reader, limit int64, label string) *limitErrReader {
	return &limitErrReader{
		r:         r,
		remaining: limit,
		limit:     limit,
		label:     label,
	}
}

func (l *limitErrReader) exceededErr() error {
	label := l.label
	if label == "" {
		label = "input"
	}
	return fmt.Errorf("%s exceeds maximum size of %d bytes", label, l.limit)
}

func (l *limitErrReader) Read(p []byte) (int, error) {
	if l.exceeded {
		return 0, l.exceededErr()
	}
	if len(p) == 0 {
		return 0, nil
	}
	if l.remaining <= 0 {
		var probe [1]byte
		n, err := l.r.Read(probe[:])
		if n > 0 {
			l.exceeded = true
			return 0, l.exceededErr()
		}
		return 0, err
	}
	if int64(len(p)) > l.remaining {
		p = p[:l.remaining]
	}
	n, err := l.r.Read(p)
	l.remaining -= int64(n)
	return n, err
}

// readRegularFile reads path if it is a regular file (without following
// symlinks) and does not exceed maxBytes. Non-regular entries (symlinks,
// broken symlinks, directories, devices) are skipped with (nil, false, nil).
// Oversized files and I/O errors fail closed.
func readRegularFile(path string, maxBytes int64) ([]byte, bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, false, err
	}
	if !fi.Mode().IsRegular() {
		return nil, false, nil
	}
	if fi.Size() > maxBytes {
		return nil, false, fmt.Errorf("exceeds maximum size of %d bytes (%d bytes)", maxBytes, fi.Size())
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	if ofi, err := f.Stat(); err != nil {
		return nil, false, err
	} else if !ofi.Mode().IsRegular() {
		return nil, false, nil
	} else if ofi.Size() > maxBytes {
		return nil, false, fmt.Errorf("exceeds maximum size of %d bytes (%d bytes)", maxBytes, ofi.Size())
	}
	raw, err := io.ReadAll(newLimitErrReader(f, maxBytes, "file"))
	if err != nil {
		return nil, false, err
	}
	return raw, true, nil
}

type gitFlags struct {
	baseRef          string
	repoDir          string
	includeUntracked bool
}

func (f *gitFlags) bind(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.baseRef, "base-ref", "", "base git ref to diff against (e.g. origin/main)")
	cmd.Flags().StringVar(&f.repoDir, "repo-dir", "", "path to repository root (defaults to git repository root)")
	cmd.Flags().BoolVar(&f.includeUntracked, "include-untracked", false, "also inspect untracked files matching checked pathspecs")
}

func (f *gitFlags) resolve() (repoDir, baseRef string, err error) {
	repoDir = f.repoDir
	if repoDir == "" {
		repoDir, err = findRepoRoot(".")
		if err != nil {
			return "", "", err
		}
	}

	baseRef = f.baseRef
	if baseRef == "" || baseRef == "origin/" {
		baseRef = resolveDefaultBaseRef(repoDir)
	}
	if strings.HasPrefix(baseRef, "-") {
		return "", "", fmt.Errorf("invalid base ref %q", baseRef)
	}
	cmd := exec.Command("git", "rev-parse", "--verify", "--end-of-options", baseRef+"^{commit}")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("invalid base ref %q: %w", baseRef, err)
	}

	return repoDir, mergeBase(repoDir, strings.TrimSpace(string(out))), nil
}

type diffFlags struct {
	gitFlags
	diffFile string
}

func (f *diffFlags) bind(cmd *cobra.Command) {
	f.gitFlags.bind(cmd)
	cmd.Flags().StringVar(&f.diffFile, "diff-file", "", "optional path to a unified diff file to inspect instead of running git diff")
}

// open returns a unified diff reader and cleanup closer for either --diff-file
// or a git diff against --base-ref (optionally including untracked files).
func (f *diffFlags) open(contextLines int, pathspecs []string) (io.Reader, func(), error) {
	noop := func() {}
	if f.diffFile != "" {
		if f.diffFile == "-" {
			return newLimitErrReader(os.Stdin, maxDiffBytes, "diff"), noop, nil
		}
		file, err := os.Open(f.diffFile)
		if err != nil {
			return nil, noop, fmt.Errorf("failed to open diff file %s: %w", f.diffFile, err)
		}
		return newLimitErrReader(file, maxDiffBytes, "diff"), func() { _ = file.Close() }, nil
	}

	repoDir, baseRef, err := f.resolve()
	if err != nil {
		return nil, noop, err
	}

	diffOutput, err := runGitDiff(repoDir, baseRef, contextLines, pathspecs)
	if err != nil {
		return nil, noop, err
	}

	if !f.includeUntracked {
		return bytes.NewReader(diffOutput), noop, nil
	}

	var buf bytes.Buffer
	buf.Write(diffOutput)
	untracked, err := listUntrackedFiles(repoDir, pathspecs)
	if err != nil {
		return nil, noop, err
	}
	for _, rel := range untracked {
		p := filepath.Join(repoDir, filepath.FromSlash(rel))
		raw, ok, err := readRegularFile(p, maxFileBytes)
		if err != nil {
			return nil, noop, fmt.Errorf("failed to read untracked file %s: %w", rel, err)
		}
		if !ok {
			continue
		}
		appendUntrackedFileDiff(&buf, rel, raw)
	}
	return &buf, noop, nil
}

func appendUntrackedFileDiff(buf *bytes.Buffer, relPath string, content []byte) {
	if len(content) == 0 {
		return
	}
	if buf.Len() > 0 && buf.Bytes()[buf.Len()-1] != '\n' {
		buf.WriteByte('\n')
	}
	lines := strings.Split(strings.TrimSuffix(string(content), "\n"), "\n")
	aPath, bPath := "a/"+relPath, "b/"+relPath
	if strings.IndexFunc(relPath, func(r rune) bool { return r < 0x20 || r == 0x7f || r == '"' || r == '\\' }) >= 0 {
		aPath, bPath = strconv.Quote(aPath), strconv.Quote(bPath)
	}
	fmt.Fprintf(buf, "diff --git %s %s\n--- /dev/null\n+++ %s\n@@ -0,0 +1,%d @@\n", aPath, bPath, bPath, len(lines))
	for _, line := range lines {
		buf.WriteByte('+')
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
}

func findRepoRoot(startDir string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = startDir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to find git repository root: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

func resolveDefaultBaseRef(repoDir string) string {
	candidates := []string{"origin/main", "upstream/main", "main"}
	for _, c := range candidates {
		cmd := exec.Command("git", "rev-parse", "--verify", c)
		cmd.Dir = repoDir
		if err := cmd.Run(); err == nil {
			return c
		}
	}
	return "HEAD~1"
}

func mergeBase(repoDir, baseRef string) string {
	cmd := exec.Command("git", "merge-base", "HEAD", baseRef)
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		return baseRef
	}
	if sha := strings.TrimSpace(string(out)); sha != "" {
		return sha
	}
	return baseRef
}

func runGitDiff(repoDir, baseRef string, contextLines int, pathspecs []string) ([]byte, error) {
	args := []string{"diff", "--no-ext-diff", "--no-textconv", fmt.Sprintf("-U%d", contextLines), baseRef, "--"}
	args = append(args, pathspecs...)

	cmd := exec.Command("git", args...)
	cmd.Dir = repoDir

	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("git diff failed: %s (stderr: %s)", exitErr, string(exitErr.Stderr))
		}
		return nil, fmt.Errorf("git diff failed: %w", err)
	}

	return out, nil
}

func listUntrackedFiles(repoDir string, pathspecs []string) ([]string, error) {
	args := []string{"ls-files", "-z", "--others", "--exclude-standard", "--"}
	args = append(args, pathspecs...)

	cmd := exec.Command("git", args...)
	cmd.Dir = repoDir

	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("git ls-files failed: %s (stderr: %s)", exitErr, string(exitErr.Stderr))
		}
		return nil, fmt.Errorf("git ls-files failed: %w", err)
	}

	var files []string
	for _, entry := range bytes.Split(out, []byte{0}) {
		if len(entry) > 0 {
			files = append(files, string(entry))
		}
	}
	return files, nil
}

type changedFile struct {
	Path   string
	Before []byte
	After  []byte
}

type changedEntry struct {
	oldPath string // empty for newly added files
	newPath string
}

// loadChangedFiles returns before/after contents for tracked modified, added,
// copied, or renamed files matching pathspecs, plus untracked files when
// includeUntracked is set. Deleted files are excluded.
func (f *gitFlags) loadChangedFiles(pathspecs []string) ([]changedFile, error) {
	repoDir, baseRef, err := f.resolve()
	if err != nil {
		return nil, err
	}

	entries, err := listChangedFileEntries(repoDir, baseRef, pathspecs)
	if err != nil {
		return nil, err
	}

	files := make([]changedFile, 0, len(entries))
	for _, e := range entries {
		after, ok, err := readRegularFile(filepath.Join(repoDir, filepath.FromSlash(e.newPath)), maxFileBytes)
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", e.newPath, err)
		}
		if !ok {
			continue
		}
		var before []byte
		if e.oldPath != "" {
			before, err = readGitFile(repoDir, baseRef, e.oldPath)
			if err != nil {
				return nil, err
			}
		}
		files = append(files, changedFile{
			Path:   e.newPath,
			Before: before,
			After:  after,
		})
	}

	if !f.includeUntracked {
		return files, nil
	}

	untracked, err := listUntrackedFiles(repoDir, pathspecs)
	if err != nil {
		return nil, err
	}
	for _, rel := range untracked {
		after, ok, err := readRegularFile(filepath.Join(repoDir, filepath.FromSlash(rel)), maxFileBytes)
		if err != nil {
			return nil, fmt.Errorf("failed to read untracked file %s: %w", rel, err)
		}
		if !ok {
			continue
		}
		files = append(files, changedFile{
			Path:  rel,
			After: after,
		})
	}

	return files, nil
}

func listChangedFileEntries(repoDir, baseRef string, pathspecs []string) ([]changedEntry, error) {
	args := []string{"diff", "--name-status", "--diff-filter=AMCR", "-z", "-M", baseRef, "--"}
	args = append(args, pathspecs...)

	cmd := exec.Command("git", args...)
	cmd.Dir = repoDir

	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("git diff --name-status failed: %s (stderr: %s)", exitErr, string(exitErr.Stderr))
		}
		return nil, fmt.Errorf("git diff --name-status failed: %w", err)
	}

	tokens := bytes.Split(out, []byte{0})
	var entries []changedEntry
	for i := 0; i < len(tokens); {
		status := string(tokens[i])
		if status == "" {
			break
		}
		i++
		switch status[0] {
		case 'A', 'M':
			if i >= len(tokens) {
				return nil, fmt.Errorf("unexpected git diff --name-status output for status %q", status)
			}
			path := string(tokens[i])
			i++
			oldPath := ""
			if status[0] == 'M' {
				oldPath = path
			}
			entries = append(entries, changedEntry{oldPath: oldPath, newPath: path})
		case 'R', 'C':
			if i+1 >= len(tokens) {
				return nil, fmt.Errorf("unexpected git diff --name-status output for status %q", status)
			}
			oldPath := string(tokens[i])
			newPath := string(tokens[i+1])
			i += 2
			entries = append(entries, changedEntry{oldPath: oldPath, newPath: newPath})
		default:
			return nil, fmt.Errorf("unexpected git diff status %q", status)
		}
	}
	return entries, nil
}

func readGitFile(repoDir, ref, relPath string) ([]byte, error) {
	cmd := exec.Command("git", "show", ref+":"+relPath)
	cmd.Dir = repoDir

	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("git show %s:%s failed: %s (stderr: %s)", ref, relPath, exitErr, string(exitErr.Stderr))
		}
		return nil, fmt.Errorf("git show %s:%s failed: %w", ref, relPath, err)
	}
	return out, nil
}
