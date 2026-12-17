package mmv1lint

import (
	"strings"
	"testing"
)

func TestRedundantConfigPathRule(t *testing.T) {
	tests := []struct {
		name           string
		file           ChangedFile
		wantCount      int
		wantLines      []int
		wantMsgContain string
	}{
		{
			name: "flags sample-level default config_path with unnamed steps",
			file: ChangedFile{
				Path: "mmv1/products/networkmanagement/OrganizationVpcFlowLogsConfig.yaml",
				After: []byte(`name: OrganizationVpcFlowLogsConfig
samples:
  - name: network_management_org_vpc_flow_logs_config_basic
    primary_resource_id: org-test
    config_path: templates/terraform/samples/services/networkmanagement/network_management_org_vpc_flow_logs_config_basic.tf.tmpl
    steps:
      - vars:
          connection_logging: null
      - vars:
          connection_logging: CONNECTION_LOGGING_ENABLED
`),
			},
			wantCount:      1,
			wantLines:      []int{5},
			wantMsgContain: "unnamed steps inherit `sample.name`",
		},
		{
			name: "flags sample-level default config_path on 0-step shorthand sample",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget_basic
    primary_resource_id: default
    config_path: 'templates/terraform/samples/services/example/example_widget_basic.tf.tmpl'
`),
			},
			wantCount:      1,
			wantLines:      []int{5},
			wantMsgContain: "MMv1 already defaults",
		},
		{
			name: "allows sample-level config_path when differently named step inherits it",
			file: ChangedFile{
				Path: "mmv1/products/bigquery/Dataset.yaml",
				After: []byte(`name: Dataset
samples:
  - name: bigquery_dataset_linked_dataset
    primary_resource_id: linked_dataset
    config_path: templates/terraform/samples/services/bigquery/bigquery_dataset_linked_dataset.tf.tmpl
    steps:
      - name: bigquery_dataset_linked_dataset
        vars:
          description: initial
      - name: bigquery_dataset_linked_dataset_update
        vars:
          description: updated
`),
			},
			wantCount: 0,
		},
		{
			name: "flags sample-level default config_path when differently named step sets its own config_path",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget_basic
    primary_resource_id: default
    config_path: templates/terraform/samples/services/example/example_widget_basic.tf.tmpl
    steps:
      - vars:
          mode: A
      - name: example_widget_other
        config_path: templates/terraform/samples/services/example/custom_shared.tf.tmpl
`),
			},
			wantCount:      1,
			wantLines:      []int{5},
			wantMsgContain: "MMv1 already defaults",
		},
		{
			name: "flags step-level default config_path when no sample config_path is set",
			file: ChangedFile{
				Path: "mmv1/products/ces/Tool.yaml",
				After: []byte(`name: Tool
samples:
  - name: ces_tool_widget
    primary_resource_id: default
    steps:
      - name: ces_tool_widget_service_directory
        config_path: "templates/terraform/samples/services/ces/ces_tool_widget_service_directory.tf.tmpl"
      - name: ces_tool_widget_service_directory_update
        config_path: "templates/terraform/samples/services/ces/ces_tool_widget_service_directory.tf.tmpl"
`),
			},
			wantCount:      1,
			wantLines:      []int{7},
			wantMsgContain: "MMv1 already defaults",
		},
		{
			name: "flags step-level default config_path on unnamed step",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget_basic
    primary_resource_id: default
    steps:
      - config_path: templates/terraform/samples/services/example/example_widget_basic.tf.tmpl
`),
			},
			wantCount:      1,
			wantLines:      []int{6},
			wantMsgContain: "MMv1 already defaults",
		},
		{
			name: "flags step-level config_path duplicating non-redundant parent sample config_path",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget_full
    primary_resource_id: default
    config_path: templates/terraform/samples/services/example/example_widget_shared.tf.tmpl
    steps:
      - name: example_widget_full
        config_path: templates/terraform/samples/services/example/example_widget_shared.tf.tmpl
      - name: example_widget_update
`),
			},
			wantCount:      1,
			wantLines:      []int{8},
			wantMsgContain: "inherit `config_path` from the parent sample",
		},
		{
			name: "allows step-level config_path overriding non-default sample config_path back to default",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget_full
    primary_resource_id: default
    config_path: templates/terraform/samples/services/example/example_widget_shared.tf.tmpl
    steps:
      - name: example_widget_full
        config_path: templates/terraform/samples/services/example/example_widget_full.tf.tmpl
      - name: example_widget_update
`),
			},
			wantCount: 0,
		},
		{
			name: "allows cross-product config_path override",
			file: ChangedFile{
				Path: "mmv1/products/iap/TunnelInstance.yaml",
				After: []byte(`name: TunnelInstance
samples:
  - name: instance_basic
    primary_resource_id: default
    steps:
      - name: instance_basic
        config_path: templates/terraform/samples/services/compute/instance_basic.tf.tmpl
`),
			},
			wantCount: 0,
		},
		{
			name: "flags both sample and unnamed step when both repeat default config_path",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget_basic
    primary_resource_id: default
    config_path: templates/terraform/samples/services/example/example_widget_basic.tf.tmpl
    steps:
      - config_path: templates/terraform/samples/services/example/example_widget_basic.tf.tmpl
`),
			},
			wantCount: 2,
			wantLines: []int{5, 7},
		},
		{
			name: "keeps step config_path when sample default config_path is unused due to renamed step override",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget_basic
    primary_resource_id: default
    config_path: templates/terraform/samples/services/example/example_widget_basic.tf.tmpl
    steps:
      - name: example_widget_other
        config_path: templates/terraform/samples/services/example/example_widget_basic.tf.tmpl
`),
			},
			wantCount: 1,
			wantLines: []int{5},
		},
		{
			name: "ignores pre-existing redundant config_path when untouched",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				Before: []byte(`name: Widget
samples:
  - name: example_widget_basic
    primary_resource_id: default
    config_path: templates/terraform/samples/services/example/example_widget_basic.tf.tmpl
`),
				After: []byte(`name: Widget
samples:
  - name: example_widget_basic
    primary_resource_id: default
    config_path: templates/terraform/samples/services/example/example_widget_basic.tf.tmpl
properties:
  - name: extra
    type: String
`),
			},
			wantCount: 0,
		},
		{
			name: "flags newly added redundant config_path in file with pre-existing one",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				Before: []byte(`name: Widget
samples:
  - name: example_widget_basic
    primary_resource_id: default
    config_path: templates/terraform/samples/services/example/example_widget_basic.tf.tmpl
`),
				After: []byte(`name: Widget
samples:
  - name: example_widget_basic
    primary_resource_id: default
    config_path: templates/terraform/samples/services/example/example_widget_basic.tf.tmpl
  - name: example_widget_full
    primary_resource_id: default
    config_path: templates/terraform/samples/services/example/example_widget_full.tf.tmpl
`),
			},
			wantCount: 1,
			wantLines: []int{8},
		},
		{
			name: "ignores non-product YAML path",
			file: ChangedFile{
				Path: "tools/something/Widget.yaml",
				After: []byte(`samples:
  - name: example_widget_basic
    config_path: templates/terraform/samples/services/something/example_widget_basic.tf.tmpl
`),
			},
			wantCount: 0,
		},
		{
			name: "ignores YAML directly under mmv1/products without package dir",
			file: ChangedFile{
				Path: "mmv1/products/Widget.yaml",
				After: []byte(`samples:
  - name: example_widget_basic
    config_path: templates/terraform/samples/services/products/example_widget_basic.tf.tmpl
`),
			},
			wantCount: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			findings, err := checkRedundantConfigPath([]ChangedFile{tc.file})
			if err != nil {
				t.Fatalf("checkRedundantConfigPath() unexpected error: %v", err)
			}
			if len(findings) != tc.wantCount {
				t.Fatalf("got %d findings, want %d: %+v", len(findings), tc.wantCount, findings)
			}
			for i, f := range findings {
				if f.Rule != redundantConfigPathRuleName {
					t.Errorf("finding[%d].Rule = %q, want %q", i, f.Rule, redundantConfigPathRuleName)
				}
				if i < len(tc.wantLines) && f.LineNum != tc.wantLines[i] {
					t.Errorf("finding[%d].LineNum = %d, want %d", i, f.LineNum, tc.wantLines[i])
				}
				if tc.wantMsgContain != "" && !strings.Contains(f.Message, tc.wantMsgContain) {
					t.Errorf("finding[%d].Message = %q, want substring %q", i, f.Message, tc.wantMsgContain)
				}
			}
		})
	}
}
