package cmd

import (
	"bytes"
	"testing"

	"github.com/GoogleCloudPlatform/magic-modules/tools/template-check/mmv1lint"
)

func TestAppendUntrackedFileDiff(t *testing.T) {
	var buf bytes.Buffer
	appendUntrackedFileDiff(&buf, "mmv1/products/foo/Bar.yaml", []byte("enum_values:\n  - MODE_UNSPECIFIED\n"))

	findings, err := mmv1lint.CheckDiff(&buf, "")
	if err != nil {
		t.Fatalf("CheckDiff error: %v", err)
	}
	if len(findings) != 1 || findings[0].Rule != "unspecified-enum" {
		t.Fatalf("got %+v, want 1 unspecified-enum finding", findings)
	}

	// Also verify compatibility with CheckLegacyApiaryDiff.
	var apiaryBuf bytes.Buffer
	appendUntrackedFileDiff(&apiaryBuf, "mmv1/third_party/terraform/services/compute/x.go", []byte("import \"google.golang.org/api/compute/v1\"\n"))
	matches, err := CheckLegacyApiaryDiff(&apiaryBuf)
	if err != nil {
		t.Fatalf("CheckLegacyApiaryDiff error: %v", err)
	}
	if len(matches) != 1 {
		t.Fatalf("got %+v, want 1 legacy apiary match", matches)
	}
}
