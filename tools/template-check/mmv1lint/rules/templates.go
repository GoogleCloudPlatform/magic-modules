package rules

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint/internal/diff"
)

var (
	goPackageDeclRe      = regexp.MustCompile(`^\s*package\s+[A-Za-z_]\w*\b`)
	goTopLevelFuncDeclRe = regexp.MustCompile(`^func\s+([A-Za-z_]\w*)\s*\(`)
)

var injectedFragmentDirs = []string{
	"constants/",
	"custom_expand/",
	"custom_flatten/",
	"encoders/",
	"decoders/",
	"pre_create/",
	"post_create/",
	"pre_update/",
	"post_update/",
	"pre_delete/",
	"post_delete/",
	"custom_import/",
	"custom_check_destroy/",
	"update_encoder/",
}

// CheckTemplates checks added lines in injected Go template fragments and
// detects helper functions duplicated between constants templates and tests.
func CheckTemplates(files []diff.FileDiff, _ string) []Finding {
	var findings []Finding
	addedConstantFuncs := map[string]string{}
	type helperFunc struct {
		file string
		name string
		line string
	}
	var addedTestHelpers []helperFunc

	for _, f := range files {
		isFragment := isInjectedGoFragmentTmpl(f.Path)
		isConstants := isConstantsGoTmpl(f.Path)
		isGoTest := isTerraformGoTestFile(f.Path)

		if !isFragment && !isConstants && !isGoTest {
			continue
		}

		for _, h := range f.Hunks {
			for _, dl := range h.Lines {
				if !dl.Added {
					continue
				}
				trimmed := strings.TrimSpace(dl.Text)

				if isFragment && !strings.HasPrefix(trimmed, "//") && goPackageDeclRe.MatchString(dl.Text) {
					findings = append(findings, Finding{
						Rule:    "fragment-package-decl",
						File:    f.Path,
						Line:    dl.Text,
						Message: "injected Go template fragments are embedded inside generated resource files and must not contain a `package` declaration",
					})
				}

				if isConstants {
					if m := goTopLevelFuncDeclRe.FindStringSubmatch(dl.Text); m != nil {
						addedConstantFuncs[m[1]] = f.Path
					}
				}

				if isGoTest && !goTestFuncDeclRe.MatchString(dl.Text) {
					if m := goTopLevelFuncDeclRe.FindStringSubmatch(dl.Text); m != nil && !strings.HasPrefix(m[1], "testAcc") {
						addedTestHelpers = append(addedTestHelpers, helperFunc{
							file: f.Path,
							name: m[1],
							line: dl.Text,
						})
					}
				}
			}
		}
	}

	for _, hf := range addedTestHelpers {
		if tmplFile, dup := addedConstantFuncs[hf.name]; dup {
			findings = append(findings, Finding{
				Rule:    "duplicate-constant-func",
				File:    hf.file,
				Line:    hf.line,
				Message: fmt.Sprintf("function %q is already declared in %s and will fail downstream compilation with a redeclaration error; remove the duplicate from the test file", hf.name, tmplFile),
			})
		}
	}

	return findings
}

func isConstantsGoTmpl(path string) bool {
	return strings.HasPrefix(path, "mmv1/templates/terraform/constants/") && strings.HasSuffix(path, ".tmpl")
}

func isInjectedGoFragmentTmpl(path string) bool {
	if !strings.HasPrefix(path, "mmv1/templates/terraform/") || !strings.HasSuffix(path, ".tmpl") {
		return false
	}
	for _, sub := range injectedFragmentDirs {
		if strings.HasPrefix(path, "mmv1/templates/terraform/"+sub) {
			return true
		}
	}
	return false
}
