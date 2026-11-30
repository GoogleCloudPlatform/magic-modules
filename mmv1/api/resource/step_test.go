package resource_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
	"gopkg.in/yaml.v3"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

func TestStep_TestDependencies(t *testing.T) {
	cases := []struct {
		name                     string
		step                     resource.Step
		resourcePrefixServiceMap map[string]string
		want                     map[string]string
	}{
		{
			name: "empty",
			step: resource.Step{
				TestContextVars: map[string]string{},
				TestHCLText:     "",
			},
			resourcePrefixServiceMap: map[string]string{},
			want:                     map[string]string{},
		},
		{
			name: "compute bootstrapped",
			step: resource.Step{
				TestContextVars: map[string]string{
					"network": "compute.BootstrapSubnet",
				},
				TestHCLText: "",
			},
			resourcePrefixServiceMap: map[string]string{},
			want: map[string]string{
				"services/compute": "",
			},
		},
		{
			name: "kms bootstrapped",
			step: resource.Step{
				TestContextVars: map[string]string{
					"kms_key": "kms.BootstrapKMSKey",
				},
				TestHCLText: "",
			},
			resourcePrefixServiceMap: map[string]string{},
			want: map[string]string{
				"services/kms": "",
			},
		},
		{
			name: "servicenetworking bootstrapped",
			step: resource.Step{
				TestContextVars: map[string]string{
					"network_name": "servicenetworking.BootstrapSharedServiceNetworkingConnection",
				},
				TestHCLText: "",
			},
			resourcePrefixServiceMap: map[string]string{},
			want: map[string]string{
				"services/servicenetworking": "",
			},
		},
		{
			name: "hcl without prefixes",
			step: resource.Step{
				TestContextVars: map[string]string{},
				TestHCLText: `
resource "google_compute_instance" "foobar" {
}
resource "google_kms_crypto_key" "foobar" {
}`,
			},
			resourcePrefixServiceMap: map[string]string{},
			want:                     map[string]string{},
		},
		{
			name: "prefixes without hcl",
			step: resource.Step{
				TestContextVars: map[string]string{},
				TestHCLText:     "",
			},
			resourcePrefixServiceMap: map[string]string{
				"google_compute_": "services/compute",
				"google_kms_":     "services/kms",
			},
			want: map[string]string{},
		},
		{
			name: "hcl with prefixes",
			step: resource.Step{
				TestContextVars: map[string]string{},
				TestHCLText: `
resource "google_compute_instance" "foobar" {
}
resource "google_kms_crypto_key" "foobar" {
}`,
			},
			resourcePrefixServiceMap: map[string]string{
				"google_compute_": "services/compute",
				"google_kms_":     "services/kms",
			},
			want: map[string]string{
				"services/compute": "_",
				"services/kms":     "_",
			},
		},
		{
			name: "hcl with prefixes plus bootstrapped",
			step: resource.Step{
				TestContextVars: map[string]string{
					"network": "compute.BootstrapSubnet",
					"kms_key": "kms.BootstrapKMSKey",
				},
				TestHCLText: `
resource "google_compute_instance" "foobar" {
}
resource "google_kms_crypto_key" "foobar" {
}`,
			},
			resourcePrefixServiceMap: map[string]string{
				"google_compute_": "services/compute",
				"google_kms_":     "services/kms",
			},
			want: map[string]string{
				"services/compute": "",
				"services/kms":     "",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.step.TestDependencies(tc.resourcePrefixServiceMap)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("TestDependencies() mismatch (-want +got:\n%s", diff)
			}
		})
	}
}

func TestStep_SetHCLText_NullVars(t *testing.T) {
	t.Parallel()

	sysfs := fstest.MapFS{
		"templates/terraform/samples/services/appengine/sample.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_app_engine_standard_app_version" "{{$.PrimaryResourceId}}" {
  service        = "{{index $.ResourceIdVars "service_id"}}"
  vpc_egress     = "{{index $.Vars "vpc_egress"}}"
  egress_setting = "{{index $.Vars "egress_setting"}}"
  empty_str      = "{{index $.Vars "empty_str"}}"
  max_instances  = {{index $.Vars "max_instances"}}
  delete_service = {{index $.Vars "delete_service"}}
  tags           = ["primary", "{{index $.Vars "optional_tag"}}"]
  counts         = [1, {{index $.Vars "optional_count"}}]
}
`),
		},
	}

	rawYAML := `
- name: sample
  config_path: templates/terraform/samples/services/appengine/sample.tf.tmpl
  resource_id_vars:
    service_id: my-service
  vars:
    vpc_egress: "ALL_TRAFFIC"
    egress_setting: null
    empty_str: ""
    max_instances: 10
    delete_service: true
    optional_tag: "v1"
    optional_count: 2
- name: sample
  config_path: templates/terraform/samples/services/appengine/sample.tf.tmpl
  resource_id_vars:
    service_id: my-service
  vars:
    vpc_egress: ~
    egress_setting: "ALL_TRAFFIC"
    empty_str: ""
    max_instances: null
    delete_service: "null"
    optional_tag: null
    optional_count: ~
`

	var steps []*resource.Step
	if err := yaml.Unmarshal([]byte(rawYAML), &steps); err != nil {
		t.Fatalf("yaml.Unmarshal failed: %v", err)
	}
	if len(steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(steps))
	}

	for _, st := range steps {
		st.PrimaryResourceId = "primary"
		st.SetHCLText(sysfs)
		st.SetOiCSHCLText(sysfs)
	}

	wantTestHCL := `resource "google_app_engine_standard_app_version" "primary" {
  service        = "%{service_id}"
  vpc_egress     = "%{vpc_egress}"
  egress_setting = "%{egress_setting}"
  empty_str      = "%{empty_str}"
  max_instances  = %{max_instances}
  delete_service = %{delete_service}
  tags           = ["primary", "%{optional_tag}"]
  counts         = [1, %{optional_count}]
}
`

	// Step 0: vpc_egress="ALL_TRAFFIC", egress_setting=null, empty_str="", max_instances=10, delete_service=true, optional_tag="v1", optional_count=2
	wantStep0Context := map[string]string{
		"service_id":     `"tf-test-my-service"+randomSuffix`,
		"vpc_egress":     `"ALL_TRAFFIC"`,
		"egress_setting": "nil",
		"empty_str":      `""`,
		"max_instances":  "10",
		"delete_service": "true",
		"optional_tag":   `"v1"`,
		"optional_count": "2",
	}
	wantStep0Doc := `resource "google_app_engine_standard_app_version" "primary" {
  service        = "my-service"
  vpc_egress     = "ALL_TRAFFIC"
  empty_str      = ""
  max_instances  = 10
  delete_service = true
  tags           = ["primary", "v1"]
  counts         = [1, 2]
}
`
	wantStep0OiCS := `resource "google_app_engine_standard_app_version" "primary" {
  service        = "my-service-${local.name_suffix}"
  vpc_egress     = "ALL_TRAFFIC"
  empty_str      = ""
  max_instances  = 10
  delete_service = true
  tags           = ["primary", "v1"]
  counts         = [1, 2]
}
`

	if diff := cmp.Diff(wantStep0Context, steps[0].TestContextVars); diff != "" {
		t.Errorf("Step 0 TestContextVars mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantTestHCL, steps[0].TestHCLText); diff != "" {
		t.Errorf("Step 0 TestHCLText mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantStep0Doc, steps[0].DocumentationHCLText); diff != "" {
		t.Errorf("Step 0 DocumentationHCLText mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantStep0OiCS, steps[0].OicsHCLText); diff != "" {
		t.Errorf("Step 0 OicsHCLText mismatch (-want +got):\n%s", diff)
	}

	// Step 1: vpc_egress=null (~), egress_setting="ALL_TRAFFIC", empty_str="", max_instances=null, delete_service="null", optional_tag=null, optional_count=null (~)
	wantStep1Context := map[string]string{
		"service_id":     `"tf-test-my-service"+randomSuffix`,
		"vpc_egress":     "nil",
		"egress_setting": `"ALL_TRAFFIC"`,
		"empty_str":      `""`,
		"max_instances":  "nil",
		"delete_service": "nil",
		"optional_tag":   "nil",
		"optional_count": "nil",
	}
	wantStep1Doc := `resource "google_app_engine_standard_app_version" "primary" {
  service        = "my-service"
  egress_setting = "ALL_TRAFFIC"
  empty_str      = ""
  tags           = ["primary", null]
  counts         = [1, null]
}
`
	wantStep1OiCS := `resource "google_app_engine_standard_app_version" "primary" {
  service        = "my-service-${local.name_suffix}"
  egress_setting = "ALL_TRAFFIC"
  empty_str      = ""
  tags           = ["primary", null]
  counts         = [1, null]
}
`

	if diff := cmp.Diff(wantStep1Context, steps[1].TestContextVars); diff != "" {
		t.Errorf("Step 1 TestContextVars mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantTestHCL, steps[1].TestHCLText); diff != "" {
		t.Errorf("Step 1 TestHCLText mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantStep1Doc, steps[1].DocumentationHCLText); diff != "" {
		t.Errorf("Step 1 DocumentationHCLText mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantStep1OiCS, steps[1].OicsHCLText); diff != "" {
		t.Errorf("Step 1 OicsHCLText mismatch (-want +got):\n%s", diff)
	}
}

func TestStep_Validate_UnusedVars(t *testing.T) {
	t.Parallel()

	sysfs := fstest.MapFS{
		"templates/terraform/samples/services/pubsub/used.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_pubsub_topic" "{{$.PrimaryResourceId}}" {
  name    = "{{index $.ResourceIdVars "topic_name"}}"
  project = "{{index $.TestEnvVars "project"}}"
  labels = {
    env = "{{index $.Vars "env"}}"
  }
  source = "path/to/index.zip"
}
`),
		},
	}

	t.Run("all variables used passes validation", func(t *testing.T) {
		t.Parallel()
		st := &resource.Step{
			Name:       "used",
			ConfigPath: "templates/terraform/samples/services/pubsub/used.tf.tmpl",
			ResourceIdVars: map[string]string{
				"topic_name": "my-topic",
			},
			Vars: resource.StepVars{
				"env": "dev",
			},
			TestEnvVars: map[string]string{
				"project":          "PROJECT_NAME",
				"consumer_project": "PROJECT_NAME",
			},
			TestVarsOverrides: map[string]string{
				"topic_name": `"custom-topic"`,
				"zip_path":   `"./test-fixtures/index.zip"`,
			},
			OicsVarsOverrides: map[string]string{
				"env": "oics-dev",
			},
		}
		st.PrimaryResourceId = "primary"
		st.SetHCLText(sysfs)
		st.IamHCLText = `consumer_project = "%{consumer_project}"`

		if errs := st.Validate("Topic", "pubsub_topic_used"); len(errs) != 0 {
			t.Errorf("Validate() returned unexpected errors: %v", errs)
		}
	})

	t.Run("unused variables across maps fail validation", func(t *testing.T) {
		t.Parallel()
		st := &resource.Step{
			Name:       "used",
			ConfigPath: "templates/terraform/samples/services/pubsub/used.tf.tmpl",
			ResourceIdVars: map[string]string{
				"topic_name": "my-topic",
				"unused_id":  "unused",
				"paired_id":  "paired",
			},
			Vars: resource.StepVars{
				"env":        "dev",
				"unused_var": "val",
			},
			TestEnvVars: map[string]string{
				"project":    "PROJECT_NAME",
				"unused_env": "ORG_ID",
			},
			TestVarsOverrides: map[string]string{
				"unused_override": `"val"`,
				"paired_id":       `"val"`,
			},
			OicsVarsOverrides: map[string]string{
				"orphan_oics": "val",
				"paired_id":   "val",
			},
		}
		st.PrimaryResourceId = "primary"
		st.SetHCLText(sysfs)

		errs := st.Validate("Topic", "pubsub_topic_unused")
		got := make([]string, len(errs))
		for i, err := range errs {
			got[i] = err.Error()
		}
		want := []string{
			`unused variable "orphan_oics" in 'oics_vars_overrides' (not defined in 'vars' or 'resource_id_vars') for step "used" in sample "pubsub_topic_unused" of resource "Topic"`,
			`unused variable "unused_var" in 'vars' for step "used" in sample "pubsub_topic_unused" of resource "Topic"`,
			`unused variable "paired_id" in 'resource_id_vars' for step "used" in sample "pubsub_topic_unused" of resource "Topic"`,
			`unused variable "unused_id" in 'resource_id_vars' for step "used" in sample "pubsub_topic_unused" of resource "Topic"`,
			`unused variable "unused_env" in 'test_env_vars' for step "used" in sample "pubsub_topic_unused" of resource "Topic"`,
			`unused variable "paired_id" in 'test_vars_overrides' for step "used" in sample "pubsub_topic_unused" of resource "Topic"`,
			`unused variable "unused_override" in 'test_vars_overrides' for step "used" in sample "pubsub_topic_unused" of resource "Topic"`,
			`unused variable "paired_id" in 'oics_vars_overrides' for step "used" in sample "pubsub_topic_unused" of resource "Topic"`,
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Validate() errors mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("unloaded step skips template usage checks", func(t *testing.T) {
		t.Parallel()
		st := &resource.Step{
			Name:       "beta_only_step",
			MinVersion: "beta",
			ResourceIdVars: map[string]string{
				"topic_name": "my-topic",
			},
			Vars: resource.StepVars{
				"env": "dev",
			},
			TestEnvVars: map[string]string{
				"project": "PROJECT_NAME",
			},
			TestVarsOverrides: map[string]string{
				"topic_name": `"custom"`,
			},
		}
		if errs := st.Validate("Topic", "pubsub_topic_beta"); len(errs) != 0 {
			t.Errorf("Validate() on unloaded step returned unexpected errors: %v", errs)
		}
	})
}

func TestStep_TestStepSlug(t *testing.T) {
	t.Parallel()

	st := &resource.Step{Name: "pubsub_topic_basic"}
	if got, want := st.TestStepSlug("Pubsub", "Topic"), "PubsubTopic_pubsubTopicBasicExample"; got != want {
		t.Errorf("TestStepSlug() = %q, want %q", got, want)
	}

	st.StepSlug = "pubsub_topic_exhaustive_step2"
	if got, want := st.TestStepSlug("Pubsub", "Topic"), "PubsubTopic_pubsubTopicExhaustiveStep2Example"; got != want {
		t.Errorf("TestStepSlug() with StepSlug = %q, want %q", got, want)
	}
}

func TestStep_ExecuteTemplate_StrictIndexAndMissingKey(t *testing.T) {
	t.Parallel()

	sysfs := fstest.MapFS{
		"templates/missing_var.tf.tmpl": &fstest.MapFile{
			Data: []byte(`name = "{{printf "%s" (index $.Vars "missing_key")}}"`),
		},
		"templates/missing_dot_key.tf.tmpl": &fstest.MapFile{
			Data: []byte(`name = "{{$.Vars.missing_key}}"`),
		},
		"templates/nil_map.tf.tmpl": &fstest.MapFile{
			Data: []byte(`name = "{{index $.ResourceIdVars "id"}}"`),
		},
	}

	t.Run("nested index on missing Vars key returns error", func(t *testing.T) {
		t.Parallel()
		st := &resource.Step{
			Name:       "s",
			ConfigPath: "templates/missing_var.tf.tmpl",
			Vars:       resource.StepVars{"present": "ok"},
		}
		_, err := st.ExecuteTemplate(sysfs)
		if err == nil || !strings.Contains(err.Error(), `map has no entry for key "missing_key"`) {
			t.Errorf("ExecuteTemplate() err = %v, want missing_key error", err)
		}
	})

	t.Run("dot lookup on missing map key returns error via missingkey=error", func(t *testing.T) {
		t.Parallel()
		st := &resource.Step{
			Name:       "s",
			ConfigPath: "templates/missing_dot_key.tf.tmpl",
			Vars:       resource.StepVars{"present": "ok"},
		}
		_, err := st.ExecuteTemplate(sysfs)
		if err == nil || !strings.Contains(err.Error(), `map has no entry for key "missing_key"`) {
			t.Errorf("ExecuteTemplate() err = %v, want missing_key error", err)
		}
	})

	t.Run("index on nil map returns error", func(t *testing.T) {
		t.Parallel()
		st := &resource.Step{
			Name:       "s",
			ConfigPath: "templates/nil_map.tf.tmpl",
		}
		_, err := st.ExecuteTemplate(sysfs)
		if err == nil || !strings.Contains(err.Error(), `map has no entry for key "id"`) {
			t.Errorf("ExecuteTemplate() err = %v, want missing id error", err)
		}
	})
}

func TestStep_Validate_QuoteWrappedVars(t *testing.T) {
	t.Parallel()

	t.Run("rejects quote-wrapped values across vars, resource_id_vars, and oics_vars_overrides", func(t *testing.T) {
		t.Parallel()
		st := &resource.Step{
			Name: "sample_step",
			Vars: resource.StepVars{
				"double_quoted":    `"DELETE"`,
				"single_quoted":    `'DELETE'`,
				"empty_double":     `""`,
				"empty_single":     `''`,
				"whitespace_pad":   " \"DELETE\"\n",
				"escaped_inner":    `"foo\"bar"`,
				"escaped_bslash":   `"foo\\"`,
				"regex_like":       `"\d+"`,
				"valid_plain":      "DELETE",
				"valid_empty":      "",
				"valid_null":       "null",
				"valid_hcl_list":   `["-c", "echo hello"]`,
				"valid_hcl_map":    `{"key" = "value"}`,
				"valid_hcl_ref":    `data.google_container_engine_versions.versions.release_channel_latest_version["REGULAR"]`,
				"valid_json_array": `[\"Default Environment\"]`,
				"valid_pair":       `"a" = "b"`,
				"valid_single_chr": `"`,
				"valid_unclosed":   `"unterminated`,
				"valid_esc_end":    `"foo\"`,
			},
			ResourceIdVars: map[string]string{
				"quoted_id":  `"custom-nam11-config"`,
				"single_id":  `'custom-id'`,
				"valid_id":   "custom-nam11-config",
				"valid_cidr": "136.124.3.120/32",
			},
			TestVarsOverrides: map[string]string{
				"valid_id": `"custom-tf-test-nam11-config"`,
			},
			OicsVarsOverrides: map[string]string{
				"valid_id":    `"DELETE"`,
				"valid_plain": `'DELETE'`,
				"valid_cidr":  "DELETE",
			},
		}

		errs := st.Validate("InstanceConfig", "spanner_instance_config_basic")
		got := make([]string, len(errs))
		for i, err := range errs {
			got[i] = err.Error()
		}
		want := []string{
			`variable "double_quoted" in 'vars' has quote-wrapped value "\"DELETE\"" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "empty_double" in 'vars' has quote-wrapped value "\"\"" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "empty_single" in 'vars' has quote-wrapped value "''" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "escaped_bslash" in 'vars' has quote-wrapped value "\"foo\\\\\"" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "escaped_inner" in 'vars' has quote-wrapped value "\"foo\\\"bar\"" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "regex_like" in 'vars' has quote-wrapped value "\"\\d+\"" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "single_quoted" in 'vars' has quote-wrapped value "'DELETE'" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "whitespace_pad" in 'vars' has quote-wrapped value " \"DELETE\"\n" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "quoted_id" in 'resource_id_vars' has quote-wrapped value "\"custom-nam11-config\"" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "single_id" in 'resource_id_vars' has quote-wrapped value "'custom-id'" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "valid_id" in 'oics_vars_overrides' has quote-wrapped value "\"DELETE\"" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "valid_plain" in 'oics_vars_overrides' has quote-wrapped value "'DELETE'" for step "sample_step" in sample "spanner_instance_config_basic" of resource "InstanceConfig"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Validate() errors mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("yaml unmarshaling distinguishes YAML quotes from literal HCL quotes", func(t *testing.T) {
		t.Parallel()
		rawYAML := `
name: sample_step
resource_id_vars:
  yaml_single_quoted: 'my-id'
  yaml_double_quoted: "my-other-id"
  unquoted_id: my-plain-id
vars:
  empty_str: ""
  null_val: null
  yaml_quoted_str: "DELETE"
  literal_quoted_str: '"DELETE"'
test_vars_overrides:
  yaml_single_quoted: '"override-id"'
oics_vars_overrides:
  yaml_single_quoted: "DELETE"
  yaml_double_quoted: '"DELETE"'
`
		var st resource.Step
		if err := yaml.Unmarshal([]byte(rawYAML), &st); err != nil {
			t.Fatalf("yaml.Unmarshal failed: %v", err)
		}

		errs := st.Validate("Instance", "sample_name")
		got := make([]string, len(errs))
		for i, err := range errs {
			got[i] = err.Error()
		}
		want := []string{
			`variable "literal_quoted_str" in 'vars' has quote-wrapped value "\"DELETE\"" for step "sample_step" in sample "sample_name" of resource "Instance"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
			`variable "yaml_double_quoted" in 'oics_vars_overrides' has quote-wrapped value "\"DELETE\"" for step "sample_step" in sample "sample_name" of resource "Instance"; values are substituted verbatim into HCL templates (unlike 'test_vars_overrides'), so remove the surrounding quotes`,
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Validate() errors mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestStep_LifecycleHelpersAndSpecificity(t *testing.T) {
	t.Parallel()

	sharedTmpl := `resource "google_example_service" "{{$.PrimaryResourceId}}" {
  name         = "{{index $.ResourceIdVars "name"}}"
  display_name = "{{ $.Val "Initial Name" "Updated Name" }}"
  vpc_network  = "{{ $.Opt "vpc_network" "default" }}"
  description  = "{{ $.Opt "description" "v1" "v2" }}"
  ratio        = {{ $.Opt "ratio" 0.25 0.75 }}
  "iam.googleapis.com/role" = "{{ $.Opt "role_annotation" "viewer" "editor" }}"
{{- if $.Has "scaling" }}
  scaling {
    min_instances = {{ $.Opt "scaling.min_instances" 1 2 }}
    max_instances = {{ $.Opt "scaling.max_instances" 5 10 }}
  }
{{- end }}
}
`
	sysfs := fstest.MapFS{
		"templates/service.tf.tmpl": &fstest.MapFile{Data: []byte(sharedTmpl)},
		"templates/multiline_opt.tf.tmpl": &fstest.MapFile{
			Data: []byte("resource \"google_example\" \"p\" {\n  block {\n    {{ $.Opt \"bad\" \"x\" }}\n  }\n}\n"),
		},
	}

	renderStep := func(sample *resource.Sample, st *resource.Step) {
		st.Name = sample.Name
		st.PrimaryResourceId = sample.PrimaryResourceId
		st.InheritFromSample(sample)
		st.SetHCLText(sysfs)
		st.SetOiCSHCLText(sysfs)
	}

	t.Run("minimal omit * keeps only required fields across docs, test, and OiCS", func(t *testing.T) {
		t.Parallel()
		s := &resource.Sample{
			Name:              "service_basic",
			PrimaryResourceId: "primary",
			ConfigPath:        "templates/service.tf.tmpl",
			ResourceIdVars:    map[string]string{"name": "my-svc"},
			Omit:              []string{"*"},
			Steps:             []*resource.Step{{}},
		}
		renderStep(s, s.Steps[0])

		if errs := s.Validate("Service"); len(errs) != 0 {
			t.Fatalf("Validate() unexpected errors: %v", errs)
		}
		wantDoc := `resource "google_example_service" "primary" {
  name         = "my-svc"
  display_name = "Initial Name"
}
`
		if diff := cmp.Diff(wantDoc, s.Steps[0].DocumentationHCLText); diff != "" {
			t.Errorf("DocumentationHCLText mismatch (-want +got):\n%s", diff)
		}
		wantOiCS := `resource "google_example_service" "primary" {
  name         = "my-svc-${local.name_suffix}"
  display_name = "Initial Name"
}
`
		if diff := cmp.Diff(wantOiCS, s.Steps[0].OicsHCLText); diff != "" {
			t.Errorf("OicsHCLText mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("modify, 1-arg ForceNew Opt, and quoted HCL keys", func(t *testing.T) {
		t.Parallel()
		s := &resource.Sample{
			Name:              "service_exhaustive",
			PrimaryResourceId: "primary",
			ConfigPath:        "templates/service.tf.tmpl",
			ResourceIdVars:    map[string]string{"name": "my-svc"},
			Steps: []*resource.Step{
				{Modify: true},
			},
		}
		renderStep(s, s.Steps[0])

		if errs := s.Validate("Service"); len(errs) != 0 {
			t.Fatalf("Validate() unexpected errors: %v", errs)
		}
		wantTest := `resource "google_example_service" "primary" {
  name         = "%{name}"
  display_name = "Updated Name"
  vpc_network  = "default"
  description  = "v2"
  ratio        = 0.75
  "iam.googleapis.com/role" = "editor"
  scaling {
    min_instances = 2
    max_instances = 10
  }
}
`
		if diff := cmp.Diff(wantTest, s.Steps[0].TestHCLText); diff != "" {
			t.Errorf("TestHCLText mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("2-tier Step > Sample specificity and ancestor preservation without empty parent blocks", func(t *testing.T) {
		t.Parallel()
		// Sample omits scaling.min_instances, Step keeps * -> Step wins!
		sOverride := &resource.Sample{
			Name:              "s1",
			PrimaryResourceId: "primary",
			ConfigPath:        "templates/service.tf.tmpl",
			ResourceIdVars:    map[string]string{"name": "my-svc"},
			Omit:              []string{"scaling.min_instances"},
			Steps:             []*resource.Step{{Keep: []string{"*"}}},
		}
		renderStep(sOverride, sOverride.Steps[0])
		if !strings.Contains(sOverride.Steps[0].TestHCLText, "min_instances = 1") {
			t.Errorf("Step keep:* failed to override Sample omit:scaling.min_instances:\n%s", sOverride.Steps[0].TestHCLText)
		}

		// omit: [scaling], keep: [scaling.min_instances] -> keeps ancestor scaling & min_instances, omits max_instances
		sSibling := &resource.Sample{
			Name:              "s2",
			PrimaryResourceId: "primary",
			ConfigPath:        "templates/service.tf.tmpl",
			ResourceIdVars:    map[string]string{"name": "my-svc"},
			Steps: []*resource.Step{{
				Modify: true,
				Omit:   []string{"scaling"},
				Keep:   []string{"scaling.min_instances"},
			}},
		}
		renderStep(sSibling, sSibling.Steps[0])
		if !strings.Contains(sSibling.Steps[0].TestHCLText, "scaling {\n    min_instances = 2\n  }") {
			t.Errorf("Sibling keep failed to preserve ancestor block cleanly:\n%s", sSibling.Steps[0].TestHCLText)
		}

		// Sample keeps scaling.min_instances (with omit:*), Step omits scaling.min_instances -> scaling block must NOT render empty!
		sEmptyAncestor := &resource.Sample{
			Name:              "s3",
			PrimaryResourceId: "primary",
			ConfigPath:        "templates/service.tf.tmpl",
			ResourceIdVars:    map[string]string{"name": "my-svc"},
			Omit:              []string{"*"},
			Keep:              []string{"scaling.min_instances"},
			Steps:             []*resource.Step{{Omit: []string{"scaling.min_instances", "scaling.max_instances"}}},
		}
		renderStep(sEmptyAncestor, sEmptyAncestor.Steps[0])
		if strings.Contains(sEmptyAncestor.Steps[0].TestHCLText, "scaling {") {
			t.Errorf("Expected empty ancestor scaling block to be omitted when all kept children omitted on Step:\n%s", sEmptyAncestor.Steps[0].TestHCLText)
		}
	})

	t.Run("validation errors on invalid tag pattern and multiline Opt sentinel", func(t *testing.T) {
		t.Parallel()
		sInvalid := &resource.Sample{
			Name:              "bad_pattern",
			PrimaryResourceId: "primary",
			Omit:              []string{"bad..tag"},
			Steps:             []*resource.Step{{Name: "bad_pattern", Keep: []string{".leading_dot"}}},
		}
		errs := sInvalid.Validate("Service")
		if len(errs) != 2 || !strings.Contains(errs[0].Error(), `invalid tag pattern "bad..tag"`) || !strings.Contains(errs[1].Error(), `invalid tag pattern ".leading_dot"`) {
			t.Errorf("Validate() invalid tag patterns = %v, want 2 invalid tag pattern errors", errs)
		}

		stMultiline := &resource.Step{
			Name:       "multi",
			ConfigPath: "templates/multiline_opt.tf.tmpl",
			Omit:       []string{"bad"},
		}
		stMultiline.SetHCLText(sysfs)
		errs = stMultiline.Validate("Service", "multi")
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), "single-line 'attr = ...' assignment") {
			t.Errorf("Validate() multiline Opt = %v, want single-line error", errs)
		}
	})
}

func TestStep_VersionAtLeast(t *testing.T) {
	t.Parallel()

	sysfs := fstest.MapFS{
		"templates/service.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_example_service" "{{$.PrimaryResourceId}}" {
  name = "{{index $.ResourceIdVars "name"}}"
{{- if $.VersionAtLeast "beta" }}
  launch_stage = "BETA"
{{- end }}
}
`),
		},
		"templates/bad_version.tf.tmpl": &fstest.MapFile{
			Data: []byte("{{- if $.VersionAtLeast \"v1beta1\" }}\n{{- end }}\n"),
		},
	}

	renderStep := func(sample *resource.Sample, st *resource.Step, targetVer string) {
		st.Name = sample.Name
		st.PrimaryResourceId = sample.PrimaryResourceId
		st.TargetVersionName = targetVer
		st.EffectiveDocVersion = resource.MaxVersion(sample.EffectiveMinVersion(), st.MinVersion)
		st.InheritFromSample(sample)
		st.SetHCLText(sysfs)
		st.SetOiCSHCLText(sysfs)
	}

	t.Run("GA build omits beta block in test, docs, and OiCS", func(t *testing.T) {
		t.Parallel()
		s := &resource.Sample{
			Name:               "service_basic",
			PrimaryResourceId:  "primary",
			ResourceMinVersion: "ga",
			ConfigPath:         "templates/service.tf.tmpl",
			ResourceIdVars:     map[string]string{"name": "my-svc"},
			Steps:              []*resource.Step{{}},
		}
		renderStep(s, s.Steps[0], "ga")

		if errs := s.Validate("Service"); len(errs) != 0 {
			t.Fatalf("Validate() unexpected errors: %v", errs)
		}
		if strings.Contains(s.Steps[0].TestHCLText, "launch_stage") {
			t.Errorf("GA TestHCLText leaked beta launch_stage:\n%s", s.Steps[0].TestHCLText)
		}
		if strings.Contains(s.Steps[0].DocumentationHCLText, "launch_stage") {
			t.Errorf("GA DocumentationHCLText leaked beta launch_stage:\n%s", s.Steps[0].DocumentationHCLText)
		}
		if strings.Contains(s.Steps[0].OicsHCLText, "launch_stage") {
			t.Errorf("GA OicsHCLText leaked beta launch_stage:\n%s", s.Steps[0].OicsHCLText)
		}
	})

	t.Run("beta build includes beta block in tests while keeping GA sample docs and OiCS stage-safe", func(t *testing.T) {
		t.Parallel()
		// Simulates --version beta on a GA sample (including --version beta --no-code GA docs pass):
		// TargetVersionName="beta" (tests include beta block), EffectiveDocVersion="ga" (docs & OiCS omit beta block).
		s := &resource.Sample{
			Name:               "service_basic",
			PrimaryResourceId:  "primary",
			ResourceMinVersion: "ga",
			ConfigPath:         "templates/service.tf.tmpl",
			ResourceIdVars:     map[string]string{"name": "my-svc"},
			Steps:              []*resource.Step{{}},
		}
		renderStep(s, s.Steps[0], "beta")

		if errs := s.Validate("Service"); len(errs) != 0 {
			t.Fatalf("Validate() unexpected errors: %v", errs)
		}
		if !strings.Contains(s.Steps[0].TestHCLText, `launch_stage = "BETA"`) {
			t.Errorf("Beta TestHCLText missing launch_stage:\n%s", s.Steps[0].TestHCLText)
		}
		if strings.Contains(s.Steps[0].DocumentationHCLText, "launch_stage") {
			t.Errorf("GA DocumentationHCLText leaked beta launch_stage:\n%s", s.Steps[0].DocumentationHCLText)
		}
		if strings.Contains(s.Steps[0].OicsHCLText, "launch_stage") {
			t.Errorf("GA OicsHCLText leaked beta launch_stage:\n%s", s.Steps[0].OicsHCLText)
		}
	})

	t.Run("beta-gated sample includes beta block in docs and OiCS", func(t *testing.T) {
		t.Parallel()
		s := &resource.Sample{
			Name:               "service_beta",
			PrimaryResourceId:  "primary",
			ResourceMinVersion: "ga",
			MinVersion:         "beta",
			ConfigPath:         "templates/service.tf.tmpl",
			ResourceIdVars:     map[string]string{"name": "my-svc"},
			Steps:              []*resource.Step{{}},
		}
		renderStep(s, s.Steps[0], "beta")

		if errs := s.Validate("Service"); len(errs) != 0 {
			t.Fatalf("Validate() unexpected errors: %v", errs)
		}
		if !strings.Contains(s.Steps[0].DocumentationHCLText, `launch_stage = "BETA"`) {
			t.Errorf("Beta sample DocumentationHCLText missing launch_stage:\n%s", s.Steps[0].DocumentationHCLText)
		}
		if !strings.Contains(s.Steps[0].OicsHCLText, `launch_stage = "BETA"`) {
			t.Errorf("Beta sample OicsHCLText missing launch_stage:\n%s", s.Steps[0].OicsHCLText)
		}
	})

	t.Run("invalid version returns template error", func(t *testing.T) {
		t.Parallel()
		st := &resource.Step{
			Name:              "badver",
			ConfigPath:        "templates/bad_version.tf.tmpl",
			TargetVersionName: "ga",
		}
		st.SetHCLText(sysfs)
		errs := st.Validate("Service", "badver")
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), `invalid version "v1beta1"`) {
			t.Errorf("Validate() bad version = %v, want invalid version error", errs)
		}
	})
}

func TestStep_TemplateASTValidation(t *testing.T) {
	t.Parallel()

	sysfs := fstest.MapFS{
		"templates/service.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_example_service" "{{$.PrimaryResourceId}}" {
  name = "{{index $.ResourceIdVars "name"}}"
{{- if $.Has "scaling" }}
  scaling {
    min_instances = {{ $.Opt "scaling.min_instances" 1 2 }}
    max_instances = {{ $.Opt "scaling.max_instances" 5 10 }}
  }
{{- end }}
}
`),
		},
		"templates/non_literal_has.tf.tmpl": &fstest.MapFile{
			Data: []byte(`{{- if $.Has .Name }}ok{{- end }}` + "\n"),
		},
		"templates/short_circuited_bad_ver.tf.tmpl": &fstest.MapFile{
			Data: []byte(`{{- if false }}{{- if $.VersionAtLeast "v1beta1" }}x{{- end }}{{- end }}` + "\n"),
		},
	}

	t.Run("rejects unknown omit and keep tags on step and sample", func(t *testing.T) {
		t.Parallel()
		s := &resource.Sample{
			Name:              "bad_tag",
			PrimaryResourceId: "primary",
			ConfigPath:        "templates/service.tf.tmpl",
			ResourceIdVars:    map[string]string{"name": "my-svc"},
			Omit:              []string{"sample_typo"},
			Steps:             []*resource.Step{{Name: "bad_tag", Omit: []string{"scaling.nonexistent"}}},
		}
		s.Steps[0].PrimaryResourceId = "primary"
		s.Steps[0].InheritFromSample(s)
		s.Steps[0].SetHCLText(sysfs)

		errs := s.Validate("Service")
		if len(errs) != 2 ||
			!strings.Contains(errs[0].Error(), `unknown tag "scaling.nonexistent"`) ||
			!strings.Contains(errs[1].Error(), `unknown tag "sample_typo"`) {
			t.Errorf("Validate() unknown tags = %v, want 2 unknown tag errors", errs)
		}
	})

	t.Run("discovers tags inside short-circuited branches and catches non-literal or invalid AST args", func(t *testing.T) {
		t.Parallel()
		s := &resource.Sample{
			Name:              "short_circuit_ok",
			PrimaryResourceId: "primary",
			ConfigPath:        "templates/service.tf.tmpl",
			ResourceIdVars:    map[string]string{"name": "my-svc"},
			Omit:              []string{"*"},
			Steps:             []*resource.Step{{Name: "short_circuit_ok", Omit: []string{"scaling.min_instances"}}},
		}
		s.Steps[0].PrimaryResourceId = "primary"
		s.Steps[0].InheritFromSample(s)
		s.Steps[0].SetHCLText(sysfs)
		if errs := s.Validate("Service"); len(errs) != 0 {
			t.Errorf("Validate() unexpectedly flagged tag inside short-circuited branch: %v", errs)
		}

		stNonLit := &resource.Step{Name: "nonlit", ConfigPath: "templates/non_literal_has.tf.tmpl"}
		stNonLit.SetHCLText(sysfs)
		errs := stNonLit.Validate("Service", "nonlit")
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), "$.Has tag argument must be a string literal") {
			t.Errorf("Validate() non-literal Has = %v, want string literal error", errs)
		}

		stBadVer := &resource.Step{Name: "badver", ConfigPath: "templates/short_circuited_bad_ver.tf.tmpl"}
		stBadVer.SetHCLText(sysfs)
		errs = stBadVer.Validate("Service", "badver")
		if len(errs) != 1 || !strings.Contains(errs[0].Error(), `invalid version "v1beta1"`) {
			t.Errorf("Validate() short-circuited bad VersionAtLeast = %v, want invalid version error", errs)
		}
	})
}
