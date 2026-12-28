package mmv1lint

import (
	"strings"
	"testing"
)

func TestExactVersionBetaRule(t *testing.T) {
	tests := []struct {
		name      string
		file      ChangedFile
		wantCount int
		wantLines []int
	}{
		{
			name: "flags newly added exact_version beta",
			file: ChangedFile{
				Path: "mmv1/products/servicedirectory/Endpoint.yaml",
				After: []byte(`name: Endpoint
properties:
  - name: metadata
    type: KeyValuePairs
    exact_version: beta
`),
			},
			wantCount: 1,
			wantLines: []int{5},
		},
		{
			name: "flags quoted and case-variant beta in nested property",
			file: ChangedFile{
				Path: "mmv1/products/example/Resource.yml",
				After: []byte(`name: Resource
properties:
  - name: parent
    type: NestedObject
    properties:
      - name: child
        type: String
        exact_version: 'Beta'
`),
			},
			wantCount: 1,
			wantLines: []int{8},
		},
		{
			name: "allows exact_version ga and min_version beta",
			file: ChangedFile{
				Path: "mmv1/products/servicedirectory/Endpoint.yaml",
				After: []byte(`name: Endpoint
properties:
  - name: metadata
    type: KeyValuePairs
    api_name: annotations
    exact_version: ga
  - name: metadata
    type: KeyValuePairs
    min_version: beta
`),
			},
			wantCount: 0,
		},
		{
			name: "ignores pre-existing exact_version beta when untouched",
			file: ChangedFile{
				Path: "mmv1/products/servicedirectory/Service.yaml",
				Before: []byte(`name: Service
properties:
  - name: metadata
    type: KeyValuePairs
    exact_version: beta
`),
				After: []byte(`name: Service
properties:
  - name: metadata
    type: KeyValuePairs
    exact_version: beta
  - name: other
    type: String
`),
			},
			wantCount: 0,
		},
		{
			name: "flags newly added exact_version beta even when file has pre-existing one",
			file: ChangedFile{
				Path: "mmv1/products/servicedirectory/Service.yaml",
				Before: []byte(`name: Service
properties:
  - name: metadata
    type: KeyValuePairs
    exact_version: beta
`),
				After: []byte(`name: Service
properties:
  - name: metadata
    type: KeyValuePairs
    exact_version: beta
  - name: annotations
    type: KeyValuePairs
    exact_version: beta
`),
			},
			wantCount: 1,
			wantLines: []int{8},
		},
		{
			name: "flags exact_version beta introduced via YAML alias",
			file: ChangedFile{
				Path: "mmv1/products/example/Resource.yaml",
				After: []byte(`name: Resource
min_version: &ver beta
properties:
  - name: foo
    type: String
    exact_version: *ver
`),
			},
			wantCount: 1,
			wantLines: []int{6},
		},
		{
			name: "ignores non-product YAML path",
			file: ChangedFile{
				Path: "tools/something/config.yaml",
				After: []byte(`properties:
  - name: foo
    exact_version: beta
`),
			},
			wantCount: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			findings, err := checkExactVersionBeta([]ChangedFile{tc.file})
			if err != nil {
				t.Fatalf("checkExactVersionBeta() unexpected error: %v", err)
			}
			if len(findings) != tc.wantCount {
				t.Fatalf("got %d findings, want %d: %+v", len(findings), tc.wantCount, findings)
			}
			for i, f := range findings {
				if f.Rule != exactVersionBetaRuleName {
					t.Errorf("finding[%d].Rule = %q, want %q", i, f.Rule, exactVersionBetaRuleName)
				}
				if i < len(tc.wantLines) && f.LineNum != tc.wantLines[i] {
					t.Errorf("finding[%d].LineNum = %d, want %d", i, f.LineNum, tc.wantLines[i])
				}
				if !strings.Contains(f.Message, "min_version: beta") {
					t.Errorf("finding[%d].Message = %q, want guidance to use min_version: beta", i, f.Message)
				}
			}
		})
	}
}
