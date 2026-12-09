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

type diffFlags struct {
	baseRef          string
	repoDir          string
	diffFile         string
	includeUntracked bool
}

func (f *diffFlags) bind(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.baseRef, "base-ref", "", "base git ref to diff against (e.g. origin/main)")
	cmd.Flags().StringVar(&f.repoDir, "repo-dir", "", "path to repository root (defaults to git repository root)")
	cmd.Flags().StringVar(&f.diffFile, "diff-file", "", "optional path to a unified diff file to inspect instead of running git diff")
	cmd.Flags().BoolVar(&f.includeUntracked, "include-untracked", false, "also inspect untracked files matching checked pathspecs")
}

// open returns a unified diff reader, a cleanup closer, the resolved repoDir
// (may be empty when reading from --diff-file without --repo-dir), and any error.
func (f *diffFlags) open(contextLines int, pathspecs []string) (io.Reader, func(), string, error) {
	noop := func() {}
	if f.diffFile != "" {
		if f.diffFile == "-" {
			return os.Stdin, noop, f.repoDir, nil
		}
		file, err := os.Open(f.diffFile)
		if err != nil {
			return nil, noop, "", fmt.Errorf("failed to open diff file %s: %w", f.diffFile, err)
		}
		return file, func() { _ = file.Close() }, f.repoDir, nil
	}

	repoDir := f.repoDir
	if repoDir == "" {
		var err error
		repoDir, err = findRepoRoot(".")
		if err != nil {
			return nil, noop, "", err
		}
	}

	baseRef := f.baseRef
	if baseRef == "" || baseRef == "origin/" {
		var err error
		baseRef, err = resolveDefaultBaseRef(repoDir)
		if err != nil {
			return nil, noop, "", err
		}
	}

	diffOutput, err := runGitDiff(repoDir, baseRef, contextLines, pathspecs)
	if err != nil {
		return nil, noop, "", err
	}

	if !f.includeUntracked {
		return bytes.NewReader(diffOutput), noop, repoDir, nil
	}

	var buf bytes.Buffer
	buf.Write(diffOutput)
	untracked, err := listUntrackedFiles(repoDir, pathspecs)
	if err != nil {
		return nil, noop, "", err
	}
	for _, rel := range untracked {
		raw, err := os.ReadFile(filepath.Join(repoDir, rel))
		if err != nil {
			continue
		}
		appendUntrackedFileDiff(&buf, rel, raw)
	}
	return &buf, noop, repoDir, nil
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

func resolveDefaultBaseRef(repoDir string) (string, error) {
	candidates := []string{"origin/main", "upstream/main", "main"}
	for _, c := range candidates {
		cmd := exec.Command("git", "rev-parse", "--verify", c)
		cmd.Dir = repoDir
		if err := cmd.Run(); err == nil {
			return c, nil
		}
	}
	return "HEAD~1", nil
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
	args := []string{"ls-files", "--others", "--exclude-standard", "--"}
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
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}
