package cmd

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint"
	"github.com/spf13/cobra"
)

const mmv1LintDesc = "Lint git diffs for Magic Modules conventions."

type mmv1LintOptions struct {
	rootOptions *rootOptions
	stdout      io.Writer
	stderr      io.Writer
	diff        diffFlags
}

func newMmv1LintCmd(rootOptions *rootOptions) *cobra.Command {
	o := &mmv1LintOptions{
		rootOptions: rootOptions,
		stdout:      os.Stdout,
		stderr:      os.Stderr,
	}

	command := &cobra.Command{
		Use:   "mmv1-lint",
		Short: mmv1LintDesc,
		Long:  mmv1LintDesc,
		RunE: func(c *cobra.Command, args []string) error {
			return o.run()
		},
	}

	o.diff.bind(command)

	return command
}

func (o *mmv1LintOptions) run() error {
	pathspecs := mmv1lint.Pathspecs()
	if len(pathspecs) == 0 {
		return nil
	}

	diffReader, closeDiff, repoDir, err := o.diff.open(3, pathspecs)
	if err != nil {
		return err
	}
	defer closeDiff()

	var repoFS fs.FS
	if repoDir != "" {
		repoFS = os.DirFS(repoDir)
	}

	findings, err := mmv1lint.CheckDiff(diffReader, repoFS)
	if err != nil {
		return err
	}

	if len(findings) > 0 {
		formatMmv1LintFindings(o.stderr, findings, os.Getenv("GITHUB_ACTIONS") == "true")
		return fmt.Errorf("found %d mmv1-lint violation(s)", len(findings))
	}

	return nil
}

func formatMmv1LintFindings(w io.Writer, findings []mmv1lint.Finding, githubActions bool) {
	for _, f := range findings {
		trimmed := strings.TrimSpace(f.Line)
		if githubActions {
			if f.LineNum > 0 {
				fmt.Fprintf(w, "::error file=%s,line=%d::[%s] %s\n  %s\n", f.File, f.LineNum, f.Rule, f.Message, trimmed)
			} else {
				fmt.Fprintf(w, "::error file=%s::[%s] %s\n  %s\n", f.File, f.Rule, f.Message, trimmed)
			}
			continue
		}

		loc := f.File
		if f.LineNum > 0 {
			loc = fmt.Sprintf("%s:%d", f.File, f.LineNum)
		}
		fmt.Fprintf(w, "[%s] %s: %s\n  %s\n", f.Rule, loc, f.Message, trimmed)
	}
}
