package mmv1lint

import (
	"io"
	"io/fs"
)

// Finding represents a single lint violation on an added line.
type Finding struct {
	Rule    string
	File    string
	LineNum int // 1-based line number in the post-change file (0 if unknown)
	Line    string
	Message string
}

// Rule defines an independent lint check and the git pathspecs it inspects.
type Rule struct {
	Name      string
	Pathspecs []string
	Check     func(files []FileDiff, repoFS fs.FS) []Finding
}

// allRules lists every enabled mmv1-lint rule.
var allRules = []Rule{}

// Pathspecs returns the deduplicated git pathspecs required by all registered rules.
func Pathspecs() []string {
	return collectPathspecs(allRules)
}

func collectPathspecs(rules []Rule) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, r := range rules {
		for _, p := range r.Pathspecs {
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	return out
}

// CheckDiff parses a unified diff stream (recommended -U3) and runs all registered rules.
// If repoFS is non-nil, rules may read post-change repository files for full-file context.
func CheckDiff(r io.Reader, repoFS fs.FS) ([]Finding, error) {
	files, err := ParseUnifiedDiff(r)
	if err != nil {
		return nil, err
	}
	return CheckParsedDiff(files, repoFS), nil
}

// CheckParsedDiff runs all registered rules against pre-parsed file diffs.
func CheckParsedDiff(files []FileDiff, repoFS fs.FS) []Finding {
	return runRules(allRules, files, repoFS)
}

func runRules(rules []Rule, files []FileDiff, repoFS fs.FS) []Finding {
	var findings []Finding
	for _, rule := range rules {
		findings = append(findings, rule.Check(files, repoFS)...)
	}
	return findings
}
