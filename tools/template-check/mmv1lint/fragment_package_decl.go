package mmv1lint

import (
	"bytes"
	"fmt"
	"go/scanner"
	"go/token"
	"strings"
)

const (
	fragmentPackageDeclRuleName = "fragment-package-decl"
	terraformTemplatesPrefix    = "mmv1/templates/terraform/"
)

var fragmentPackageDeclRule = Rule{
	Name: fragmentPackageDeclRuleName,
	Pathspecs: []string{
		"mmv1/templates/terraform/*.tmpl",
	},
	Check: checkFragmentPackageDecl,
}

func checkFragmentPackageDecl(files []ChangedFile) ([]Finding, error) {
	var findings []Finding
	for _, f := range files {
		if !isInjectedGoFragmentTmpl(f.Path) {
			continue
		}
		if len(bytes.TrimSpace(f.After)) == 0 {
			continue
		}

		afterLines, err := scanPackageDeclLines(f.Path, f.After)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", f.Path, err)
		}
		if len(afterLines) == 0 {
			continue
		}

		beforeCount := 0
		if len(bytes.TrimSpace(f.Before)) > 0 {
			beforeLines, err := scanPackageDeclLines(f.Path, f.Before)
			if err != nil {
				return nil, fmt.Errorf("parse %s (before): %w", f.Path, err)
			}
			beforeCount = len(beforeLines)
		}

		for _, line := range afterLines {
			if beforeCount > 0 {
				beforeCount--
				continue
			}
			findings = append(findings, Finding{
				Rule:    fragmentPackageDeclRuleName,
				File:    f.Path,
				LineNum: line,
				Line:    lineAt(f.After, line),
				Message: "injected Go template fragments are embedded inside generated resource files and must not contain a `package` declaration",
			})
		}
	}
	return findings, nil
}

func isInjectedGoFragmentTmpl(path string) bool {
	if !strings.HasPrefix(path, terraformTemplatesPrefix) || !strings.HasSuffix(path, ".tmpl") {
		return false
	}
	rel := strings.TrimPrefix(path, terraformTemplatesPrefix)
	if !strings.Contains(rel, "/") {
		return false
	}
	if strings.HasPrefix(rel, "examples/") ||
		strings.HasPrefix(rel, "samples/") ||
		strings.HasPrefix(rel, "iam/example_config_body/") {
		return false
	}
	return true
}

func scanPackageDeclLines(path string, src []byte) ([]int, error) {
	seenLine := make(map[int]bool)
	var lines []int
	for _, ver := range templateTargetVersions(src) {
		masked, err := maskGoTemplate(src, ver)
		if err != nil {
			return nil, err
		}
		fset := token.NewFileSet()
		file := fset.AddFile(path, fset.Base(), len(masked))
		var s scanner.Scanner
		s.Init(file, masked, nil, 0)

		for {
			pos, tok, _ := s.Scan()
			if tok == token.EOF {
				break
			}
			if tok == token.PACKAGE {
				line := fset.Position(pos).Line
				if !seenLine[line] {
					seenLine[line] = true
					lines = append(lines, line)
				}
			}
		}
	}
	return lines, nil
}
