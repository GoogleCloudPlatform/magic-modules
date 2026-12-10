package mmv1lint

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"strconv"
	"strings"
)

const timeSleepInTestRuleName = "time-sleep-in-test"

var timeSleepInTestRule = Rule{
	Name: timeSleepInTestRuleName,
	Pathspecs: []string{
		"mmv1/third_party/terraform/services/*_test.go",
		"mmv1/third_party/terraform/services/*_test.go.tmpl",
		"mmv1/templates/terraform/custom_check_destroy/*.tmpl",
		"mmv1/templates/terraform/test_check_destroy/*.tmpl",
		"mmv1/templates/terraform/test_constants/*.tmpl",
	},
	Check: checkTimeSleepInTest,
}

type timeSleepCall struct {
	enclosing string
	line      int
}

func checkTimeSleepInTest(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		isGoTest := isServiceGoTestFile(f.Path)
		isTestTmpl := isTestFragmentTmpl(f.Path)
		if !isGoTest && !isTestTmpl {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		findCalls := findTimeSleepInGoTest
		if isTestTmpl {
			findCalls = scanTimeSleepInFragment
		}

		afterCalls, err := findCalls(f.Path, f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterCalls) == 0 {
			continue
		}

		beforeCounts := make(map[string]int)
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeCalls, err := findCalls(f.Path, f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
			for _, c := range beforeCalls {
				beforeCounts[c.enclosing]++
			}
		}

		for _, c := range afterCalls {
			if beforeCounts[c.enclosing] > 0 {
				beforeCounts[c.enclosing]--
				continue
			}
			findings = append(findings, Finding{
				Rule:    timeSleepInTestRuleName,
				File:    f.Path,
				LineNum: c.line,
				Line:    lineAt(f.After, c.line),
				Message: "use `acctest.Sleep` or `acctest.SleepTestCheckFunc` instead of `time.Sleep` so tests remain VCR-safe",
			})
		}
	}
	return findings, nil
}

func isServiceGoTestFile(path string) bool {
	return strings.HasPrefix(path, "mmv1/third_party/terraform/services/") &&
		(strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_test.go.tmpl"))
}

func isTestFragmentTmpl(path string) bool {
	if !strings.HasSuffix(path, ".tmpl") {
		return false
	}
	return strings.HasPrefix(path, "mmv1/templates/terraform/custom_check_destroy/") ||
		strings.HasPrefix(path, "mmv1/templates/terraform/test_check_destroy/") ||
		strings.HasPrefix(path, "mmv1/templates/terraform/test_constants/")
}

func findTimeSleepInGoTest(path string, src []byte) ([]timeSleepCall, error) {
	parsed, err := parseGoFiles(path, src, 0)
	if err != nil {
		return nil, err
	}

	seenLine := make(map[int]bool)
	var calls []timeSleepCall
	for _, p := range parsed {
		timeAlias := timeImportAlias(p.file)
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
				if !ok || sel.Sel.Name != "Sleep" {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok || pkg.Name != timeAlias {
					return true
				}
				line := p.fset.Position(call.Pos()).Line
				if !seenLine[line] {
					seenLine[line] = true
					calls = append(calls, timeSleepCall{enclosing: enclosing, line: line})
				}
				return true
			})
		}
	}
	return calls, nil
}

func timeImportAlias(file *ast.File) string {
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil || importPath != "time" {
			continue
		}
		if imp.Name != nil && imp.Name.Name != "_" && imp.Name.Name != "." {
			return imp.Name.Name
		}
	}
	return "time"
}

func scanTimeSleepInFragment(path string, src []byte) ([]timeSleepCall, error) {
	seenLine := make(map[int]bool)
	var calls []timeSleepCall
	for _, ver := range templateTargetVersions(src) {
		masked, err := maskGoTemplate(src, ver)
		if err != nil {
			return nil, err
		}
		fset := token.NewFileSet()
		file := fset.AddFile(path, fset.Base(), len(masked))
		var s scanner.Scanner
		s.Init(file, masked, nil, 0)

		type tokItem struct {
			tok token.Token
			lit string
			pos token.Pos
		}
		var prev [3]tokItem
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			if tok == token.LPAREN &&
				prev[0].tok == token.IDENT && prev[0].lit == "time" &&
				prev[1].tok == token.PERIOD &&
				prev[2].tok == token.IDENT && prev[2].lit == "Sleep" {
				line := fset.Position(prev[0].pos).Line
				if !seenLine[line] {
					seenLine[line] = true
					calls = append(calls, timeSleepCall{line: line})
				}
			}
			prev[0], prev[1] = prev[1], prev[2]
			prev[2] = tokItem{tok: tok, lit: lit, pos: pos}
		}
	}
	return calls, nil
}
