package rules

import "github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint/internal/diff"

// Finding represents a single lint violation on an added line.
type Finding struct {
	Rule    string
	File    string
	Line    string
	Message string
}

// Rule inspects parsed file diffs and returns any findings.
type Rule func(files []diff.FileDiff, repoDir string) []Finding

// All lists every enabled mmv1lint rule group.
var All = []Rule{
	CheckProductYAML,
	CheckGoTests,
	CheckTemplates,
}
