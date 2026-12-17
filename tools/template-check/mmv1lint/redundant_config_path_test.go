package mmv1lint

import (
	"strings"
	"testing"
)

func TestRedundantConfigPathRule(t *testing.T) {
	tests := []struct {
		name      string
		file      ChangedFile
		wantLines []int
		wantMsgs  []string // substring expected in each finding's message
	}{
		{
			name: "flags sample-level config_path matching the default",
			file: ChangedFile{
				Path: "mmv1/products/networkmanagement/OrganizationVpcFlowLogsConfig.yaml",
				After: []byte(`name: OrganizationVpcFlowLogsConfig
samples:
  - name: network_management_org_vpc_flow_logs_config_basic
    primary_resource_id: org-test
    config_path: templates/terraform/samples/services/networkmanagement/network_management_org_vpc_flow_logs_config_basic.tf.tmpl
`),
			},
			wantLines: []int{5},
			wantMsgs:  []string{"matches the default `templates/terraform/samples/services/networkmanagement/network_management_org_vpc_flow_logs_config_basic.tf.tmpl`"},
		},
		{
			name: "flags quoted step config_path matching the default for the step name",
			file: ChangedFile{
				Path: "mmv1/products/apigee/Instance.yaml",
				After: []byte(`name: Instance
samples:
  - name: apigee_instance_basic
    steps:
      - name: apigee_instance_basic
      - name: apigee_instance_basic_update
        config_path: 'templates/terraform/samples/services/apigee/apigee_instance_basic_update.tf.tmpl'
`),
			},
			wantLines: []int{7},
			wantMsgs:  []string{"matches the default"},
		},
		{
			name: "flags unnamed step config_path matching the default for the sample name",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yml",
				After: []byte(`name: Widget
samples:
  - name: example_widget_update
    steps:
      - config_path: templates/terraform/samples/services/example/example_widget_update.tf.tmpl
        vars:
          description: initial
      - vars:
          description: updated
`),
			},
			wantLines: []int{5},
			wantMsgs:  []string{"matches the default"},
		},
		{
			name: "allows config_path that reuses another template",
			file: ChangedFile{
				Path: "mmv1/products/apigee/Instance.yaml",
				After: []byte(`name: Instance
samples:
  - name: apigee_instance_cidr_range
    config_path: templates/terraform/samples/services/apigee/apigee_instance_basic.tf.tmpl
  - name: apigee_instance_ip_range
    steps:
      - name: apigee_instance_ip_range
        config_path: templates/terraform/samples/services/apigee/apigee_instance_basic.tf.tmpl
`),
			},
		},
		{
			name: "allows config_path in another product's samples directory",
			file: ChangedFile{
				Path: "mmv1/products/servicedirectory/Endpoint.yaml",
				After: []byte(`name: Endpoint
samples:
  - name: shared_basic
    config_path: templates/terraform/samples/services/compute/shared_basic.tf.tmpl
`),
			},
		},
		{
			name: "flags step config_path repeating a needed sample-level config_path",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget_full
    config_path: templates/terraform/samples/services/example/example_widget_shared.tf.tmpl
    steps:
      - name: example_widget_full
      - name: example_widget_update
        config_path: templates/terraform/samples/services/example/example_widget_shared.tf.tmpl
`),
			},
			wantLines: []int{8},
			wantMsgs:  []string{"repeats the sample-level `config_path`"},
		},
		{
			name: "allows step config_path matching its default when it overrides the sample-level config_path",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget_full
    config_path: templates/terraform/samples/services/example/example_widget_shared.tf.tmpl
    steps:
      - name: example_widget_full
      - name: example_widget_update
        config_path: templates/terraform/samples/services/example/example_widget_update.tf.tmpl
`),
			},
		},
		{
			name: "flags sample-level config_path that every step overrides",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget
    config_path: templates/terraform/samples/services/example/example_widget_shared.tf.tmpl
    steps:
      - name: example_widget_create
        config_path: templates/terraform/samples/services/example/example_widget_a.tf.tmpl
      - name: example_widget_update
        config_path: templates/terraform/samples/services/example/example_widget_b.tf.tmpl
`),
			},
			wantLines: []int{4},
			wantMsgs:  []string{"every step sets its own `config_path`"},
		},
		{
			name: "flags sample-level and step config_path that both match the default",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget
    config_path: templates/terraform/samples/services/example/example_widget.tf.tmpl
    steps:
      - vars:
          enabled: 'true'
      - config_path: templates/terraform/samples/services/example/example_widget.tf.tmpl
        vars:
          enabled: 'false'
`),
			},
			wantLines: []int{4, 8},
			wantMsgs:  []string{"matches the default", "matches the default"},
		},
		{
			name: "keeps sample-level config_path that a repeating step still needs",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget
    config_path: templates/terraform/samples/services/example/example_widget.tf.tmpl
    steps:
      - name: example_widget
      - name: example_widget_update
        config_path: templates/terraform/samples/services/example/example_widget.tf.tmpl
`),
			},
			wantLines: []int{8},
			wantMsgs:  []string{"repeats the sample-level `config_path`"},
		},
		{
			name: "treats an empty sample-level config_path as unset",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				After: []byte(`name: Widget
samples:
  - name: example_widget
    config_path: ''
    steps:
      - config_path: templates/terraform/samples/services/example/example_widget.tf.tmpl
`),
			},
			wantLines: []int{6},
			wantMsgs:  []string{"matches the default"},
		},
		{
			name: "ignores pre-existing redundant config_path when untouched",
			file: ChangedFile{
				Path: "mmv1/products/alloydb/Instance.yaml",
				Before: []byte(`name: Instance
samples:
  - name: alloydb_instance_basic
    config_path: templates/terraform/samples/services/alloydb/alloydb_instance_basic.tf.tmpl
`),
				After: []byte(`name: Instance
samples:
  - name: alloydb_instance_basic
    config_path: templates/terraform/samples/services/alloydb/alloydb_instance_basic.tf.tmpl
  - name: alloydb_instance_psc
`),
			},
		},
		{
			name: "flags newly added redundant config_path even when file has a pre-existing one",
			file: ChangedFile{
				Path: "mmv1/products/alloydb/Instance.yaml",
				Before: []byte(`name: Instance
samples:
  - name: alloydb_instance_basic
    config_path: templates/terraform/samples/services/alloydb/alloydb_instance_basic.tf.tmpl
`),
				After: []byte(`name: Instance
samples:
  - name: alloydb_instance_basic
    config_path: templates/terraform/samples/services/alloydb/alloydb_instance_basic.tf.tmpl
  - name: alloydb_instance_psc
    config_path: templates/terraform/samples/services/alloydb/alloydb_instance_psc.tf.tmpl
`),
			},
			wantLines: []int{6},
			wantMsgs:  []string{"matches the default"},
		},
		{
			name: "flags existing step config_path made redundant by removing the sample-level config_path",
			file: ChangedFile{
				Path: "mmv1/products/example/Widget.yaml",
				Before: []byte(`name: Widget
samples:
  - name: example_widget
    config_path: templates/terraform/samples/services/example/example_widget_shared.tf.tmpl
    steps:
      - name: example_widget_create
      - name: example_widget
        config_path: templates/terraform/samples/services/example/example_widget.tf.tmpl
`),
				After: []byte(`name: Widget
samples:
  - name: example_widget
    steps:
      - name: example_widget
        config_path: templates/terraform/samples/services/example/example_widget.tf.tmpl
`),
			},
			wantLines: []int{6},
			wantMsgs:  []string{"matches the default"},
		},
		{
			name: "ignores non-product YAML path",
			file: ChangedFile{
				Path: "tools/something/config.yaml",
				After: []byte(`samples:
  - name: something_basic
    config_path: templates/terraform/samples/services/something/something_basic.tf.tmpl
`),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			findings, err := checkRedundantConfigPath([]ChangedFile{tc.file})
			if err != nil {
				t.Fatalf("checkRedundantConfigPath() unexpected error: %v", err)
			}
			if len(findings) != len(tc.wantLines) {
				t.Fatalf("got %d findings, want %d: %+v", len(findings), len(tc.wantLines), findings)
			}
			for i, f := range findings {
				if f.Rule != redundantConfigPathRuleName {
					t.Errorf("finding[%d].Rule = %q, want %q", i, f.Rule, redundantConfigPathRuleName)
				}
				if f.LineNum != tc.wantLines[i] {
					t.Errorf("finding[%d].LineNum = %d, want %d", i, f.LineNum, tc.wantLines[i])
				}
				if !strings.Contains(f.Line, "config_path:") {
					t.Errorf("finding[%d].Line = %q, want the config_path line", i, f.Line)
				}
				if !strings.Contains(f.Message, tc.wantMsgs[i]) {
					t.Errorf("finding[%d].Message = %q, want substring %q", i, f.Message, tc.wantMsgs[i])
				}
			}
		})
	}
}
