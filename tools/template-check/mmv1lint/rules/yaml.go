package rules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint/internal/diff"
)

var (
	yamlSkipFlagRe          = regexp.MustCompile(`^\s*(skip_vcr|exclude_test)\s*:\s*true\b`)
	yamlUnspecifiedItemRe   = regexp.MustCompile(`^\s*-\s*['"]?[A-Z0-9_]*_UNSPECIFIED['"]?\s*(#.*)?$`)
	yamlUnspecifiedInlineRe = regexp.MustCompile(`^\s*enum_values\s*:.*\b[A-Z0-9_]*_UNSPECIFIED\b`)
)

// CheckProductYAML checks added lines in MMv1 product YAML files.
func CheckProductYAML(files []diff.FileDiff, _ string) []Finding {
	var findings []Finding
	for _, f := range files {
		if !isProductYAMLFile(f.Path) {
			continue
		}
		for _, h := range f.Hunks {
			for i, dl := range h.Lines {
				if !dl.Added {
					continue
				}
				trimmed := strings.TrimSpace(dl.Text)
				if strings.HasPrefix(trimmed, "#") {
					continue
				}
				if m := yamlSkipFlagRe.FindStringSubmatch(dl.Text); m != nil {
					if !hasYAMLComment(h.Lines, i) {
						findings = append(findings, Finding{
							Rule:    "unjustified-skip",
							File:    f.Path,
							Line:    dl.Text,
							Message: fmt.Sprintf("`%s: true` requires an adjacent `#` comment justifying the API/test constraint", m[1]),
						})
					}
				}
				if yamlUnspecifiedItemRe.MatchString(dl.Text) || yamlUnspecifiedInlineRe.MatchString(dl.Text) {
					findings = append(findings, Finding{
						Rule:    "unspecified-enum",
						File:    f.Path,
						Line:    dl.Text,
						Message: "omit `*_UNSPECIFIED` values from `enum_values`",
					})
				}
			}
		}
	}
	return findings
}

func isProductYAMLFile(path string) bool {
	return strings.HasPrefix(path, "mmv1/products/") && (strings.HasSuffix(path, ".yaml") || strings.HasSuffix(path, ".yml"))
}

// hasYAMLComment reports whether lines[idx] has an inline `#` comment or one of
// the two preceding non-blank lines in the hunk is a `#` comment.
func hasYAMLComment(lines []diff.Line, idx int) bool {
	line := lines[idx].Text
	if c := strings.Index(line, "#"); c != -1 && strings.TrimSpace(line[c+1:]) != "" {
		return true
	}
	checked := 0
	for i := idx - 1; i >= 0 && checked < 2; i-- {
		t := strings.TrimSpace(lines[i].Text)
		if t == "" {
			continue
		}
		checked++
		if strings.HasPrefix(t, "#") && strings.TrimSpace(strings.TrimPrefix(t, "#")) != "" {
			return true
		}
	}
	return false
}
