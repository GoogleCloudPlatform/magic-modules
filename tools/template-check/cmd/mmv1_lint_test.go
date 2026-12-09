package cmd

import (
	"bytes"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint"
)

func TestFormatMmv1LintFindings(t *testing.T) {
	findings := []mmv1lint.Finding{
		{
			Rule:    "example-rule",
			File:    "mmv1/products/foo/Bar.yaml",
			LineNum: 42,
			Line:    "    bad_field: true",
			Message: "example message",
		},
		{
			Rule:    "another-rule",
			File:    "mmv1/products/foo/Bar.yaml",
			LineNum: 0,
			Line:    "      - 'VALUE'",
			Message: "missing line number",
		},
	}

	var localBuf bytes.Buffer
	formatMmv1LintFindings(&localBuf, findings, false)
	wantLocal := "[example-rule] mmv1/products/foo/Bar.yaml:42: example message\n" +
		"  bad_field: true\n" +
		"[another-rule] mmv1/products/foo/Bar.yaml: missing line number\n" +
		"  - 'VALUE'\n"
	if localBuf.String() != wantLocal {
		t.Errorf("local output mismatch:\ngot:\n%s\nwant:\n%s", localBuf.String(), wantLocal)
	}

	var ghaBuf bytes.Buffer
	formatMmv1LintFindings(&ghaBuf, findings, true)
	wantGHA := "::error file=mmv1/products/foo/Bar.yaml,line=42::[example-rule] example message\n" +
		"  bad_field: true\n" +
		"::error file=mmv1/products/foo/Bar.yaml::[another-rule] missing line number\n" +
		"  - 'VALUE'\n"
	if ghaBuf.String() != wantGHA {
		t.Errorf("GHA output mismatch:\ngot:\n%s\nwant:\n%s", ghaBuf.String(), wantGHA)
	}
}
