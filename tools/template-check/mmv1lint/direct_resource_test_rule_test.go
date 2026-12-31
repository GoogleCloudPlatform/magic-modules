package mmv1lint

import (
	"strings"
	"testing"
)

func TestDirectResourceTestRule(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		file     ChangedFile
		wantLen  int
		wantLine int
		wantMsg  string
	}{
		{
			name: "flags added resource.Test in service test",
			file: ChangedFile{
				Path: "mmv1/third_party/terraform/services/compute/resource_compute_foo_test.go",
				After: []byte(`package compute_test

import (
	"testing"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccComputeFoo_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{})
}
`),
			},
			wantLen:  1,
			wantLine: 9,
			wantMsg:  "acctest.VcrTest",
		},
		{
			name: "flags added resource.ParallelTest with import alias",
			file: ChangedFile{
				Path: "mmv1/third_party/terraform/services/compute/resource_compute_foo_test.go",
				After: []byte(`package compute_test

import (
	"testing"
	tfres "github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccComputeFoo_parallel(t *testing.T) {
	tfres.ParallelTest(t, tfres.TestCase{})
}
`),
			},
			wantLen:  1,
			wantLine: 9,
			wantMsg:  "resource.ParallelTest",
		},
		{
			name: "flags added resource.Test in tmpl test file",
			file: ChangedFile{
				Path: "mmv1/third_party/terraform/services/compute/resource_compute_foo_test.go.tmpl",
				After: []byte(`package compute_test

import (
	"testing"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

{{- if ne $.TargetVersionName "ga" }}
func TestAccComputeFoo_beta(t *testing.T) {
	resource.Test(t, resource.TestCase{})
}
{{- end }}
`),
			},
			wantLen:  1,
			wantLine: 10,
			wantMsg:  "acctest.VcrTest",
		},
		{
			name: "allows acctest.VcrTest",
			file: ChangedFile{
				Path: "mmv1/third_party/terraform/services/compute/resource_compute_foo_test.go",
				After: []byte(`package compute_test

import (
	"testing"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-provider-google/google/acctest"
)

func TestAccComputeFoo_basic(t *testing.T) {
	acctest.VcrTest(t, resource.TestCase{})
}
`),
			},
			wantLen: 0,
		},
		{
			name: "allows resource.UnitTest",
			file: ChangedFile{
				Path: "mmv1/third_party/terraform/functions/provider_functions_test.go",
				After: []byte(`package functions_test

import (
	"testing"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestProviderFunction(t *testing.T) {
	resource.UnitTest(t, resource.TestCase{})
}
`),
			},
			wantLen: 0,
		},
		{
			name: "ignores preexisting direct resource.Test",
			file: ChangedFile{
				Path: "mmv1/third_party/terraform/services/compute/resource_compute_foo_test.go",
				Before: []byte(`package compute_test

import (
	"testing"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccComputeFoo_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{})
}
`),
				After: []byte(`package compute_test

import (
	"testing"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// comment added
func TestAccComputeFoo_basic(t *testing.T) {
	resource.Test(t, resource.TestCase{})
}
`),
			},
			wantLen: 0,
		},
		{
			name: "ignores non-test file vcr_utils.go",
			file: ChangedFile{
				Path: "mmv1/third_party/terraform/acctest/vcr_utils.go",
				After: []byte(`package acctest

import (
	"testing"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func VcrTest(t *testing.T, c resource.TestCase) {
	resource.Test(t, c)
}
`),
			},
			wantLen: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			findings, err := runRules([]Rule{directResourceTestRule}, []ChangedFile{tc.file})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(findings) != tc.wantLen {
				t.Fatalf("got %d findings, want %d: %+v", len(findings), tc.wantLen, findings)
			}
			if tc.wantLen > 0 {
				if findings[0].LineNum != tc.wantLine {
					t.Errorf("LineNum = %d, want %d", findings[0].LineNum, tc.wantLine)
				}
				if !strings.Contains(findings[0].Message, tc.wantMsg) {
					t.Errorf("Message = %q, want substring %q", findings[0].Message, tc.wantMsg)
				}
			}
		})
	}
}
