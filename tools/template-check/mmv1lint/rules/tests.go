package rules

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint/internal/diff"
)

var (
	goUnexplainedSkipRe = regexp.MustCompile(`\b(t\.SkipNow\s*\(|t\.Skipf?\s*\(\s*(?:"")?\s*\)|acctest\.SkipIfVcr\s*\()`)
	goTimeSleepRe       = regexp.MustCompile(`\btime\.Sleep\s*\(`)
	betaTestRefRe       = regexp.MustCompile(`provider\s*=\s*google-beta\b|\bProtoV5ProviderBetaFactories\b`)

	goTestFuncDeclRe   = regexp.MustCompile(`^func\s+(Test\w+)\s*\(`)
	goAccTestCallRe    = regexp.MustCompile(`\b(acctest\.VcrTest|resource\.Test|resource\.ParallelTest)\s*\(`)
	goAccTestRelatedRe = regexp.MustCompile(`\b(acctest\.|resource\.|TestCase|testAcc|t\.Run|run\w+Test)`)
)

type addedTestFunc struct {
	file     string
	name     string
	line     string
	body     strings.Builder
	complete bool
}

// CheckGoTests checks added lines in handwritten Terraform provider Go tests.
func CheckGoTests(files []diff.FileDiff, repoDir string) []Finding {
	var findings []Finding
	var addedFuncs []*addedTestFunc

	for _, f := range files {
		if !isTerraformGoTestFile(f.Path) {
			continue
		}
		isServiceTest := isTerraformServiceGoTestFile(f.Path)
		isPlainServiceTest := isTerraformPlainServiceGoTestFile(f.Path)

		for _, h := range f.Hunks {
			var activeFunc *addedTestFunc
			for i, dl := range h.Lines {
				if dl.Added {
					trimmed := strings.TrimSpace(dl.Text)
					if !strings.HasPrefix(trimmed, "//") {
						if m := goUnexplainedSkipRe.FindStringSubmatch(dl.Text); m != nil {
							if !hasGoComment(h.Lines, i) {
								findings = append(findings, Finding{
									Rule:    "unjustified-skip",
									File:    f.Path,
									Line:    dl.Text,
									Message: fmt.Sprintf("`%s` requires an adjacent `//` comment justifying the API/test constraint", strings.TrimSpace(m[1])),
								})
							}
						}
						if isPlainServiceTest && betaTestRefRe.MatchString(dl.Text) {
							findings = append(findings, Finding{
								Rule:    "unguarded-beta-test",
								File:    f.Path,
								Line:    dl.Text,
								Message: "non-template `*_test.go` references `google-beta`; rename to `*_test.go.tmpl` and guard with `{{ if ne $.TargetVersionName \"ga\" }}`",
							})
						}
						if isServiceTest && goTimeSleepRe.MatchString(stripGoLineComment(dl.Text)) {
							findings = append(findings, Finding{
								Rule:    "time-sleep-in-test",
								File:    f.Path,
								Line:    dl.Text,
								Message: "use `acctest.Sleep` or `acctest.SleepTestCheckFunc` instead of `time.Sleep` so tests remain VCR-safe",
							})
						}
					}

					if m := goTestFuncDeclRe.FindStringSubmatch(dl.Text); m != nil {
						activeFunc = &addedTestFunc{
							file: f.Path,
							name: m[1],
							line: dl.Text,
						}
						addedFuncs = append(addedFuncs, activeFunc)
						continue
					}
				}

				if activeFunc != nil {
					activeFunc.body.WriteString(dl.Text)
					activeFunc.body.WriteByte('\n')
					if dl.Text == "}" {
						activeFunc.complete = true
						activeFunc = nil
					}
				}
			}
		}
	}

	findings = append(findings, checkTestFuncNaming(addedFuncs, repoDir)...)
	return findings
}

func checkTestFuncNaming(addedFuncs []*addedTestFunc, repoDir string) []Finding {
	var findings []Finding
	fileCache := make(map[string]string)

	for _, fn := range addedFuncs {
		body := fn.body.String()
		bodyComplete := fn.complete

		if repoDir != "" {
			fullPath := filepath.Join(repoDir, fn.file)
			content, ok := fileCache[fullPath]
			if !ok {
				if raw, err := os.ReadFile(fullPath); err == nil {
					content = string(raw)
				}
				fileCache[fullPath] = content
			}
			if content != "" {
				if extracted := extractGoFuncBody(content, fn.name); extracted != "" {
					body = extracted
					bodyComplete = true
				}
			}
		}

		if body == "" {
			continue
		}

		isAccName := strings.HasPrefix(fn.name, "TestAcc")
		if !isAccName && goAccTestCallRe.MatchString(body) {
			findings = append(findings, Finding{
				Rule:    "test-func-naming",
				File:    fn.file,
				Line:    fn.line,
				Message: fmt.Sprintf("handwritten acceptance test %q invokes VcrTest/resource.Test and must be named `TestAcc...`", fn.name),
			})
		} else if isAccName && bodyComplete && !goAccTestCallRe.MatchString(body) && !goAccTestRelatedRe.MatchString(body) {
			findings = append(findings, Finding{
				Rule:    "test-func-naming",
				File:    fn.file,
				Line:    fn.line,
				Message: fmt.Sprintf("handwritten unit test %q must not use the `TestAcc` prefix (reserved for acceptance tests)", fn.name),
			})
		}
	}
	return findings
}

func isTerraformGoTestFile(path string) bool {
	return strings.HasPrefix(path, "mmv1/third_party/terraform/") && (strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_test.go.tmpl"))
}

func isTerraformServiceGoTestFile(path string) bool {
	return strings.HasPrefix(path, "mmv1/third_party/terraform/services/") && (strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_test.go.tmpl"))
}

func isTerraformPlainServiceGoTestFile(path string) bool {
	return strings.HasPrefix(path, "mmv1/third_party/terraform/services/") && strings.HasSuffix(path, "_test.go")
}

func stripGoLineComment(line string) string {
	if idx := strings.Index(line, "//"); idx != -1 {
		return line[:idx]
	}
	return line
}

// hasGoComment reports whether lines[idx] has an inline `//` comment or one of
// the two preceding non-blank lines in the hunk is a Go comment.
func hasGoComment(lines []diff.Line, idx int) bool {
	line := lines[idx].Text
	if c := strings.Index(line, "//"); c != -1 && strings.TrimSpace(line[c+2:]) != "" {
		return true
	}
	checked := 0
	for i := idx - 1; i >= 0 && checked < 2; i-- {
		t := strings.TrimSpace(lines[i].Text)
		if t == "" {
			continue
		}
		checked++
		if strings.HasPrefix(t, "//") && strings.TrimSpace(strings.TrimPrefix(t, "//")) != "" {
			return true
		}
		if strings.HasPrefix(t, "/*") || strings.HasSuffix(t, "*/") {
			return true
		}
	}
	return false
}

func extractGoFuncBody(fileContent, funcName string) string {
	re := regexp.MustCompile(`(?m)^func\s+` + regexp.QuoteMeta(funcName) + `\s*\(`)
	loc := re.FindStringIndex(fileContent)
	if loc == nil {
		return ""
	}
	rest := fileContent[loc[0]:]
	nextFunc := regexp.MustCompile(`(?m)\nfunc\s+`).FindStringIndex(rest[1:])
	if nextFunc != nil {
		return rest[:nextFunc[0]+1]
	}
	return rest
}
