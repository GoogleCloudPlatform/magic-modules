package mmv1lint

import (
	"bytes"
	"fmt"
	"go/ast"
	"strconv"
	"strings"
)

const directResourceTestRuleName = "direct-resource-test"

var directResourceTestRule = Rule{
	Name: directResourceTestRuleName,
	Pathspecs: []string{
		"mmv1/third_party/terraform/*_test.go",
		"mmv1/third_party/terraform/*_test.go.tmpl",
	},
	Check: checkDirectResourceTest,
}

var terraformTestingResourceImportPaths = map[string]bool{
	"github.com/hashicorp/terraform-plugin-testing/helper/resource": true,
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource":  true,
}

type directResourceTestCall struct {
	enclosing string
	callee    string
	line      int
}

func checkDirectResourceTest(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "mmv1/third_party/terraform/") ||
			(!strings.HasSuffix(f.Path, "_test.go") && !strings.HasSuffix(f.Path, "_test.go.tmpl")) {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterCalls, err := findDirectResourceTestCalls(f.Path, f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterCalls) == 0 {
			continue
		}

		var beforeCalls []directResourceTestCall
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeCalls, err = findDirectResourceTestCalls(f.Path, f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		type callKey struct {
			enclosing string
			callee    string
		}
		for _, c := range filterAddedItems(beforeCalls, afterCalls, f.Before, f.After,
			func(c directResourceTestCall) callKey { return callKey{c.enclosing, c.callee} },
			func(c directResourceTestCall) int { return c.line },
		) {
			findings = append(findings, Finding{
				Rule:    directResourceTestRuleName,
				File:    f.Path,
				LineNum: c.line,
				Line:    lineAt(f.After, c.line),
				Message: fmt.Sprintf("use `acctest.VcrTest` instead of `resource.%s` so acceptance tests run through VCR and shared test hooks", c.callee),
			})
		}
	}
	return findings, nil
}

func findDirectResourceTestCalls(path string, src []byte) ([]directResourceTestCall, error) {
	parsed, err := parseGoFiles(path, src, 0)
	if err != nil {
		return nil, err
	}

	seenLine := make(map[int]bool)
	var calls []directResourceTestCall
	for _, p := range parsed {
		aliases := resourceImportAliases(p.file)
		for _, decl := range p.file.Decls {
			enclosing := ""
			if fn, ok := decl.(*ast.FuncDecl); ok {
				enclosing = fn.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || (sel.Sel.Name != "Test" && sel.Sel.Name != "ParallelTest") {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || !aliases[pkg.Name] {
					return true
				}
				line := p.fset.Position(call.Pos()).Line
				if !seenLine[line] {
					seenLine[line] = true
					calls = append(calls, directResourceTestCall{
						enclosing: enclosing,
						callee:    sel.Sel.Name,
						line:      line,
					})
				}
				return true
			})
		}
	}
	return calls, nil
}

func resourceImportAliases(file *ast.File) map[string]bool {
	aliases := make(map[string]bool)
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil || !terraformTestingResourceImportPaths[importPath] {
			continue
		}
		if imp.Name != nil {
			if imp.Name.Name != "_" && imp.Name.Name != "." {
				aliases[imp.Name.Name] = true
			}
			continue
		}
		aliases["resource"] = true
	}
	return aliases
}
