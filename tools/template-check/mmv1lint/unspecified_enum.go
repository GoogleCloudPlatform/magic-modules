package mmv1lint

import (
	"io/fs"
	"regexp"
	"strings"
)

const unspecifiedEnumRuleName = "unspecified-enum"

var (
	yamlEnumValuesKeyRe     = regexp.MustCompile(`^[ \t]*enum_values[ \t]*:[ \t]*(?:#.*)?$`)
	yamlUnspecifiedItemRe   = regexp.MustCompile(`^[ \t]*-[ \t]*['"]?[A-Z0-9_]+_UNSPECIFIED['"]?[ \t]*(?:#.*)?$`)
	yamlUnspecifiedInlineRe = regexp.MustCompile(`^[ \t]*enum_values[ \t]*:.*\b[A-Z0-9_]+_UNSPECIFIED\b`)
)

var unspecifiedEnumRule = Rule{
	Name: unspecifiedEnumRuleName,
	Pathspecs: []string{
		"mmv1/products/*.yaml",
		"mmv1/products/*.yml",
	},
	Check: checkUnspecifiedEnum,
}

func checkUnspecifiedEnum(files []FileDiff, repoFS fs.FS) []Finding {
	var findings []Finding
	for _, f := range files {
		if !isProductYAMLFile(f.Path) {
			continue
		}
		fileLines, hasFile := readFileLines(repoFS, f.Path)

		for _, h := range f.Hunks {
			var hunkLines []string
			for i, dl := range h.Lines {
				if !dl.Added {
					continue
				}
				trimmed := strings.TrimSpace(dl.Text)
				if strings.HasPrefix(trimmed, "#") {
					continue
				}

				if yamlUnspecifiedInlineRe.MatchString(stripYAMLComment(dl.Text)) {
					findings = append(findings, Finding{
						Rule:    unspecifiedEnumRuleName,
						File:    f.Path,
						LineNum: dl.Number,
						Line:    dl.Text,
						Message: "omit `*_UNSPECIFIED` values from `enum_values`",
					})
					continue
				}

				if !yamlUnspecifiedItemRe.MatchString(dl.Text) {
					continue
				}

				lines := fileLines
				idx := dl.Number - 1
				fullFile := hasFile
				if !hasFile || idx < 0 || idx >= len(fileLines) {
					if hunkLines == nil {
						hunkLines = hunkLineTexts(h)
					}
					lines = hunkLines
					idx = i
					fullFile = false
				}

				if isUnderEnumValues(lines, idx, fullFile) {
					findings = append(findings, Finding{
						Rule:    unspecifiedEnumRuleName,
						File:    f.Path,
						LineNum: dl.Number,
						Line:    dl.Text,
						Message: "omit `*_UNSPECIFIED` values from `enum_values`",
					})
				}
			}
		}
	}
	return findings
}

// isUnderEnumValues walks backward from list item lines[idx] using YAML indentation
// to verify that the enclosing key is `enum_values:`.
func isUnderEnumValues(lines []string, idx int, fullFile bool) bool {
	if idx < 0 || idx >= len(lines) {
		return false
	}
	itemIndent := leadingIndent(lines[idx])

	for i := idx - 1; i >= 0; i-- {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		indent := leadingIndent(lines[i])
		if indent < itemIndent {
			return yamlEnumValuesKeyRe.MatchString(lines[i])
		}
		if indent == itemIndent {
			if strings.HasPrefix(trimmed, "- ") || trimmed == "-" {
				continue
			}
			return yamlEnumValuesKeyRe.MatchString(lines[i])
		}
	}

	// If reading only a partial diff hunk and every preceding visible line was a
	// sibling list item, assume enum_values so truncated hunks still catch additions.
	return !fullFile
}

func stripYAMLComment(line string) string {
	inSingle := false
	inDouble := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inSingle {
			if c == '\'' {
				if i+1 < len(line) && line[i+1] == '\'' {
					i++
					continue
				}
				inSingle = false
			}
			continue
		}
		if inDouble {
			if c == '\\' {
				i++
				continue
			}
			if c == '"' {
				inDouble = false
			}
			continue
		}
		switch c {
		case '\'':
			inSingle = true
		case '"':
			inDouble = true
		case '#':
			if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
				return line[:i]
			}
		}
	}
	return line
}
