package mmv1lint

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
)

const unguardedBetaTestRuleName = "unguarded-beta-test"

var betaHCLProviderRe = regexp.MustCompile(`\bprovider\s*=\s*(?:"google-beta"|google-beta\b)|\bprovider\s+"google-beta"`)

var unguardedBetaTestRule = Rule{
	Name: unguardedBetaTestRuleName,
	Pathspecs: []string{
		"mmv1/third_party/terraform/services/*_test.go",
	},
	Check: checkUnguardedBetaTest,
}

type betaTestRef struct {
	enclosing string
	kind      string
	line      int
}

type betaTestRefKey struct {
	enclosing string
	kind      string
}

func checkUnguardedBetaTest(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "mmv1/third_party/terraform/services/") || !strings.HasSuffix(f.Path, "_test.go") {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterRefs, err := findBetaTestRefs(f.Path, f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterRefs) == 0 {
			continue
		}

		beforeCounts := make(map[betaTestRefKey]int)
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeRefs, err := findBetaTestRefs(f.Path, f.Before)
			if err != nil {
				// On a .go.tmpl -> .go GA promotion rename, Before contains Go template
				// directives; treat Before as empty so any remaining beta refs in After are flagged.
				if !bytes.Contains(f.Before, []byte("{{")) {
					return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
				}
			} else {
				for _, r := range beforeRefs {
					beforeCounts[betaTestRefKey{enclosing: r.enclosing, kind: r.kind}]++
				}
			}
		}

		afterLines := strings.Split(string(f.After), "\n")
		for _, r := range afterRefs {
			key := betaTestRefKey{enclosing: r.enclosing, kind: r.kind}
			if beforeCounts[key] > 0 {
				beforeCounts[key]--
				continue
			}

			lineText := ""
			if r.line > 0 && r.line <= len(afterLines) {
				lineText = afterLines[r.line-1]
			}
			findings = append(findings, Finding{
				Rule:    unguardedBetaTestRuleName,
				File:    f.Path,
				LineNum: r.line,
				Line:    lineText,
				Message: "non-template `*_test.go` references `google-beta`; rename to `*_test.go.tmpl` and guard with `{{ if ne $.TargetVersionName \"ga\" }}`",
			})
		}
	}
	return findings, nil
}

func findBetaTestRefs(path string, src []byte) ([]betaTestRef, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}

	var refs []betaTestRef
	for _, decl := range file.Decls {
		enclosing := ""
		if fn, ok := decl.(*ast.FuncDecl); ok {
			enclosing = fn.Name.Name
		}

		seenLine := make(map[int]bool)
		ast.Inspect(decl, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Ident:
				if x.Name == "ProtoV5ProviderBetaFactories" {
					line := fset.Position(x.Pos()).Line
					if !seenLine[line] {
						seenLine[line] = true
						refs = append(refs, betaTestRef{enclosing: enclosing, kind: "beta-factories", line: line})
					}
				}
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					return true
				}
				val, err := strconv.Unquote(x.Value)
				if err != nil {
					return true
				}
				baseLine := fset.Position(x.Pos()).Line
				isRaw := strings.HasPrefix(x.Value, "`")
				for idx, lineText := range strings.Split(val, "\n") {
					if !betaHCLProviderRe.MatchString(stripHCLComment(lineText)) {
						continue
					}
					line := baseLine
					if isRaw {
						line += idx
					}
					if !seenLine[line] {
						seenLine[line] = true
						refs = append(refs, betaTestRef{enclosing: enclosing, kind: "beta-provider", line: line})
					}
				}
			}
			return true
		})
	}
	return refs, nil
}

func stripHCLComment(line string) string {
	inQuote := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inQuote {
			if c == '\\' {
				i++
			} else if c == '"' {
				inQuote = false
			}
			continue
		}
		if c == '"' {
			inQuote = true
		} else if c == '#' || (c == '/' && i+1 < len(line) && line[i+1] == '/') {
			return line[:i]
		}
	}
	return line
}
