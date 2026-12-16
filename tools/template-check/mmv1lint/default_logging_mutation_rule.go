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
	projectServiceStartRe  = regexp.MustCompile(`\bresource\s+"google_project_service"\s+"([^"]+)"\s*\{`)
	ephemeralProjectRefRe  = regexp.MustCompile(`(?:^|[\s;])project\s*=\s*(?:"\$\{)?\s*(google_project|google_project_service)\.([A-Za-z0-9_-]+)\b`)
	defaultSinkNameRe      = regexp.MustCompile(`(?:^|[\s;])name\s*=\s*"(_Default|_Required)"`)
	defaultBucketIDRe      = regexp.MustCompile(`(?:^|[\s;])bucket_id\s*=\s*"(_Default|_Required)"`)
	heredocStartRe         = regexp.MustCompile(`^<<(-?)([A-Za-z_][A-Za-z0-9_]*)\b`)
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

type numberedLine struct {
	text    string
	lineNum int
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
				msg = fmt.Sprintf("mutating %q via `%s` without an ephemeral `google_project` modifies the shared test project; reference %q directly without managing `%s`, or isolate it in an ephemeral `google_project`", hit.target, hit.resourceType, hit.target, hit.resourceType)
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
	lines := splitNumberedLines(string(src), 1, true)
	cleaned := stripHCLCommentsAndHeredocs(lines)
	nonEphemeralSvcs := findNonEphemeralProjectServices(cleaned)
	return findDefaultLoggingMutationsInCleanedHCL("", cleaned, nonEphemeralSvcs), nil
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

			var snippets [][]numberedLine
			consumed := make(map[ast.Node]bool)
			ast.Inspect(decl, func(n ast.Node) bool {
				if n == nil || consumed[n] {
					return false
				}
				switch x := n.(type) {
				case *ast.BinaryExpr:
					if x.Op == token.ADD {
						if lines := collectConcatStringLines(p.fset, x, consumed); len(lines) > 0 {
							snippets = append(snippets, lines)
							return false
						}
					}
				case *ast.BasicLit:
					if x.Kind == token.STRING {
						if val, err := strconv.Unquote(x.Value); err == nil {
							baseLine := p.fset.Position(x.Pos()).Line
							isRaw := strings.HasPrefix(x.Value, "`")
							snippets = append(snippets, splitNumberedLines(val, baseLine, isRaw))
						}
						return false
					}
				}
				return true
			})

			cleanedSnippets := make([][]numberedLine, len(snippets))
			nonEphemeralSvcs := make(map[string]bool)
			for i, snip := range snippets {
				cleaned := stripHCLCommentsAndHeredocs(snip)
				cleanedSnippets[i] = cleaned
				for lbl, bad := range findNonEphemeralProjectServices(cleaned) {
					if bad {
						nonEphemeralSvcs[lbl] = true
					}
				}
			}

			for _, cleaned := range cleanedSnippets {
				for _, m := range findDefaultLoggingMutationsInCleanedHCL(enclosing, cleaned, nonEphemeralSvcs) {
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

// collectConcatStringLines flattens a '+' expression tree when it contains
// string literals, joining adjacent chunks without inserting synthetic newlines
// so HCL blocks split across string concatenations stay contiguous.
func collectConcatStringLines(fset *token.FileSet, expr *ast.BinaryExpr, consumed map[ast.Node]bool) []numberedLine {
	var parts []ast.Expr
	var walk func(e ast.Expr)
	walk = func(e ast.Expr) {
		if bin, ok := e.(*ast.BinaryExpr); ok && bin.Op == token.ADD {
			walk(bin.X)
			walk(bin.Y)
			return
		}
		parts = append(parts, e)
	}
	walk(expr)

	var combined []numberedLine
	hasString := false
	for _, part := range parts {
		lit, ok := part.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}
		val, err := strconv.Unquote(lit.Value)
		if err != nil {
			continue
		}
		hasString = true
		consumed[lit] = true
		baseLine := fset.Position(lit.Pos()).Line
		isRaw := strings.HasPrefix(lit.Value, "`")
		chunk := splitNumberedLines(val, baseLine, isRaw)
		if len(combined) > 0 && len(chunk) > 0 {
			combined[len(combined)-1].text += chunk[0].text
			combined = append(combined, chunk[1:]...)
		} else {
			combined = append(combined, chunk...)
		}
	}
	if !hasString {
		return nil
	}
	consumed[expr] = true
	return combined
}

func splitNumberedLines(s string, baseLine int, isRaw bool) []numberedLine {
	rawLines := strings.Split(s, "\n")
	out := make([]numberedLine, len(rawLines))
	for i, text := range rawLines {
		ln := baseLine
		if isRaw {
			ln += i
		}
		out[i] = numberedLine{text: text, lineNum: ln}
	}
	return out
}

// stripHCLCommentsAndHeredocs removes HCL line comments (#, //), block comments
// (/* ... */), and heredoc bodies (<<EOF / <<-EOF) while preserving original
// line numbers and ignoring quotes inside Go template {{ ... }} tags.
func stripHCLCommentsAndHeredocs(lines []numberedLine) []numberedLine {
	out := make([]numberedLine, len(lines))
	inBlockComment := false
	heredocDelim := ""
	heredocIndent := false

	for idx, nl := range lines {
		line := strings.TrimRight(nl.text, "\r")
		if heredocDelim != "" {
			candidate := line
			if heredocIndent {
				candidate = strings.TrimLeft(line, " \t")
			}
			if candidate == heredocDelim {
				heredocDelim = ""
				heredocIndent = false
			}
			out[idx] = numberedLine{text: "", lineNum: nl.lineNum}
			continue
		}

		var b strings.Builder
		b.Grow(len(line))
		inQuote := false
		for i := 0; i < len(line); i++ {
			if inBlockComment {
				if line[i] == '*' && i+1 < len(line) && line[i+1] == '/' {
					inBlockComment = false
					i++
				}
				continue
			}

			if line[i] == '{' && i+1 < len(line) && line[i+1] == '{' {
				if end := strings.Index(line[i+2:], "}}"); end >= 0 {
					endIdx := i + 2 + end + 2
					b.WriteString(line[i:endIdx])
					i = endIdx - 1
					continue
				}
			}

			if inQuote {
				b.WriteByte(line[i])
				if line[i] == '\\' && i+1 < len(line) {
					i++
					b.WriteByte(line[i])
				} else if line[i] == '"' {
					inQuote = false
				}
				continue
			}

			if line[i] == '"' {
				inQuote = true
				b.WriteByte(line[i])
				continue
			}
			if line[i] == '#' {
				break
			}
			if line[i] == '/' && i+1 < len(line) {
				if line[i+1] == '/' {
					break
				}
				if line[i+1] == '*' {
					inBlockComment = true
					i++
					continue
				}
			}
			if line[i] == '<' && i+1 < len(line) && line[i+1] == '<' {
				if m := heredocStartRe.FindStringSubmatch(line[i:]); m != nil {
					heredocIndent = m[1] == "-"
					heredocDelim = m[2]
					break
				}
			}
			b.WriteByte(line[i])
		}
		out[idx] = numberedLine{text: b.String(), lineNum: nl.lineNum}
	}
	return out
}

// findNonEphemeralProjectServices returns google_project_service labels defined
// in cleaned whose own project attribute does not reference an ephemeral
// google_project resource (e.g., omitted or set to the shared test project).
func findNonEphemeralProjectServices(cleaned []numberedLine) map[string]bool {
	nonEphemeral := make(map[string]bool)
	inBlock := false
	label := ""
	braceDepth := 0
	usesEphemeralProject := false

	flush := func() {
		if inBlock && !usesEphemeralProject {
			nonEphemeral[label] = true
		}
		inBlock = false
		label = ""
		braceDepth = 0
		usesEphemeralProject = false
	}

	for _, nl := range cleaned {
		code := nl.text
		if !inBlock {
			m := projectServiceStartRe.FindStringSubmatchIndex(code)
			if m == nil {
				continue
			}
			inBlock = true
			label = code[m[2]:m[3]]
			afterOpen := code[m[1]:]
			top, endDepth := topLevelText(afterOpen, 1)
			braceDepth = endDepth
			if hasDirectEphemeralProjectRef(top) {
				usesEphemeralProject = true
			}
			if braceDepth <= 0 {
				flush()
			}
			continue
		}

		top, endDepth := topLevelText(code, braceDepth)
		if hasDirectEphemeralProjectRef(top) {
			usesEphemeralProject = true
		}
		braceDepth = endDepth
		if braceDepth <= 0 {
			flush()
		}
	}
	flush()
	return nonEphemeral
}

func hasDirectEphemeralProjectRef(top string) bool {
	m := ephemeralProjectRefRe.FindStringSubmatch(top)
	return len(m) >= 2 && m[1] == "google_project"
}

func findDefaultLoggingMutationsInCleanedHCL(enclosing string, cleaned []numberedLine, nonEphemeralSvcs map[string]bool) []defaultLoggingMutation {
	var hits []defaultLoggingMutation
	inBlock := false
	blockResource := ""
	braceDepth := 0
	blockIsolated := false
	type candidate struct {
		target string
		line   int
	}
	var candidates []candidate

	flushBlock := func() {
		if inBlock && !blockIsolated {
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
		blockIsolated = false
		candidates = nil
	}

	inspectTopLevel := func(top string, lineNum int) {
		if top == "" {
			return
		}
		if m := ephemeralProjectRefRe.FindStringSubmatch(top); len(m) >= 3 {
			switch m[1] {
			case "google_project":
				blockIsolated = true
			case "google_project_service":
				if !nonEphemeralSvcs[m[2]] {
					blockIsolated = true
				}
			}
		}
		if target := matchDefaultLoggingTarget(blockResource, top); target != "" {
			candidates = append(candidates, candidate{target: target, line: lineNum})
		}
	}

	for _, nl := range cleaned {
		code := nl.text
		if !inBlock {
			m := loggingResourceStartRe.FindStringSubmatchIndex(code)
			if m == nil {
				continue
			}
			inBlock = true
			blockResource = code[m[2]:m[3]]
			blockIsolated = false
			candidates = nil
			afterOpen := code[m[1]:]
			top, endDepth := topLevelText(afterOpen, 1)
			inspectTopLevel(top, nl.lineNum)
			braceDepth = endDepth
			if braceDepth <= 0 {
				flushBlock()
			}
			continue
		}

		top, endDepth := topLevelText(code, braceDepth)
		inspectTopLevel(top, nl.lineNum)
		braceDepth = endDepth
		if braceDepth <= 0 {
			flushBlock()
		}
	}
	flushBlock()
	return hits
}

func matchDefaultLoggingTarget(resourceType, top string) string {
	var re *regexp.Regexp
	switch resourceType {
	case "google_logging_project_sink":
		re = defaultSinkNameRe
	case "google_logging_project_bucket_config":
		re = defaultBucketIDRe
	default:
		return ""
	}
	m := re.FindStringSubmatch(top)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

// topLevelText returns the portion of s occurring at HCL brace depth 1 (inside
// the resource block itself, excluding any nested blocks like exclusions { ... })
// along with the resulting brace depth at the end of s. Quotes inside Go
// template {{ ... }} directives are ignored so template expressions cannot
// desynchronize quote or brace tracking.
func topLevelText(s string, startDepth int) (string, int) {
	depth := startDepth
	inQuote := false
	var b strings.Builder

	for i := 0; i < len(s); i++ {
		if s[i] == '{' && i+1 < len(s) && s[i+1] == '{' {
			if end := strings.Index(s[i+2:], "}}"); end >= 0 {
				endIdx := i + 2 + end + 2
				if depth == 1 {
					b.WriteString(s[i:endIdx])
				}
				i = endIdx - 1
				continue
			}
		}

		if inQuote {
			if depth == 1 {
				b.WriteByte(s[i])
			}
			if s[i] == '\\' && i+1 < len(s) {
				i++
				if depth == 1 {
					b.WriteByte(s[i])
				}
			} else if s[i] == '"' {
				inQuote = false
			}
			continue
		}

		switch s[i] {
		case '"':
			inQuote = true
			if depth == 1 {
				b.WriteByte(s[i])
			}
		case '{':
			if depth == 1 {
				b.WriteByte(' ')
			}
			depth++
		case '}':
			depth--
			if depth == 1 {
				b.WriteByte(' ')
			}
		default:
			if depth == 1 {
				b.WriteByte(s[i])
			}
		}
	}
	return b.String(), depth
}
