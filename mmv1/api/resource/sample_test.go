package resource_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"

	"github.com/GoogleCloudPlatform/magic-modules/mmv1/api/resource"
)

func TestSample_TestDependencies(t *testing.T) {
	cases := []struct {
		name                     string
		sample                   resource.Sample
		resourcePrefixServiceMap map[string]string
		want                     map[string]string
	}{
		{
			name: "empty",
			sample: resource.Sample{
				Steps: []*resource.Step{
					{
						TestContextVars: map[string]string{},
						TestHCLText:     "",
					},
				},
			},
			resourcePrefixServiceMap: map[string]string{},
			want:                     map[string]string{},
		},
		{
			name: "bootstrap iam",
			sample: resource.Sample{
				BootstrapIam: []resource.IamMember{
					{
						Member: "whatever",
						Role:   "role",
					},
				},
			},
			resourcePrefixServiceMap: map[string]string{},
			want: map[string]string{
				"services/resourcemanager": "",
			},
		},
		{
			name: "no conflict",
			sample: resource.Sample{
				Steps: []*resource.Step{
					{
						TestContextVars: map[string]string{
							"network": "compute.BootstrapSubnet",
						},
						TestHCLText: "",
					},
					{
						TestContextVars: map[string]string{
							"network": "compute.BootstrapSubnet",
						},
						TestHCLText: "",
					},
				},
			},
			resourcePrefixServiceMap: map[string]string{},
			want: map[string]string{
				"services/compute": "",
			},
		},
		{
			name: "underscore vs empty string conflict",
			sample: resource.Sample{
				Steps: []*resource.Step{
					{
						TestContextVars: map[string]string{
							"network": "compute.BootstrapSubnet",
						},
						TestHCLText: "",
					},
					{
						TestContextVars: map[string]string{},
						TestHCLText:     `resource "google_compute_instance"`,
					},
				},
			},
			resourcePrefixServiceMap: map[string]string{
				"google_compute_": "services/compute",
			},
			want: map[string]string{
				"services/compute": "",
			},
		},
		{
			name: "merge boostrapped iam",
			sample: resource.Sample{
				BootstrapIam: []resource.IamMember{
					{
						Member: "whatever",
						Role:   "role",
					},
				},
				Steps: []*resource.Step{
					{
						TestContextVars: map[string]string{},
						TestHCLText:     `resource "google_project"`,
					},
				},
			},
			resourcePrefixServiceMap: map[string]string{
				"google_project": "services/resourcemanager",
			},
			want: map[string]string{
				"services/resourcemanager": "",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := tc.sample.TestDependencies(tc.resourcePrefixServiceMap)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("TestDependencies() mismatch (-want +got:\n%s", diff)
			}
		})
	}
}

func TestSample_InheritFromSample(t *testing.T) {
	t.Parallel()

	sysfs := fstest.MapFS{
		"templates/default.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_pubsub_topic" "{{$.PrimaryResourceId}}" {
  project = "{{index $.TestEnvVars "project"}}"
  name    = "{{index $.ResourceIdVars "topic_id"}}"
  env     = "{{index $.Vars "env"}}"
}
`),
		},
		"templates/override.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_pubsub_topic" "{{$.PrimaryResourceId}}" {
  project = "{{index $.TestEnvVars "project"}}"
  name    = "{{index $.ResourceIdVars "topic_id"}}"
  env     = "{{index $.Vars "env"}}"
  extra   = "step1"
}
`),
		},
	}

	s := &resource.Sample{
		Name:              "topic_inherit",
		PrimaryResourceId: "primary",
		ConfigPath:        "templates/default.tf.tmpl",
		ResourceIdVars:    map[string]string{"topic_id": "my-topic"},
		Vars:              resource.StepVars{"env": "v1"},
		TestEnvVars:       map[string]string{"project": "PROJECT_NAME"},
		TestVarsOverrides: map[string]string{"topic_id": `"custom-topic"`},
		OicsVarsOverrides: map[string]string{"env": "oics-v1"},
		IgnoreReadExtra:   []string{"etag", "secret"},
		Steps: []*resource.Step{
			{},
			{
				ConfigPath:      "templates/override.tf.tmpl",
				Vars:            resource.StepVars{"env": "v2"},
				IgnoreReadExtra: []string{"secret", "step_extra"},
			},
		},
	}

	for _, st := range s.Steps {
		st.Name = s.Name
		st.PrimaryResourceId = s.PrimaryResourceId
		st.InheritFromSample(s)
		st.SetHCLText(sysfs)
		st.SetOiCSHCLText(sysfs)
	}

	if errs := s.Validate("Topic"); len(errs) != 0 {
		t.Fatalf("Sample.Validate() unexpected errors: %v", errs)
	}
	if got := s.Steps[0].ConfigPath; got != "templates/default.tf.tmpl" {
		t.Errorf("step 0 ConfigPath = %q, want %q", got, "templates/default.tf.tmpl")
	}
	if got := s.Steps[1].ConfigPath; got != "templates/override.tf.tmpl" {
		t.Errorf("step 1 ConfigPath = %q, want %q", got, "templates/override.tf.tmpl")
	}
	if got := s.Steps[0].TestContextVars["topic_id"]; got != `"custom-topic"` {
		t.Errorf("step 0 topic_id TestContextVars = %q, want %q", got, `"custom-topic"`)
	}
	if got := s.Steps[1].TestContextVars["env"]; got != `"v2"` {
		t.Errorf("step 1 env TestContextVars = %q, want %q", got, `"v2"`)
	}
	if !strings.Contains(s.Steps[0].OicsHCLText, `env     = "oics-v1"`) {
		t.Errorf("step 0 OicsHCLText missing inherited oics_vars_overrides:\n%s", s.Steps[0].OicsHCLText)
	}
	wantIgnore := []string{"etag", "secret", "step_extra"}
	if diff := cmp.Diff(wantIgnore, s.Steps[1].IgnoreReadExtra); diff != "" {
		t.Errorf("step 1 IgnoreReadExtra mismatch (-want +got):\n%s", diff)
	}

	// Verify an unused sample-level variable is caught by Sample.Validate.
	sUnused := &resource.Sample{
		Name:              "topic_unused_sample_var",
		PrimaryResourceId: "primary",
		ConfigPath:        "templates/default.tf.tmpl",
		ResourceIdVars:    map[string]string{"topic_id": "my-topic"},
		Vars:              resource.StepVars{"env": "v1", "never_used_anywhere": "dead"},
		TestEnvVars:       map[string]string{"project": "PROJECT_NAME"},
		Steps:             []*resource.Step{{Name: "topic_unused_sample_var"}},
	}
	sUnused.Steps[0].PrimaryResourceId = "primary"
	sUnused.Steps[0].InheritFromSample(sUnused)
	sUnused.Steps[0].SetHCLText(sysfs)
	sUnused.Steps[0].PruneUnusedInheritedVars()
	errs := sUnused.Validate("Topic")
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), `unused variable "never_used_anywhere"`) {
		t.Errorf("Validate() = %v, want unused never_used_anywhere error", errs)
	}

	// Verify cross-level vars vs resource_id_vars collision is caught by Step.Validate.
	sCollision := &resource.Sample{
		Name:              "topic_collision",
		PrimaryResourceId: "primary",
		ResourceIdVars:    map[string]string{"topic_id": "my-topic"},
		Steps: []*resource.Step{
			{
				Name: "topic_collision",
				Vars: resource.StepVars{"topic_id": "override-in-wrong-map"},
			},
		},
	}
	sCollision.Steps[0].InheritFromSample(sCollision)
	errs = sCollision.Validate("Topic")
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "cannot exist in both 'vars' and 'resource_id_vars'") {
		t.Errorf("Validate() = %v, want cross-level vars/resource_id_vars collision error", errs)
	}
}

func TestSample_PruneUnusedInheritedVars(t *testing.T) {
	t.Parallel()

	sysfs := fstest.MapFS{
		"templates/step0.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_pubsub_topic" "{{$.PrimaryResourceId}}" {
  name = "{{index $.ResourceIdVars "topic_id"}}"
  env  = "{{index $.Vars "env"}}"
  opt  = "{{index $.Vars "opt_only_step0"}}"
}
`),
		},
		"templates/step1.tf.tmpl": &fstest.MapFile{
			Data: []byte(`resource "google_pubsub_topic" "{{$.PrimaryResourceId}}" {
  name = "{{index $.ResourceIdVars "topic_id"}}"
  env  = "{{index $.Vars "env"}}"
}
`),
		},
	}

	s := &resource.Sample{
		Name:              "topic_prune",
		PrimaryResourceId: "primary",
		ConfigPath:        "templates/step0.tf.tmpl",
		ResourceIdVars:    map[string]string{"topic_id": "my-topic"},
		Vars:              resource.StepVars{"env": "v1", "opt_only_step0": "present"},
		Steps: []*resource.Step{
			{},
			{
				ConfigPath: "templates/step1.tf.tmpl",
				Vars:       resource.StepVars{"env": "v2"},
			},
		},
	}

	for _, st := range s.Steps {
		st.Name = s.Name
		st.PrimaryResourceId = s.PrimaryResourceId
		st.InheritFromSample(s)
		st.SetHCLText(sysfs)
		st.PruneUnusedInheritedVars()
	}

	if errs := s.Validate("Topic"); len(errs) != 0 {
		t.Fatalf("Sample.Validate() unexpected errors: %v", errs)
	}
	if _, ok := s.Steps[0].TestContextVars["opt_only_step0"]; !ok {
		t.Errorf("expected opt_only_step0 to remain in step 0 TestContextVars, got %v", s.Steps[0].TestContextVars)
	}
	if _, ok := s.Steps[1].TestContextVars["opt_only_step0"]; ok {
		t.Errorf("expected opt_only_step0 to be pruned from step 1 TestContextVars, got %v", s.Steps[1].TestContextVars)
	}
}

func TestSample_SequentialNamingHelpers(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		product     string
		resource    string
		sample      resource.Sample
		wantGroup   string
		wantSubtest string
		wantHelper  string
		wantFull    string
	}{
		{
			name:        "single-word group and sample",
			product:     "Eventarc",
			resource:    "MessageBus",
			sample:      resource.Sample{Name: "basic", SequentialTestGroup: "Bus"},
			wantGroup:   "TestAccEventarcBus",
			wantSubtest: "MessageBus_basicExample",
			wantHelper:  "testAccEventarcMessageBus_basicExampleTest",
			wantFull:    "TestAccEventarcBus/MessageBus_basicExample",
		},
		{
			name:        "multi-word CamelCase group and snake_case sample",
			product:     "Eventarc",
			resource:    "GoogleApiSource",
			sample:      resource.Sample{Name: "with_logging_config", SequentialTestGroup: "MessageBusOps"},
			wantGroup:   "TestAccEventarcMessageBusOps",
			wantSubtest: "GoogleApiSource_withLoggingConfigExample",
			wantHelper:  "testAccEventarcGoogleApiSource_withLoggingConfigExampleTest",
			wantFull:    "TestAccEventarcMessageBusOps/GoogleApiSource_withLoggingConfigExample",
		},
		{
			name:        "digits and mixed case do not collide with step config helper",
			product:     "Compute",
			resource:    "Instance",
			sample:      resource.Sample{Name: "v2_basicTest", SequentialTestGroup: "Tier2V1"},
			wantGroup:   "TestAccComputeTier2V1",
			wantSubtest: "Instance_v2BasicTestExample",
			wantHelper:  "testAccComputeInstance_v2BasicTestExampleTest",
			wantFull:    "TestAccComputeTier2V1/Instance_v2BasicTestExample",
		},
		{
			name:        "ungrouped sample returns empty full test name",
			product:     "Eventarc",
			resource:    "MessageBus",
			sample:      resource.Sample{Name: "basic"},
			wantSubtest: "MessageBus_basicExample",
			wantHelper:  "testAccEventarcMessageBus_basicExampleTest",
			wantFull:    "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.sample.SequentialTestGroup != "" {
				if got := resource.SequentialGroupTestName(tc.product, tc.sample.SequentialTestGroup); got != tc.wantGroup {
					t.Errorf("SequentialGroupTestName() = %q, want %q", got, tc.wantGroup)
				}
			}
			if got := tc.sample.SequentialSubtestName(tc.resource); got != tc.wantSubtest {
				t.Errorf("SequentialSubtestName() = %q, want %q", got, tc.wantSubtest)
			}
			if got := tc.sample.SequentialTestFuncName(tc.product, tc.resource); got != tc.wantHelper {
				t.Errorf("SequentialTestFuncName() = %q, want %q", got, tc.wantHelper)
			}
			if got := tc.sample.SequentialFullTestName(tc.product, tc.resource); got != tc.wantFull {
				t.Errorf("SequentialFullTestName() = %q, want %q", got, tc.wantFull)
			}
		})
	}

	// Verify helper name (ends with ExampleTest) differs from step config helper (ends with Example).
	s := resource.Sample{Name: "basic", SequentialTestGroup: "Bus"}
	st := resource.Step{Name: "basic"}
	if helper, stepFn := s.SequentialTestFuncName("Eventarc", "MessageBus"), "testAcc"+st.TestStepSlug("Eventarc", "MessageBus"); helper == stepFn {
		t.Errorf("helper %q collides with step config helper %q", helper, stepFn)
	}
}

func TestSample_Validate_SequentialTestGroup(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		sample   resource.Sample
		wantErrs []string
	}{
		{name: "ungrouped allows hyphen and exclude_test", sample: resource.Sample{Name: "basic-example", ExcludeTest: true}},
		{name: "valid UpperCamelCase group and sample", sample: resource.Sample{Name: "basic_v2", SequentialTestGroup: "MessageBus1"}},
		{name: "invalid group lowerCamelCase", sample: resource.Sample{Name: "basic", SequentialTestGroup: "messageBus"}, wantErrs: []string{"invalid `sequential_test_group`"}},
		{name: "invalid group snake_case", sample: resource.Sample{Name: "basic", SequentialTestGroup: "message_bus"}, wantErrs: []string{"invalid `sequential_test_group`"}},
		{name: "invalid group underscore", sample: resource.Sample{Name: "basic", SequentialTestGroup: "Message_Bus"}, wantErrs: []string{"invalid `sequential_test_group`"}},
		{name: "invalid group hyphen", sample: resource.Sample{Name: "basic", SequentialTestGroup: "Message-Bus"}, wantErrs: []string{"invalid `sequential_test_group`"}},
		{name: "invalid group space", sample: resource.Sample{Name: "basic", SequentialTestGroup: "Message Bus"}, wantErrs: []string{"invalid `sequential_test_group`"}},
		{name: "invalid group leading digit", sample: resource.Sample{Name: "basic", SequentialTestGroup: "1Bus"}, wantErrs: []string{"invalid `sequential_test_group`"}},
		{name: "invalid group leading underscore", sample: resource.Sample{Name: "basic", SequentialTestGroup: "_Bus"}, wantErrs: []string{"invalid `sequential_test_group`"}},
		{name: "valid group with exclude_test", sample: resource.Sample{Name: "basic", SequentialTestGroup: "MessageBus", ExcludeTest: true}},
		{name: "invalid grouped sample name hyphen", sample: resource.Sample{Name: "basic-test", SequentialTestGroup: "MessageBus"}, wantErrs: []string{"invalid `name`"}},
		{name: "invalid grouped sample name slash", sample: resource.Sample{Name: "basic/test", SequentialTestGroup: "MessageBus"}, wantErrs: []string{"invalid `name`"}},
		{name: "invalid grouped sample name leading digit", sample: resource.Sample{Name: "1basic", SequentialTestGroup: "MessageBus"}, wantErrs: []string{"invalid `name`"}},
		{name: "invalid grouped sample name leading underscore", sample: resource.Sample{Name: "_basic", SequentialTestGroup: "MessageBus"}, wantErrs: []string{"invalid `name`"}},
		{name: "empty sample name with valid group yields single error", sample: resource.Sample{Name: "", SequentialTestGroup: "MessageBus"}, wantErrs: []string{"missing `name`"}},
		{
			name:     "validates group and name even with exclude_test",
			sample:   resource.Sample{Name: "bad/name", SequentialTestGroup: "Bad-Group", ExcludeTest: true},
			wantErrs: []string{"invalid `sequential_test_group`", "invalid `name`"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			errs := tc.sample.Validate("MessageBus")
			if len(errs) != len(tc.wantErrs) {
				t.Fatalf("Validate() returned %d error(s) (%v), want %d", len(errs), errs, len(tc.wantErrs))
			}
			for i, want := range tc.wantErrs {
				if !strings.Contains(errs[i].Error(), want) {
					t.Errorf("errs[%d] = %q, want substring %q", i, errs[i].Error(), want)
				}
			}
		})
	}
}
