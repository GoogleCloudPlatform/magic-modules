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

const goDurationParseRuleName = "go-duration-parse"

var goDurationParseRule = Rule{
	Name: goDurationParseRuleName,
	Pathspecs: []string{
		"mmv1/templates/terraform/*.tmpl",
		"mmv1/third_party/terraform/services/*.go",
		"mmv1/third_party/terraform/services/*.go.tmpl",
		"mmv1/third_party/tgc_next/pkg/services/*.go",
		"mmv1/third_party/tgc_next/pkg/services/*.go.tmpl",
	},
	Check: checkGoDurationParse,
}

// goDurationSymbols maps package -> symbol -> canonical symbol used as the
// diff-scoping key. The two pre-rename entries (ValidateDuration and
// BoundedDuration) let diff-scoped linting treat renamed existing callers as
// unchanged; remove them in a follow-up after merge.
var goDurationSymbols = map[string]map[string]string{
	"time": {"ParseDuration": "ParseDuration"},
	"verify": {
		"ValidateGoDuration":            "ValidateGoDuration",
		"ValidateNonNegativeGoDuration": "ValidateNonNegativeGoDuration",
		"ValidateDuration":              "ValidateGoDuration",
	},
	"fwvalidators": {
		"BoundedGoDuration":              "BoundedGoDuration",
		"NonNegativeGoDurationValidator": "NonNegativeGoDurationValidator",
		"BoundedDuration":                "BoundedGoDuration",
	},
}

type goDurationRef struct {
	enclosing string
	symbol    string
	canonical string
	line      int
}

func checkGoDurationParse(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		isGo := isServiceGoRuntimeFile(f.Path)
		isTmpl := isRuntimeGoTemplate(f.Path)
		if (!isGo && !isTmpl) || len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		findRefs := findGoDurationInGoFile
		if isTmpl {
			findRefs = scanGoDurationInFragment
		}

		afterRefs, err := findRefs(f.Path, f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterRefs) == 0 {
			continue
		}

		var beforeRefs []goDurationRef
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeRefs, err = findRefs(f.Path, f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
		}

		type refKey struct {
			enclosing string
			canonical string
		}
		for _, r := range filterAddedItems(beforeRefs, afterRefs, f.Before, f.After,
			func(r goDurationRef) refKey { return refKey{r.enclosing, r.canonical} },
			func(r goDurationRef) int { return r.line },
		) {
			findings = append(findings, Finding{
				Rule:    goDurationParseRuleName,
				File:    f.Path,
				LineNum: r.line,
				Line:    lineAt(f.After, r.line),
				Message: fmt.Sprintf("avoid `%s`: Go duration parsing accepts non-protobuf units (such as `1m`/`1h`) and overflows past ~292 years; pass `google.protobuf.Duration` strings straight through (use `type: Duration` in MMv1 YAML, or `tpgresource.DurationDiffSuppress` without `ValidateFunc` in handwritten resources)", r.symbol),
			})
		}
	}
	return findings, nil
}

func isServiceGoRuntimeFile(p string) bool {
	if !strings.HasPrefix(p, "mmv1/third_party/terraform/services/") &&
		!strings.HasPrefix(p, "mmv1/third_party/tgc_next/pkg/services/") {
		return false
	}
	if strings.HasSuffix(p, "_test.go") || strings.HasSuffix(p, "_test.go.tmpl") {
		return false
	}
	return strings.HasSuffix(p, ".go") || strings.HasSuffix(p, ".go.tmpl")
}

func isRuntimeGoTemplate(p string) bool {
	if !strings.HasPrefix(p, terraformTemplatesPrefix) || !strings.HasSuffix(p, ".tmpl") {
		return false
	}
	if strings.HasSuffix(p, ".tf.tmpl") || strings.HasSuffix(p, ".markdown.tmpl") ||
		strings.HasSuffix(p, ".md.tmpl") || strings.HasSuffix(p, "_test.go.tmpl") ||
		isTestFragmentTmpl(p) {
		return false
	}
	rel := strings.TrimPrefix(p, terraformTemplatesPrefix)
	if strings.HasPrefix(rel, "examples/") || strings.HasPrefix(rel, "samples/") ||
		strings.HasPrefix(rel, "iam/example_config_body/") {
		return false
	}
	return rel != "env_var_context.go.tmpl" &&
		rel != "iam/iam_test_setup.go.tmpl" &&
		rel != "iam/iam_test_setup_legacy.go.tmpl"
}

func findGoDurationInGoFile(path string, src []byte) ([]goDurationRef, error) {
	parsed, err := parseGoFiles(path, src, 0)
	if err != nil {
		return nil, err
	}

	seenLine := make(map[int]bool)
	var refs []goDurationRef
	for _, p := range parsed {
		aliases := goDurationImportAliases(p.file)
		if len(aliases) == 0 {
			continue
		}
		for _, decl := range p.file.Decls {
			enclosing := ""
			if fn, ok := decl.(*ast.FuncDecl); ok {
				enclosing = fn.Name.Name
			}
			// Match SelectorExpr (not just CallExpr) so struct literals like
			// fwvalidators.BoundedGoDuration{} and function values are caught.
			ast.Inspect(decl, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				ident, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				pkg := aliases[ident.Name]
				canonical := goDurationSymbols[pkg][sel.Sel.Name]
				if canonical == "" {
					return true
				}
				if line := p.fset.Position(sel.Pos()).Line; !seenLine[line] {
					seenLine[line] = true
					refs = append(refs, goDurationRef{
						enclosing: enclosing,
						symbol:    pkg + "." + sel.Sel.Name,
						canonical: pkg + "." + canonical,
						line:      line,
					})
				}
				return true
			})
		}
	}
	return refs, nil
}

func goDurationImportAliases(file *ast.File) map[string]string {
	aliases := make(map[string]string)
	for _, imp := range file.Imports {
		importPath, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		pkg := goDurationImportPkg(importPath)
		if pkg == "" {
			continue
		}
		name := pkg
		if imp.Name != nil {
			if imp.Name.Name == "_" || imp.Name.Name == "." {
				continue
			}
			name = imp.Name.Name
		}
		aliases[name] = pkg
	}
	return aliases
}

func goDurationImportPkg(importPath string) string {
	if importPath == "time" {
		return "time"
	}
	for _, pkg := range []string{"verify", "fwvalidators"} {
		if importPath == "github.com/hashicorp/terraform-provider-google/google/"+pkg ||
			importPath == "github.com/hashicorp/terraform-provider-google-beta/google-beta/"+pkg ||
			(strings.HasPrefix(importPath, "github.com/GoogleCloudPlatform/terraform-google-conversion/") &&
				strings.HasSuffix(importPath, "/pkg/"+pkg)) {
			return pkg
		}
	}
	return ""
}

func scanGoDurationInFragment(path string, src []byte) ([]goDurationRef, error) {
	seenLine := make(map[int]bool)
	var refs []goDurationRef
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
		var prev [2]tokItem
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			if tok == token.IDENT && prev[1].tok == token.PERIOD && prev[0].tok == token.IDENT {
				if canonical := goDurationSymbols[prev[0].lit][lit]; canonical != "" {
					if line := fset.Position(prev[0].pos).Line; !seenLine[line] {
						seenLine[line] = true
						refs = append(refs, goDurationRef{
							symbol:    prev[0].lit + "." + lit,
							canonical: prev[0].lit + "." + canonical,
							line:      line,
						})
					}
				}
			}
			prev[0] = prev[1]
			prev[1] = tokItem{tok: tok, lit: lit, pos: pos}
		}
	}
	return refs, nil
}
