package mmv1lint

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"time"
)

const (
	unjustifiedSkipGoRuleName   = "unjustified-skip"
	invalidSkipTestUntilDateMsg = "`acctest.SkipTestUntil` date must be a valid `YYYY-MM-DD` date literal"
)

var unjustifiedSkipGoRule = Rule{
	Name: unjustifiedSkipGoRuleName,
	Pathspecs: []string{
		"mmv1/third_party/terraform/*_test.go",
		"mmv1/third_party/terraform/*_test.go.tmpl",
	},
	Check: checkUnjustifiedSkipGo,
}

type goSkipCall struct {
	enclosing   string
	callee      string
	line        int
	justified   bool
	invalidDate bool
}

type goSkipKey struct {
	enclosing string
	callee    string
}

func checkUnjustifiedSkipGo(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "mmv1/third_party/terraform/") ||
			(!strings.HasSuffix(f.Path, "_test.go") && !strings.HasSuffix(f.Path, "_test.go.tmpl")) {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterCalls, err := findGoSkipCalls(f.Path, f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterCalls) == 0 {
			continue
		}

		var beforeCalls []goSkipCall
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeCalls, err = findGoSkipCalls(f.Path, f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		for _, c := range filterAddedItems(beforeCalls, afterCalls, f.Before, f.After,
			func(c goSkipCall) goSkipKey { return goSkipKey{enclosing: c.enclosing, callee: c.callee} },
			func(c goSkipCall) int { return c.line },
		) {
			if c.justified {
				continue
			}
			findings = append(findings, Finding{
				Rule:    unjustifiedSkipGoRuleName,
				File:    f.Path,
				LineNum: c.line,
				Line:    lineAt(f.After, c.line),
				Message: fmt.Sprintf("`%s` requires an adjacent `//` comment justifying the API/test constraint", c.callee),
			})
		}

		for _, c := range filterAddedItems(filterInvalidDateGoSkips(beforeCalls), filterInvalidDateGoSkips(afterCalls), f.Before, f.After,
			func(c goSkipCall) goSkipKey { return goSkipKey{enclosing: c.enclosing, callee: c.callee} },
			func(c goSkipCall) int { return c.line },
		) {
			findings = append(findings, Finding{
				Rule:    unjustifiedSkipGoRuleName,
				File:    f.Path,
				LineNum: c.line,
				Line:    lineAt(f.After, c.line),
				Message: invalidSkipTestUntilDateMsg,
			})
		}
	}
	return findings, nil
}

func findGoSkipCalls(path string, src []byte) ([]goSkipCall, error) {
	parsed, err := parseGoFiles(path, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	srcLines := strings.Split(string(src), "\n")
	seenLine := make(map[int]bool)
	var calls []goSkipCall

	for _, p := range parsed {
		for _, decl := range p.file.Decls {
			enclosing := ""
			tParam := ""
			if fn, ok := decl.(*ast.FuncDecl); ok {
				enclosing = fn.Name.Name
				tParam = testingTParamName(fn.Type.Params)
			}

			ast.Inspect(decl, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				callee := matchUnexplainedGoSkipCall(call, tParam)
				if callee == "" {
					return true
				}
				line := p.fset.Position(call.Pos()).Line
				if seenLine[line] {
					return true
				}
				seenLine[line] = true
				calls = append(calls, goSkipCall{
					enclosing:   enclosing,
					callee:      callee,
					line:        line,
					justified:   hasAdjacentGoComment(p.fset, p.file.Comments, srcLines, line),
					invalidDate: callee == "acctest.SkipTestUntil" && hasInvalidSkipTestUntilDateArg(call),
				})
				return true
			})
		}
	}
	return calls, nil
}

func matchUnexplainedGoSkipCall(call *ast.CallExpr, tParam string) string {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	recv, ok := sel.X.(*ast.Ident)
	if !ok {
		return ""
	}
	if recv.Name == "acctest" && (sel.Sel.Name == "SkipIfVcr" || sel.Sel.Name == "SkipTestUntil") {
		return "acctest." + sel.Sel.Name
	}
	if recv.Name != "t" && (tParam == "" || recv.Name != tParam) {
		return ""
	}
	switch sel.Sel.Name {
	case "SkipNow":
		return recv.Name + ".SkipNow"
	case "Skip", "Skipf":
		if len(call.Args) == 0 {
			return recv.Name + "." + sel.Sel.Name
		}
		if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if unquoted, err := strconv.Unquote(lit.Value); err == nil && strings.TrimSpace(unquoted) == "" {
				return recv.Name + "." + sel.Sel.Name
			}
		}
	}
	return ""
}

func filterInvalidDateGoSkips(calls []goSkipCall) []goSkipCall {
	var out []goSkipCall
	for _, c := range calls {
		if c.invalidDate {
			out = append(out, c)
		}
	}
	return out
}

func hasInvalidSkipTestUntilDateArg(call *ast.CallExpr) bool {
	if len(call.Args) < 2 {
		return false
	}
	lit, ok := call.Args[1].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	val, err := strconv.Unquote(lit.Value)
	if err != nil {
		return false
	}
	return !isValidSkipTestUntilDate(val)
}

func isValidSkipTestUntilDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func testingTParamName(params *ast.FieldList) string {
	if params == nil {
		return ""
	}
	for _, field := range params.List {
		star, ok := field.Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		sel, ok := star.X.(*ast.SelectorExpr)
		if !ok {
			continue
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok || pkg.Name != "testing" || sel.Sel.Name != "T" {
			continue
		}
		if len(field.Names) > 0 {
			return field.Names[0].Name
		}
	}
	return ""
}

// hasAdjacentGoComment reports whether there is a non-empty Go comment inline on
// callLine or ending above callLine with at most one non-blank code line in between.
func hasAdjacentGoComment(fset *token.FileSet, groups []*ast.CommentGroup, srcLines []string, callLine int) bool {
	for _, cg := range groups {
		if !hasGoCommentText(cg) {
			continue
		}
		startLine := fset.Position(cg.Pos()).Line
		endLine := fset.Position(cg.End()).Line
		if startLine == callLine || endLine == callLine {
			return true
		}
		if endLine < callLine {
			nonBlankBetween := 0
			for ln := endLine + 1; ln < callLine && ln <= len(srcLines); ln++ {
				if strings.TrimSpace(srcLines[ln-1]) != "" {
					nonBlankBetween++
				}
			}
			if nonBlankBetween <= 1 {
				return true
			}
		}
	}
	return false
}

func hasGoCommentText(cg *ast.CommentGroup) bool {
	for _, line := range strings.Split(cg.Text(), "\n") {
		if strings.TrimSpace(strings.Trim(line, "*")) != "" {
			return true
		}
	}
	return false
}
