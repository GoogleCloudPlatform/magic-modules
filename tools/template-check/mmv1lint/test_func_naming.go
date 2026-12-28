package mmv1lint

import (
	"bytes"
	"fmt"
	"go/ast"
	"regexp"
	"strings"
)

const testFuncNamingRuleName = "test-func-naming"

var (
	goAccTestNameRe = regexp.MustCompile(`^TestAcc([A-Z0-9_]|$)`)
	goRunTestNameRe = regexp.MustCompile(`^run\w+Test`)
)

var testFuncNamingRule = Rule{
	Name: testFuncNamingRuleName,
	Pathspecs: []string{
		"mmv1/third_party/terraform/*_test.go",
		"mmv1/third_party/terraform/*_test.go.tmpl",
	},
	Check: checkTestFuncNaming,
}

type testFuncCandidate struct {
	name    string
	line    int
	message string
}

func checkTestFuncNaming(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "mmv1/third_party/terraform/") ||
			(!strings.HasSuffix(f.Path, "_test.go") && !strings.HasSuffix(f.Path, "_test.go.tmpl")) {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		candidates, err := findMisnamedTestFuncs(f.Path, f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(candidates) == 0 {
			continue
		}

		beforeNames := make(map[string]bool)
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeParsed, err := parseGoFiles(f.Path, f.Before, 0)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
			for _, p := range beforeParsed {
				for _, decl := range p.file.Decls {
					if fn, ok := decl.(*ast.FuncDecl); ok && isGoTestFunc(fn) {
						beforeNames[fn.Name.Name] = true
					}
				}
			}
		}

		for _, c := range candidates {
			if beforeNames[c.name] {
				continue
			}
			findings = append(findings, Finding{
				Rule:    testFuncNamingRuleName,
				File:    f.Path,
				LineNum: c.line,
				Line:    lineAt(f.After, c.line),
				Message: c.message,
			})
		}
	}
	return findings, nil
}

func findMisnamedTestFuncs(path string, src []byte) ([]testFuncCandidate, error) {
	parsed, err := parseGoFiles(path, src, 0)
	if err != nil {
		return nil, err
	}

	type seenKey struct {
		line int
		name string
	}
	seen := make(map[seenKey]bool)
	var out []testFuncCandidate

	for _, p := range parsed {
		for _, decl := range p.file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isGoTestFunc(fn) {
				continue
			}
			line := p.fset.Position(fn.Pos()).Line
			key := seenKey{line: line, name: fn.Name.Name}
			if seen[key] {
				continue
			}
			seen[key] = true

			hasAccCall, hasAccRelated := inspectTestFuncBody(fn.Body)
			isAccName := goAccTestNameRe.MatchString(fn.Name.Name)

			if !isAccName && hasAccCall {
				out = append(out, testFuncCandidate{
					name:    fn.Name.Name,
					line:    line,
					message: fmt.Sprintf("handwritten acceptance test %q invokes VcrTest/resource.Test and must be named `TestAcc...`", fn.Name.Name),
				})
			} else if isAccName && !hasAccCall && !hasAccRelated {
				out = append(out, testFuncCandidate{
					name:    fn.Name.Name,
					line:    line,
					message: fmt.Sprintf("handwritten unit test %q must not use the `TestAcc` prefix (reserved for acceptance tests)", fn.Name.Name),
				})
			}
		}
	}
	return out, nil
}

func isGoTestFunc(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
		return false
	}
	if fn.Type.Results != nil && len(fn.Type.Results.List) > 0 {
		return false
	}
	if fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return false
	}
	param := fn.Type.Params.List[0]
	if len(param.Names) > 1 {
		return false
	}
	star, ok := param.Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "testing" && sel.Sel.Name == "T"
}

func inspectTestFuncBody(body *ast.BlockStmt) (hasAccCall, hasAccRelated bool) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if sel.Sel.Name == "Run" {
				hasAccRelated = true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			if (pkg.Name == "acctest" && sel.Sel.Name == "VcrTest") ||
				(pkg.Name == "resource" && (sel.Sel.Name == "Test" || sel.Sel.Name == "ParallelTest")) {
				hasAccCall = true
			}
		case *ast.SelectorExpr:
			if pkg, ok := x.X.(*ast.Ident); ok && (pkg.Name == "acctest" || pkg.Name == "resource") {
				hasAccRelated = true
			}
		case *ast.Ident:
			switch x.Name {
			case "TestCase", "AccTestPreCheck", "TestEnvVar", "ExecuteSweepers":
				hasAccRelated = true
			default:
				if strings.HasPrefix(x.Name, "testAcc") || goRunTestNameRe.MatchString(x.Name) {
					hasAccRelated = true
				}
			}
		}
		return true
	})
	return hasAccCall, hasAccRelated
}
