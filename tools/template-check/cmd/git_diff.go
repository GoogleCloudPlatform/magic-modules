package cmd

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
)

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

	return repoDir, baseRef, nil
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
			return os.Stdin, noop, nil
		}
		file, err := os.Open(f.diffFile)
		if err != nil {
			return nil, noop, fmt.Errorf("failed to open diff file %s: %w", f.diffFile, err)
		}
		return file, func() { _ = file.Close() }, nil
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
		raw, err := os.ReadFile(filepath.Join(repoDir, filepath.FromSlash(rel)))
		if err != nil {
			return nil, noop, fmt.Errorf("failed to read untracked file %s: %w", rel, err)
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
	fmt.Fprintf(buf, "diff --git a/%s b/%s\n--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", relPath, relPath, relPath, len(lines))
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

func runGitDiff(repoDir, baseRef string, contextLines int, pathspecs []string) ([]byte, error) {
	args := []string{"diff", fmt.Sprintf("-U%d", contextLines), baseRef, "--"}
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
