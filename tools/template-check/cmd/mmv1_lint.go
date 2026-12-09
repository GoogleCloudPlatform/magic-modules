package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint"
	"github.com/spf13/cobra"
)

const mmv1LintDesc = "Lint git diffs for MMv1 product YAML, template fragment, and handwritten test conventions."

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
	diffReader, closeDiff, repoDir, err := o.diff.open(3, mmv1lint.Pathspecs)
	if err != nil {
		return err
	}
	defer closeDiff()

	findings, err := mmv1lint.CheckDiff(diffReader, repoDir)
	if err != nil {
		return err
	}

	if len(findings) > 0 {
		for _, f := range findings {
			prefix := ""
			if os.Getenv("GITHUB_ACTIONS") == "true" {
				prefix = "::error::"
			}
			fmt.Fprintf(o.stderr, "%s[%s] %s: %s\n  %s\n", prefix, f.Rule, f.File, f.Message, strings.TrimSpace(f.Line))
		}
		return fmt.Errorf("found %d mmv1-lint violation(s)", len(findings))
	}

	return nil
}
