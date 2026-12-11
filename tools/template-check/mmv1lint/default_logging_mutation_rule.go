package mmv1lint

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"strconv"
	"strings"
)

const defaultLoggingMutationRuleName = "default-logging-mutation"

var defaultLoggingMutationRule = Rule{
	Name: defaultLoggingMutationRuleName,
	Pathspecs: []string{
		"mmv1/third_party/terraform/services/*_test.go",
		"mmv1/third_party/terraform/services/*_test.go.tmpl",
		"mmv1/templates/terraform/samples/*.tf.tmpl",
	},
	Check: checkDefaultLoggingMutation,
}

var (
	loggingResourceStartRe = regexp.MustCompile(`\bresource\s+"(google_logging_project_sink|google_logging_project_bucket_config)"\s+"[^"]+"\s*\{`)
	ephemeralProjectRe     = regexp.MustCompile(`\bresource\s+"google_project"\s+"`)
	ephemeralProjectRefRe  = regexp.MustCompile(`\bproject\s*=\s*(?:"\$\{)?\s*google_project(?:_service)?\.`)
	defaultSinkNameRe      = regexp.MustCompile(`^\s*name\s*=\s*"(_Default|_Required)"`)
	defaultBucketIDRe      = regexp.MustCompile(`^\s*bucket_id\s*=\s*"(_Default|_Required)"`)
)

type defaultLoggingMutation struct {
	enclosing    string
	resourceType string
	target       string
	line         int
}

type defaultLoggingMutationKey struct {
	enclosing    string
	resourceType string
	target       string
}

func checkDefaultLoggingMutation(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		isGoTest := isServiceGoTestFile(f.Path)
		isSample := isSampleTfTmpl(f.Path)
		if !isGoTest && !isSample {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		findFn := findDefaultLoggingMutationsInGoTest
		if isSample {
			findFn = findDefaultLoggingMutationsInSample
		}

		afterHits, err := findFn(f.Path, f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterHits) == 0 {
			continue
		}

		var beforeHits []defaultLoggingMutation
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeHits, err = findFn(f.Path, f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		for _, hit := range filterAddedItems(beforeHits, afterHits, f.Before, f.After,
			func(m defaultLoggingMutation) defaultLoggingMutationKey {
				return defaultLoggingMutationKey{
					enclosing:    m.enclosing,
					resourceType: m.resourceType,
					target:       m.target,
				}
			},
			func(m defaultLoggingMutation) int { return m.line },
		) {
			msg := fmt.Sprintf("mutating %q via `%s` without an ephemeral `google_project` modifies the shared test project; isolate it in an ephemeral `google_project`", hit.target, hit.resourceType)
			if hit.resourceType == "google_logging_project_bucket_config" {
				msg = fmt.Sprintf("mutating %q via `%s` without an ephemeral `google_project` modifies the shared test project; use a custom `bucket_id` or an ephemeral `google_project`", hit.target, hit.resourceType)
			}
			findings = append(findings, Finding{
				Rule:    defaultLoggingMutationRuleName,
				File:    f.Path,
				LineNum: hit.line,
				Line:    lineAt(f.After, hit.line),
				Message: msg,
			})
		}
	}
	return findings, nil
}

func isSampleTfTmpl(path string) bool {
	return strings.HasPrefix(path, "mmv1/templates/terraform/samples/") &&
		strings.HasSuffix(path, ".tf.tmpl")
}

func findDefaultLoggingMutationsInSample(_ string, src []byte) ([]defaultLoggingMutation, error) {
	return findDefaultLoggingMutationsInHCL("", string(src), 1, true, false), nil
}

func findDefaultLoggingMutationsInGoTest(path string, src []byte) ([]defaultLoggingMutation, error) {
	parsed, err := parseGoFiles(path, src, 0)
	if err != nil {
		return nil, err
	}

	seenLine := make(map[int]bool)
	var hits []defaultLoggingMutation
	for _, p := range parsed {
		for _, decl := range p.file.Decls {
			enclosing := ""
			if fn, ok := decl.(*ast.FuncDecl); ok {
				enclosing = fn.Name.Name
			}

			type litEntry struct {
				val      string
				baseLine int
				isRaw    bool
			}
			var lits []litEntry
			declHasEphemeralProject := false
			ast.Inspect(decl, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				val, err := strconv.Unquote(lit.Value)
				if err != nil {
					return true
				}
				if hclHasEphemeralProject(val) {
					declHasEphemeralProject = true
				}
				lits = append(lits, litEntry{
					val:      val,
					baseLine: p.fset.Position(lit.Pos()).Line,
					isRaw:    strings.HasPrefix(lit.Value, "`"),
				})
				return true
			})

			for _, lit := range lits {
				for _, m := range findDefaultLoggingMutationsInHCL(enclosing, lit.val, lit.baseLine, lit.isRaw, declHasEphemeralProject) {
					if !seenLine[m.line] {
						seenLine[m.line] = true
						hits = append(hits, m)
					}
				}
			}
		}
	}
	return hits, nil
}

func hclHasEphemeralProject(hcl string) bool {
	for _, line := range strings.Split(hcl, "\n") {
		if ephemeralProjectRe.MatchString(stripHCLComment(line)) {
			return true
		}
	}
	return false
}

func findDefaultLoggingMutationsInHCL(enclosing, hcl string, baseLine int, isRaw, parentHasEphemeralProject bool) []defaultLoggingMutation {
	hasEphemeral := parentHasEphemeralProject || hclHasEphemeralProject(hcl)
	lines := strings.Split(hcl, "\n")

	var hits []defaultLoggingMutation
	inBlock := false
	blockResource := ""
	braceDepth := 0
	blockHasProjectRef := false
	type candidate struct {
		target string
		line   int
	}
	var candidates []candidate

	flushBlock := func() {
		if inBlock && !hasEphemeral && !blockHasProjectRef {
			for _, c := range candidates {
				hits = append(hits, defaultLoggingMutation{
					enclosing:    enclosing,
					resourceType: blockResource,
					target:       c.target,
					line:         c.line,
				})
			}
		}
		inBlock = false
		blockResource = ""
		braceDepth = 0
		blockHasProjectRef = false
		candidates = nil
	}

	for idx, rawLine := range lines {
		code := stripHCLComment(rawLine)
		lineNum := baseLine
		if isRaw {
			lineNum += idx
		}

		if !inBlock {
			m := loggingResourceStartRe.FindStringSubmatchIndex(code)
			if m == nil {
				continue
			}
			inBlock = true
			blockResource = code[m[2]:m[3]]
			braceDepth = 0
			blockHasProjectRef = false
			candidates = nil
			// Start counting braces from the resource header's opening '{'.
			rest := code[m[1]-1:]
			braceDepth += countUnquotedBraces(rest)
			if ephemeralProjectRefRe.MatchString(rest) {
				blockHasProjectRef = true
			}
			if target := matchDefaultLoggingTarget(blockResource, rest); target != "" {
				candidates = append(candidates, candidate{target: target, line: lineNum})
			}
			if braceDepth <= 0 {
				flushBlock()
			}
			continue
		}

		if ephemeralProjectRefRe.MatchString(code) {
			blockHasProjectRef = true
		}
		if target := matchDefaultLoggingTarget(blockResource, code); target != "" {
			candidates = append(candidates, candidate{target: target, line: lineNum})
		}
		braceDepth += countUnquotedBraces(code)
		if braceDepth <= 0 {
			flushBlock()
		}
	}
	flushBlock()
	return hits
}

func matchDefaultLoggingTarget(resourceType, code string) string {
	var re *regexp.Regexp
	switch resourceType {
	case "google_logging_project_sink":
		re = defaultSinkNameRe
	case "google_logging_project_bucket_config":
		re = defaultBucketIDRe
	default:
		return ""
	}
	m := re.FindStringSubmatch(code)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

// countUnquotedBraces returns the net change in '{' minus '}' outside quoted
// strings and Go template '{{ ... }}' tags.
func countUnquotedBraces(s string) int {
	delta := 0
	inQuote := false
	for i := 0; i < len(s); i++ {
		if inQuote {
			if s[i] == '\\' {
				i++
			} else if s[i] == '"' {
				inQuote = false
			}
			continue
		}
		if s[i] == '"' {
			inQuote = true
			continue
		}
		if s[i] == '{' && i+1 < len(s) && s[i+1] == '{' {
			end := strings.Index(s[i+2:], "}}")
			if end >= 0 {
				i += 2 + end + 1
				continue
			}
		}
		switch s[i] {
		case '{':
			delta++
		case '}':
			delta--
		}
	}
	return delta
}
