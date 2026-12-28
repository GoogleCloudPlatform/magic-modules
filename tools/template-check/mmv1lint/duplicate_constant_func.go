package mmv1lint

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"strings"
)

const duplicateConstantFuncRuleName = "duplicate-constant-func"

var duplicateConstantFuncRule = Rule{
	Name: duplicateConstantFuncRuleName,
	Pathspecs: []string{
		"mmv1/templates/terraform/constants/*.tmpl",
		"mmv1/templates/terraform/custom_code/*.tmpl",
		"mmv1/third_party/terraform/*_test.go",
		"mmv1/third_party/terraform/*_test.go.tmpl",
	},
	Check: checkDuplicateConstantFunc,
}

func checkDuplicateConstantFunc(files []ChangedFile) ([]Finding, error) {
	addedConstantFuncs := make(map[string]string)
	for _, f := range files {
		if !isConstantOrCustomCodeTmpl(f.Path) || len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}
		afterNames, err := scanTopLevelFuncNames(f.Path, f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterNames) == 0 {
			continue
		}
		var beforeNames map[string]bool
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeNames, err = scanTopLevelFuncNames(f.Path, f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}
		for name := range afterNames {
			if beforeNames[name] {
				continue
			}
			if _, exists := addedConstantFuncs[name]; !exists {
				addedConstantFuncs[name] = f.Path
			}
		}
	}

	if len(addedConstantFuncs) == 0 {
		return nil, nil
	}

	var findings []Finding
	for _, f := range files {
		if !isGoTestFilePath(f.Path) || len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}
		parsedAfter, err := parseGoFiles(f.Path, f.After, 0)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}

		type testHelper struct {
			name string
			pkg  string
			line int
		}
		type seenKey struct {
			line int
			name string
		}
		seen := make(map[seenKey]bool)
		var candidates []testHelper

		for _, p := range parsedAfter {
			pkg := p.file.Name.Name
			for _, decl := range p.file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || !isTestHelperFunc(fn) {
					continue
				}
				if _, dup := addedConstantFuncs[fn.Name.Name]; !dup {
					continue
				}
				line := p.fset.Position(fn.Pos()).Line
				key := seenKey{line: line, name: fn.Name.Name}
				if seen[key] {
					continue
				}
				seen[key] = true
				candidates = append(candidates, testHelper{
					name: fn.Name.Name,
					pkg:  pkg,
					line: line,
				})
			}
		}

		if len(candidates) == 0 {
			continue
		}

		beforeHelpers := make(map[string]bool)
		if len(bytes.TrimSpace(f.Before)) > 0 {
			parsedBefore, err := parseGoFiles(f.Path, f.Before, 0)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
			for _, p := range parsedBefore {
				for _, decl := range p.file.Decls {
					if fn, ok := decl.(*ast.FuncDecl); ok && isTestHelperFunc(fn) {
						beforeHelpers[fn.Name.Name] = true
					}
				}
			}
		}

		for _, h := range candidates {
			if beforeHelpers[h.name] {
				continue
			}
			tmplFile := addedConstantFuncs[h.name]
			var msg string
			if strings.HasSuffix(h.pkg, "_test") {
				msg = fmt.Sprintf("function %q duplicates the helper declared in %s inside external test package %q; export and call the shared helper or move the test into the internal package instead of duplicating it", h.name, tmplFile, h.pkg)
			} else {
				msg = fmt.Sprintf("function %q is already declared in %s and will fail downstream compilation in package %q with a redeclaration error; remove the duplicate from the test file", h.name, tmplFile, h.pkg)
			}
			findings = append(findings, Finding{
				Rule:    duplicateConstantFuncRuleName,
				File:    f.Path,
				LineNum: h.line,
				Line:    lineAt(f.After, h.line),
				Message: msg,
			})
		}
	}

	return findings, nil
}

func isConstantOrCustomCodeTmpl(path string) bool {
	if !strings.HasSuffix(path, ".tmpl") {
		return false
	}
	return strings.HasPrefix(path, "mmv1/templates/terraform/constants/") ||
		strings.HasPrefix(path, "mmv1/templates/terraform/custom_code/")
}

func isGoTestFilePath(path string) bool {
	return strings.HasPrefix(path, "mmv1/third_party/terraform/") &&
		(strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_test.go.tmpl"))
}

func isTestHelperFunc(fn *ast.FuncDecl) bool {
	if fn.Recv != nil {
		return false
	}
	name := fn.Name.Name
	return name != "init" && !strings.HasPrefix(name, "Test") && !strings.HasPrefix(name, "testAcc")
}

// scanTopLevelFuncNames extracts top-level function names (excluding init) declared
// at brace depth 0 in a constants/ or custom_code/ Go template fragment.
func scanTopLevelFuncNames(path string, src []byte) (map[string]bool, error) {
	names := make(map[string]bool)
	for _, ver := range templateTargetVersions(src) {
		masked, err := maskGoTemplate(src, ver)
		if err != nil {
			return nil, err
		}
		fset := token.NewFileSet()
		file := fset.AddFile(path, fset.Base(), len(masked))
		var s scanner.Scanner
		s.Init(file, masked, nil, 0)

		braceDepth := 0
		var prev2, prev1 token.Token
		var prev1Lit string
		var prev2Depth, prev1Depth int

		for {
			_, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			if (tok == token.LPAREN || tok == token.LBRACK) &&
				prev2 == token.FUNC && prev2Depth == 0 &&
				prev1 == token.IDENT && prev1Lit != "init" {
				names[prev1Lit] = true
			}
			curDepth := braceDepth
			switch tok {
			case token.LBRACE:
				braceDepth++
			case token.RBRACE:
				if braceDepth > 0 {
					braceDepth--
				}
			}
			prev2, prev2Depth = prev1, prev1Depth
			prev1, prev1Lit, prev1Depth = tok, lit, curDepth
		}
	}
	return names, nil
}
