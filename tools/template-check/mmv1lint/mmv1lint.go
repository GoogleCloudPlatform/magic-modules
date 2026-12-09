package mmv1lint

import (
	"io"

	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint/internal/diff"
	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint/rules"
)

// Pathspecs lists the repository paths inspected by mmv1-lint.
var Pathspecs = []string{
	"mmv1/products/**/*.yaml",
	"mmv1/products/**/*.yml",
	"mmv1/templates/terraform/**/*.tmpl",
	"mmv1/third_party/terraform/**/*_test.go",
	"mmv1/third_party/terraform/**/*_test.go.tmpl",
}

// Finding represents a single lint violation on an added line.
type Finding = rules.Finding

// CheckDiff parses a unified diff stream (recommended -U3) and runs all lint rules.
// If repoDir is non-empty, rules may read modified files from disk for full-function context.
func CheckDiff(r io.Reader, repoDir string) ([]Finding, error) {
	files, err := diff.ParseUnifiedDiff(r)
	if err != nil {
		return nil, err
	}
	var findings []Finding
	for _, rule := range rules.All {
		findings = append(findings, rule(files, repoDir)...)
	}
	return findings, nil
}
