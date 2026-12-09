package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

const disallowLegacyApiaryDesc = "Check git diff for forbidden legacy Apiary Compute client imports and invocations."

var (
	legacyComputeImportRegex = regexp.MustCompile(`^\+[[:space:]]*(?:import[[:space:]]+)?(?:[a-zA-Z0-9_.]+[[:space:]]+)?"google\.golang\.org/api/compute/`)
	legacyComputeCallRegex   = regexp.MustCompile(`^\+[[:space:]]*.*(?:DEPRECATED_LegacyApiaryClient|tpgcompute\.(?:NewClient|DEPRECATED_LegacyApiaryClient)|compute_tpg\.(?:NewClient|DEPRECATED_LegacyApiaryClient))`)

	checkedPathspecs = []string{
		"mmv1/templates/terraform/**.tmpl",
		"mmv1/third_party/terraform/**.go",
		"mmv1/third_party/terraform/**.go.tmpl",
		"mmv1/third_party/cai2hcl/**.go",
		"mmv1/third_party/tgc*/**.go",
		"mmv1/third_party/tgc*/**.go.tmpl",
	}
)

type DisallowedMatch struct {
	File    string
	Line    string
	Pattern string
}

type disallowLegacyApiaryOptions struct {
	rootOptions *rootOptions
	stdout      io.Writer
	stderr      io.Writer
	diff        diffFlags
}

func newDisallowLegacyApiaryCmd(rootOptions *rootOptions) *cobra.Command {
	o := &disallowLegacyApiaryOptions{
		rootOptions: rootOptions,
		stdout:      os.Stdout,
		stderr:      os.Stderr,
	}

	command := &cobra.Command{
		Use:   "disallow-legacy-apiary",
		Short: disallowLegacyApiaryDesc,
		Long:  disallowLegacyApiaryDesc,
		RunE: func(c *cobra.Command, args []string) error {
			return o.run()
		},
	}

	o.diff.bind(command)

	return command
}

func (o *disallowLegacyApiaryOptions) run() error {
	diffReader, closeDiff, _, err := o.diff.open(0, checkedPathspecs)
	if err != nil {
		return err
	}
	defer closeDiff()

	matches, err := CheckLegacyApiaryDiff(diffReader)
	if err != nil {
		return err
	}

	if len(matches) > 0 {
		if os.Getenv("GITHUB_ACTIONS") == "true" {
			fmt.Fprintln(o.stderr, "::error::New calls or imports of the legacy Apiary Compute client are strictly forbidden:")
		} else {
			fmt.Fprintln(o.stderr, "New calls or imports of the legacy Apiary Compute client are strictly forbidden:")
		}

		for _, m := range matches {
			if m.File != "" {
				fmt.Fprintf(o.stderr, "  %s: %s\n", m.File, strings.TrimSpace(m.Line))
			} else {
				fmt.Fprintf(o.stderr, "  %s\n", strings.TrimSpace(m.Line))
			}
		}

		fmt.Fprintln(o.stderr, "Please use transport_tpg.SendRequest instead. See PR #16847 for details.")
		return fmt.Errorf("found %d forbidden legacy Apiary Compute client reference(s)", len(matches))
	}

	return nil
}

// CheckLegacyApiaryDiff scans a unified diff stream and identifies newly added lines
// that import or call the legacy Apiary Compute client.
func CheckLegacyApiaryDiff(r io.Reader) ([]DisallowedMatch, error) {
	var matches []DisallowedMatch
	var currentFile string

	scanner := bufio.NewScanner(r)
	// Allow scanning lines up to 10MB to handle large diff hunks
	scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)

	for scanner.Scan() {
		line := scanner.Text()

		if strings.HasPrefix(line, "diff --git ") {
			parts := strings.Fields(line)
			if len(parts) >= 4 && strings.HasPrefix(parts[3], "b/") {
				currentFile = strings.TrimPrefix(parts[3], "b/")
			}
			continue
		}

		if strings.HasPrefix(line, "+++ b/") {
			currentFile = strings.TrimPrefix(line, "+++ b/")
			continue
		}

		// Ignore diff headers and non-added lines
		if strings.HasPrefix(line, "+++") || !strings.HasPrefix(line, "+") {
			continue
		}

		if legacyComputeImportRegex.MatchString(line) {
			matches = append(matches, DisallowedMatch{
				File:    currentFile,
				Line:    strings.TrimPrefix(line, "+"),
				Pattern: "legacy compute import",
			})
		} else if legacyComputeCallRegex.MatchString(line) {
			matches = append(matches, DisallowedMatch{
				File:    currentFile,
				Line:    strings.TrimPrefix(line, "+"),
				Pattern: "legacy compute invocation",
			})
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading diff: %w", err)
	}

	return matches, nil
}
