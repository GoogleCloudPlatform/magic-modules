package acctest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func syntheticOutputSchemaIndex() *outputSchemaIndex {
	v5Resource := &tfprotov5.Schema{
		Block: &tfprotov5.SchemaBlock{
			Attributes: []*tfprotov5.SchemaAttribute{
				{Name: "id", Type: tftypes.String, Computed: true},
				{Name: "name", Type: tftypes.String, Required: true},
				{Name: "creation_timestamp", Type: tftypes.String, Computed: true},
				{Name: "legacy_field", Type: tftypes.String, Computed: true, Deprecated: true},
				{Name: "secret_token", Type: tftypes.String, Computed: true, Sensitive: true},
				{Name: "size", Type: tftypes.Number, Computed: true},
				{Name: "reconciling", Type: tftypes.Bool, Computed: true},
				{Name: "tags", Type: tftypes.List{ElementType: tftypes.String}, Computed: true},
				{Name: "effective_labels", Type: tftypes.Map{ElementType: tftypes.String}, Computed: true},
				{Name: "api_defaulted", Type: tftypes.String, Optional: true, Computed: true},
				{
					Name:     "error",
					Computed: true,
					Type: tftypes.List{
						ElementType: tftypes.Object{
							AttributeTypes: map[string]tftypes.Type{
								"code":    tftypes.Number,
								"message": tftypes.String,
							},
						},
					},
				},
				{
					Name:     "used_by",
					Computed: true,
					Type: tftypes.List{
						ElementType: tftypes.Object{
							AttributeTypes: map[string]tftypes.Type{
								"reference": tftypes.String,
							},
						},
					},
				},
				{
					Name:     "resource_status",
					Computed: true,
					Type: tftypes.List{
						ElementType: tftypes.Object{
							AttributeTypes: map[string]tftypes.Type{
								"physical_host": tftypes.String,
								"effective_metadata": tftypes.List{
									ElementType: tftypes.Object{
										AttributeTypes: map[string]tftypes.Type{
											"enable_oslogin": tftypes.Bool,
										},
									},
								},
							},
						},
					},
				},
			},
			BlockTypes: []*tfprotov5.SchemaNestedBlock{
				{
					TypeName: "cdn_policy",
					Nesting:  tfprotov5.SchemaNestedBlockNestingModeList,
					Block: &tfprotov5.SchemaBlock{
						Attributes: []*tfprotov5.SchemaAttribute{
							{Name: "cache_mode", Type: tftypes.String, Optional: true},
							{Name: "signed_url_key_names", Type: tftypes.List{ElementType: tftypes.String}, Computed: true},
						},
					},
				},
			},
		},
	}

	v5Simple := &tfprotov5.Schema{
		Block: &tfprotov5.SchemaBlock{
			Attributes: []*tfprotov5.SchemaAttribute{
				{Name: "name", Type: tftypes.String, Required: true},
				{Name: "creation_timestamp", Type: tftypes.String, Computed: true},
			},
		},
	}

	v6FrameworkResource := &tfprotov6.Schema{
		Block: &tfprotov6.SchemaBlock{
			Attributes: []*tfprotov6.SchemaAttribute{
				{Name: "id", Type: tftypes.String, Computed: true},
				{Name: "zero_int", Type: tftypes.Number, Computed: true},
				{Name: "false_bool", Type: tftypes.Bool, Computed: true},
				{Name: "old_attr", Type: tftypes.String, Computed: true, Deprecated: true},
				{
					Name:     "single_status",
					Computed: true,
					NestedType: &tfprotov6.SchemaObject{
						Nesting: tfprotov6.SchemaObjectNestingModeSingle,
						Attributes: []*tfprotov6.SchemaAttribute{
							{Name: "state", Type: tftypes.String, Computed: true},
							{Name: "enabled", Type: tftypes.Bool, Computed: true},
						},
					},
				},
				{
					Name:     "named_endpoints",
					Computed: true,
					NestedType: &tfprotov6.SchemaObject{
						Nesting: tfprotov6.SchemaObjectNestingModeMap,
						Attributes: []*tfprotov6.SchemaAttribute{
							{Name: "uri", Type: tftypes.String, Computed: true},
						},
					},
				},
				{
					Name:     "config_block",
					Optional: true,
					NestedType: &tfprotov6.SchemaObject{
						Nesting: tfprotov6.SchemaObjectNestingModeSingle,
						Attributes: []*tfprotov6.SchemaAttribute{
							{Name: "input", Type: tftypes.String, Optional: true},
							{Name: "computed_uri", Type: tftypes.String, Computed: true},
						},
					},
				},
			},
		},
	}

	return &outputSchemaIndex{
		knownPackages: map[string]struct{}{
			"compute":      {},
			"storage":      {},
			"pubsub":       {},
			"cloudbilling": {},
		},
		schemas: map[schemaLookupKey]*resourceOutputSchema{
			{Mode: tfjson.ManagedResourceMode, Type: "google_test_sdk_resource"}: buildResourceOutputSchemaFromV5(
				tfjson.ManagedResourceMode, "google_test_sdk_resource", "compute", v5Resource, true,
			),
			{Mode: tfjson.DataResourceMode, Type: "google_test_sdk_resource"}: buildResourceOutputSchemaFromV5(
				tfjson.DataResourceMode, "google_test_sdk_resource", "compute", v5Simple, true,
			),
			{Mode: tfjson.ManagedResourceMode, Type: "google_test_helper_resource"}: buildResourceOutputSchemaFromV5(
				tfjson.ManagedResourceMode, "google_test_helper_resource", "pubsub", v5Simple, true,
			),
			{Mode: tfjson.ManagedResourceMode, Type: "google_test_fw_resource"}: buildResourceOutputSchemaFromV6(
				tfjson.ManagedResourceMode, "google_test_fw_resource", "storage", v6FrameworkResource, false,
			),
		},
	}
}

func TestOutputFieldSchemaDiscovery_LiveProvider(t *testing.T) {
	idx, err := loadProviderOutputSchemas()
	if err != nil {
		t.Fatalf("loadProviderOutputSchemas() error = %v", err)
	}
	if _, err := loadOutputFieldDenylist(""); err != nil {
		t.Fatalf("loadOutputFieldDenylist(\"\") error = %v", err)
	}

	neg, ok := idx.get(tfjson.ManagedResourceMode, "google_compute_network_endpoint_group")
	if !ok {
		t.Fatalf("expected google_compute_network_endpoint_group in SDKv2 schema index")
	}
	if !neg.IsSDKv2 || neg.OwnerPackage != "compute" {
		t.Errorf("google_compute_network_endpoint_group IsSDKv2=%v OwnerPackage=%q, want true/compute", neg.IsSDKv2, neg.OwnerPackage)
	}
	if !slices.Contains(neg.OutputLeaves, "self_link") {
		t.Errorf("expected OutputLeaves to include self_link, got %v", neg.OutputLeaves)
	}

	ds, ok := idx.get(tfjson.DataResourceMode, "google_compute_network_endpoint_group")
	if !ok || ds.OwnerPackage != "compute" {
		t.Errorf("data.google_compute_network_endpoint_group = %+v (ok=%v), want OwnerPackage=compute", ds, ok)
	}

	// Handler reflection resolves cloudbilling even though registry ProductName is "billing".
	billingDS, ok := idx.get(tfjson.DataResourceMode, "google_billing_account")
	if !ok || billingDS.OwnerPackage != "cloudbilling" {
		t.Errorf("data.google_billing_account = %+v (ok=%v), want OwnerPackage=cloudbilling", billingDS, ok)
	}

	fw, ok := idx.get(tfjson.ManagedResourceMode, "google_storage_notification")
	if !ok || fw.IsSDKv2 || fw.OwnerPackage != "storage" {
		t.Errorf("google_storage_notification = %+v (ok=%v), want IsSDKv2=false OwnerPackage=storage", fw, ok)
	}

	sdkCfg, ok := idx.get(tfjson.DataResourceMode, "google_provider_config_sdk")
	if !ok || sdkCfg.OwnerPackage != "provider" {
		t.Errorf("google_provider_config_sdk = %+v (ok=%v), want OwnerPackage=provider", sdkCfg, ok)
	}
	if !slices.Contains(sdkCfg.OutputLeaves, "project") || !slices.Contains(sdkCfg.OutputLeaves, "request_reason") {
		t.Errorf("google_provider_config_sdk OutputLeaves missing expected fields: %v", sdkCfg.OutputLeaves)
	}
	fwCfg, ok := idx.get(tfjson.DataResourceMode, "google_provider_config_plugin_framework")
	if !ok || fwCfg.OwnerPackage != "fwprovider" || fwCfg.IsSDKv2 {
		t.Errorf("google_provider_config_plugin_framework = %+v (ok=%v), want OwnerPackage=fwprovider IsSDKv2=false", fwCfg, ok)
	}
	if !slices.Contains(fwCfg.OutputLeaves, "project") || !slices.Contains(fwCfg.OutputLeaves, "user_project_override") {
		t.Errorf("google_provider_config_plugin_framework OutputLeaves missing expected fields: %v", fwCfg.OutputLeaves)
	}
}

func TestOutputFieldSchemaLeaves_ExcludesDeprecated(t *testing.T) {
	idx := syntheticOutputSchemaIndex()

	sdkSchema, _ := idx.get(tfjson.ManagedResourceMode, "google_test_sdk_resource")
	wantSDKLeaves := []string{
		"cdn_policy.signed_url_key_names",
		"creation_timestamp",
		"effective_labels",
		"error.code",
		"error.message",
		"id",
		"reconciling",
		"resource_status.effective_metadata.enable_oslogin",
		"resource_status.physical_host",
		"secret_token",
		"size",
		"tags",
		"used_by.reference",
	}
	if !slices.Equal(sdkSchema.OutputLeaves, wantSDKLeaves) {
		t.Errorf("SDKv2 OutputLeaves mismatch:\ngot:  %v\nwant: %v", sdkSchema.OutputLeaves, wantSDKLeaves)
	}
	if slices.Contains(sdkSchema.OutputLeaves, "legacy_field") {
		t.Errorf("deprecated field legacy_field should be excluded from OutputLeaves")
	}
	apiDefaultNode := sdkSchema.NodesByPath["api_defaulted"]
	if apiDefaultNode == nil || !apiDefaultNode.IsComputed || apiDefaultNode.IsOutputOnly {
		t.Errorf("api_defaulted = %+v, want IsComputed=true IsOutputOnly=false", apiDefaultNode)
	}

	fwSchema, _ := idx.get(tfjson.ManagedResourceMode, "google_test_fw_resource")
	wantFWLeaves := []string{
		"config_block.computed_uri",
		"false_bool",
		"id",
		"named_endpoints.uri",
		"single_status.enabled",
		"single_status.state",
		"zero_int",
	}
	if !slices.Equal(fwSchema.OutputLeaves, wantFWLeaves) {
		t.Errorf("Framework OutputLeaves mismatch:\ngot:  %v\nwant: %v", fwSchema.OutputLeaves, wantFWLeaves)
	}

	// Top-level Block.Deprecated (resource/data-source deprecation) must NOT
	// suppress non-deprecated attributes; only field and nested-block deprecations do.
	deprecatedRootV5 := buildResourceOutputSchemaFromV5(tfjson.DataResourceMode, "google_legacy_ds", "provider", &tfprotov5.Schema{
		Block: &tfprotov5.SchemaBlock{
			Deprecated: true,
			Attributes: []*tfprotov5.SchemaAttribute{
				{Name: "active_field", Type: tftypes.String, Computed: true},
				{Name: "old_field", Type: tftypes.String, Computed: true, Deprecated: true},
			},
			BlockTypes: []*tfprotov5.SchemaNestedBlock{
				{
					TypeName: "old_block",
					Nesting:  tfprotov5.SchemaNestedBlockNestingModeList,
					Block: &tfprotov5.SchemaBlock{
						Deprecated: true,
						Attributes: []*tfprotov5.SchemaAttribute{
							{Name: "inner", Type: tftypes.String, Computed: true},
						},
					},
				},
			},
		},
	}, true)
	if !slices.Equal(deprecatedRootV5.OutputLeaves, []string{"active_field"}) {
		t.Errorf("deprecatedRootV5 OutputLeaves = %v, want [active_field]", deprecatedRootV5.OutputLeaves)
	}

	deprecatedRootV6 := buildResourceOutputSchemaFromV6(tfjson.DataResourceMode, "google_legacy_fw_ds", "fwprovider", &tfprotov6.Schema{
		Block: &tfprotov6.SchemaBlock{
			Deprecated: true,
			Attributes: []*tfprotov6.SchemaAttribute{
				{Name: "active_field", Type: tftypes.String, Computed: true},
				{Name: "old_field", Type: tftypes.String, Computed: true, Deprecated: true},
			},
		},
	}, false)
	if !slices.Equal(deprecatedRootV6.OutputLeaves, []string{"active_field"}) {
		t.Errorf("deprecatedRootV6 OutputLeaves = %v, want [active_field]", deprecatedRootV6.OutputLeaves)
	}
}

func TestEvaluateOutputField_SDKv2AndFramework(t *testing.T) {
	idx := syntheticOutputSchemaIndex()
	sdkSchema, _ := idx.get(tfjson.ManagedResourceMode, "google_test_sdk_resource")
	fwSchema, _ := idx.get(tfjson.ManagedResourceMode, "google_test_fw_resource")

	sdkAttrs := map[string]interface{}{
		"creation_timestamp": "2026-12-23T00:00:00Z",
		"secret_token":       "",
		"size":               json.Number("0"),
		"reconciling":        false,
		"tags":               []interface{}{},
		"effective_labels":   map[string]interface{}{"env": "test"},
		"used_by":            []interface{}{},
		"resource_status": []interface{}{
			map[string]interface{}{
				"physical_host": "",
				"effective_metadata": []interface{}{
					map[string]interface{}{"enable_oslogin": false},
				},
			},
			map[string]interface{}{
				"physical_host": "host-1",
				"effective_metadata": []interface{}{
					map[string]interface{}{"enable_oslogin": true},
				},
			},
		},
		"cdn_policy": []interface{}{
			map[string]interface{}{
				"cache_mode":           "CACHE_ALL_STATIC",
				"signed_url_key_names": []interface{}{"key-1"},
			},
		},
	}

	sdkCases := []struct {
		field string
		want  OutputFieldStatus
	}{
		{"creation_timestamp", OutputFieldPopulated},
		{"secret_token", OutputFieldUnset},
		{"id", OutputFieldUnset},
		{"size", OutputFieldZeroOrUnset},
		{"reconciling", OutputFieldZeroOrUnset},
		{"tags", OutputFieldUnset},
		{"effective_labels", OutputFieldPopulated},
		{"used_by", OutputFieldUnset},
		{"used_by.reference", OutputFieldParentAbsent},
		{"resource_status", OutputFieldPopulated},
		{"resource_status.physical_host", OutputFieldPopulated},
		{"resource_status.effective_metadata.enable_oslogin", OutputFieldPopulated},
		{"cdn_policy.signed_url_key_names", OutputFieldPopulated},
	}
	for _, tc := range sdkCases {
		if got := evaluateOutputField(sdkAttrs, sdkSchema, tc.field); got != tc.want {
			t.Errorf("SDKv2 evaluateOutputField(%q) = %s, want %s", tc.field, got, tc.want)
		}
	}

	fwAttrs := map[string]interface{}{
		"id":         nil,
		"zero_int":   json.Number("0"),
		"false_bool": false,
		"single_status": map[string]interface{}{
			"state":   "ACTIVE",
			"enabled": false,
		},
		"named_endpoints": map[string]interface{}{
			"primary": map[string]interface{}{"uri": "https://example.com"},
		},
		"config_block": nil,
	}
	fwCases := []struct {
		field string
		want  OutputFieldStatus
	}{
		{"id", OutputFieldUnset},
		{"zero_int", OutputFieldPopulated},
		{"false_bool", OutputFieldPopulated},
		{"single_status", OutputFieldPopulated},
		{"single_status.state", OutputFieldPopulated},
		{"single_status.enabled", OutputFieldPopulated},
		{"named_endpoints.uri", OutputFieldPopulated},
		{"config_block.computed_uri", OutputFieldParentAbsent},
	}
	for _, tc := range fwCases {
		if got := evaluateOutputField(fwAttrs, fwSchema, tc.field); got != tc.want {
			t.Errorf("Framework evaluateOutputField(%q) = %s, want %s", tc.field, got, tc.want)
		}
	}
}

func TestOutputFieldDenylist(t *testing.T) {
	extraFile := filepath.Join(t.TempDir(), "denylist.yaml")
	err := os.WriteFile(extraFile, []byte(`
google_test_sdk_resource:
  - error.*
  - size?zero
  - reconciling?zero
  - reconciling # ignore wins over allow_zero
data.google_test_sdk_resource:
  - "*"
`), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	dl, err := loadOutputFieldDenylist(extraFile)
	if err != nil {
		t.Fatalf("loadOutputFieldDenylist() error = %v", err)
	}

	cases := []struct {
		mode  tfjson.ResourceMode
		res   string
		field string
		want  denylistAction
	}{
		{tfjson.ManagedResourceMode, "google_test_sdk_resource", "error.code", denylistIgnore},
		{tfjson.ManagedResourceMode, "google_test_sdk_resource", "error.message", denylistIgnore},
		{tfjson.ManagedResourceMode, "google_test_sdk_resource", "error", denylistIgnore},
		{tfjson.ManagedResourceMode, "google_test_sdk_resource", "error_other", denylistNone},
		{tfjson.ManagedResourceMode, "google_test_sdk_resource", "size", denylistAllowZero},
		{tfjson.ManagedResourceMode, "google_test_sdk_resource", "reconciling", denylistIgnore},
		{tfjson.ManagedResourceMode, "google_test_sdk_resource", "creation_timestamp", denylistNone},
		{tfjson.DataResourceMode, "google_test_sdk_resource", "creation_timestamp", denylistIgnore},
	}
	for _, tc := range cases {
		if got := dl.action(tc.mode, tc.res, tc.field); got != tc.want {
			t.Errorf("denylist.action(%s, %q, %q) = %v, want %v", tc.mode, tc.res, tc.field, got, tc.want)
		}
	}

	errYAML := []struct {
		name string
		yaml string
	}{
		{"invalid resource key with label", "google_foo.bar:\n  - a\n"},
		{"invalid data key with label", "data.google_foo.bar:\n  - a\n"},
		{"unsupported modifier", "google_foo:\n  - a?bad\n"},
		{"mid-string wildcard", "google_foo:\n  - a.*.b\n"},
	}
	for _, tc := range errYAML {
		t.Run(tc.name, func(t *testing.T) {
			if err := parseOutputFieldDenylistYAML([]byte(tc.yaml), newOutputFieldDenylist()); err == nil {
				t.Errorf("expected parse error for %s", tc.name)
			}
		})
	}
}

func TestExtendWithOutputFieldChecks_StepSelection(t *testing.T) {
	t.Setenv("TF_ACC", "")
	t.Setenv(EnvCheckOutputFields, "")
	t.Setenv(EnvOutputReportDir, "")

	orig := resource.TestCase{
		Steps: []resource.TestStep{
			{Config: `resource "google_compute_network" "a" {}`},
			{RefreshState: true},
		},
	}
	unchanged := extendWithOutputFieldChecks(t, orig)
	if len(unchanged.Steps[0].ConfigPlanChecks.PostApplyPostRefresh) != 0 ||
		len(unchanged.Steps[1].RefreshPlanChecks.PostRefresh) != 0 {
		t.Fatalf("expected no checks injected when disabled")
	}

	// TF_ACC_CHECK_OUTPUT_FIELDS and TF_ACC_OUTPUT_REPORT_DIR stay off when TF_ACC is unset.
	t.Setenv(EnvCheckOutputFields, "1")
	t.Setenv(EnvOutputReportDir, t.TempDir())
	if got := len(extendWithOutputFieldChecks(t, orig).Steps[0].ConfigPlanChecks.PostApplyPostRefresh); got != 0 {
		t.Fatalf("expected no checks injected when TF_ACC is unset")
	}
	t.Setenv(EnvOutputReportDir, "")

	// Enable TF_ACC=1 and verify exact step injection and preservation.
	t.Setenv("TF_ACC", "1")
	existingPlanCheck := ExpectNoDelete()
	tc := resource.TestCase{
		Steps: []resource.TestStep{
			{
				Config: `resource "google_compute_network_endpoint_group" "neg" {}`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{existingPlanCheck},
				},
			},
			{ResourceName: "google_compute_network_endpoint_group.neg", ImportState: true, ImportStateVerify: true},
			{RefreshState: true},
			{Config: `resource "google_compute_network_endpoint_group" "neg" {}`, PlanOnly: true},
			{Config: `resource "google_compute_network_endpoint_group" "neg" {}`, Destroy: true},
			{Config: `resource "google_compute_network_endpoint_group" "neg" {}`, ExpectError: regexp.MustCompile("err")},
		},
	}

	extended := extendWithOutputFieldChecks(t, tc)

	if got := len(extended.Steps[0].ConfigPlanChecks.PostApplyPreRefresh); got != 1 {
		t.Errorf("step 0 PostApplyPreRefresh count = %d, want 1", got)
	}
	if got := len(extended.Steps[0].ConfigPlanChecks.PostApplyPostRefresh); got != 2 {
		t.Errorf("step 0 PostApplyPostRefresh count = %d, want 2 (1 existing + 1 injected)", got)
	}
	if len(tc.Steps[0].ConfigPlanChecks.PostApplyPostRefresh) != 1 {
		t.Errorf("caller's original ConfigPlanChecks slice was mutated")
	}
	if len(extended.Steps[1].ConfigPlanChecks.PostApplyPostRefresh) != 0 {
		t.Errorf("step 1 (ImportState) should not have ConfigPlanChecks")
	}
	if got := len(extended.Steps[2].RefreshPlanChecks.PostRefresh); got != 1 {
		t.Errorf("step 2 (RefreshState) PostRefresh count = %d, want 1", got)
	}
	for _, i := range []int{3, 4, 5} {
		if len(extended.Steps[i].ConfigPlanChecks.PostApplyPreRefresh) != 0 ||
			len(extended.Steps[i].ConfigPlanChecks.PostApplyPostRefresh) != 0 {
			t.Errorf("step %d should not have output-field plan checks injected", i)
		}
	}
}

func TestPackageOutputCollector_PassiveSplitAcrossTwoTestsAndDenylist(t *testing.T) {
	idx := syntheticOutputSchemaIndex()
	dl := newOutputFieldDenylist()
	if err := parseOutputFieldDenylistYAML([]byte(`
google_test_sdk_resource:
  - error.*
  - size?zero
  - reconciling?zero
`), dl); err != nil {
		t.Fatal(err)
	}

	collector := newPackageOutputCollector("compute", idx, dl, outputCheckError, "")

	// Test 1 ("basic"): populates id, creation_timestamp, secret_token, effective_labels, tags,
	// size=0, reconciling=false. Leaves used_by, cdn_policy, and resource_status empty.
	// Also includes a helper resource owned by "pubsub" with unset output (must be ignored in "compute")
	// and a non-google resource (ignored).
	test1Plan := &tfjson.Plan{
		PriorState: &tfjson.State{
			Values: &tfjson.StateValues{
				RootModule: &tfjson.StateModule{
					Resources: []*tfjson.StateResource{
						{
							Mode:            tfjson.ManagedResourceMode,
							Type:            "time_sleep",
							Address:         "time_sleep.wait",
							AttributeValues: map[string]interface{}{"id": "123"},
						},
						{
							Mode:            tfjson.ManagedResourceMode,
							Type:            "google_test_helper_resource",
							Address:         "google_test_helper_resource.dep",
							AttributeValues: map[string]interface{}{"creation_timestamp": ""},
						},
						{
							Mode:    tfjson.ManagedResourceMode,
							Type:    "google_test_sdk_resource",
							Address: "google_test_sdk_resource.basic",
							AttributeValues: map[string]interface{}{
								"id":                 "res-1",
								"creation_timestamp": "2026-12-23T00:00:00Z",
								"secret_token":       "SUPER-SECRET-TOKEN-VALUE",
								"size":               json.Number("0"),
								"reconciling":        false,
								"tags":               []interface{}{"t1"},
								"effective_labels":   map[string]interface{}{"env": "test"},
								"error":              []interface{}{},
								"used_by":            []interface{}{},
								"resource_status":    []interface{}{},
								"cdn_policy":         []interface{}{},
							},
						},
					},
				},
			},
		},
	}

	var resp plancheck.CheckPlanResponse
	(&outputFieldPlanCheck{
		collector: collector,
		testName:  "TestAccSynthetic_basic",
		stepNum:   1,
		phase:     "post_apply_pre_refresh",
	}).CheckPlan(context.Background(), plancheck.CheckPlanRequest{Plan: test1Plan}, &resp)

	// With only Test 1: error.* and size/reconciling are denylisted, helper pubsub resource is skipped,
	// so ONLY the remaining unpopulated compute fields should fail.
	var stderr bytes.Buffer
	if code := finalizePackageOutputCheck(collector, 0, &stderr); code != 1 {
		t.Fatalf("expected exitCode 1 with only Test 1, got %d:\n%s", code, stderr.String())
	}
	gotErr := stderr.String()
	for _, want := range []string{
		"cdn_policy.signed_url_key_names: PARENT_ABSENT",
		"resource_status.effective_metadata.enable_oslogin: PARENT_ABSENT",
		"resource_status.physical_host: PARENT_ABSENT",
		"used_by.reference: PARENT_ABSENT",
	} {
		if !strings.Contains(gotErr, want) {
			t.Errorf("expected %q in failure output:\n%s", want, gotErr)
		}
	}
	for _, notWant := range []string{"error.code", "error.message", "size", "reconciling", "google_test_helper_resource"} {
		if strings.Contains(gotErr, notWant) {
			t.Errorf("unexpected %q in failure output:\n%s", notWant, gotErr)
		}
	}

	// Same state in warn mode prints WARN and returns 0.
	collector.checkMode = outputCheckWarn
	stderr.Reset()
	if code := finalizePackageOutputCheck(collector, 0, &stderr); code != 0 {
		t.Fatalf("expected exitCode 0 in warn mode, got %d", code)
	}
	if !strings.Contains(stderr.String(), "WARN: TF_ACC_CHECK_OUTPUT_FIELDS (package compute):") {
		t.Errorf("expected WARN prefix in stderr:\n%s", stderr.String())
	}

	// Test 2 ("full"): populates the remaining fields on a second test in the same package.
	collector.checkMode = outputCheckError
	test2Plan := &tfjson.Plan{
		PriorState: &tfjson.State{
			Values: &tfjson.StateValues{
				RootModule: &tfjson.StateModule{
					Resources: []*tfjson.StateResource{
						{
							Mode:    tfjson.ManagedResourceMode,
							Type:    "google_test_sdk_resource",
							Address: "google_test_sdk_resource.full",
							AttributeValues: map[string]interface{}{
								"id": "res-2",
								"used_by": []interface{}{
									map[string]interface{}{"reference": "https://compute.googleapis.com/.../proxies/p1"},
								},
								"resource_status": []interface{}{
									map[string]interface{}{
										"physical_host": "host-1",
										"effective_metadata": []interface{}{
											map[string]interface{}{"enable_oslogin": true},
										},
									},
								},
								"cdn_policy": []interface{}{
									map[string]interface{}{
										"signed_url_key_names": []interface{}{"key-1"},
									},
								},
							},
						},
					},
					ChildModules: []*tfjson.StateModule{
						{
							Address: "module.child",
							Resources: []*tfjson.StateResource{
								{
									Mode:    tfjson.DataResourceMode,
									Type:    "google_test_sdk_resource",
									Address: "module.child.data.google_test_sdk_resource.d",
									AttributeValues: map[string]interface{}{
										"creation_timestamp": "2026-12-23T00:00:01Z",
									},
								},
							},
						},
					},
				},
			},
		},
	}

	(&outputFieldPlanCheck{
		collector: collector,
		testName:  "TestAccSynthetic_full",
		stepNum:   1,
		phase:     "post_apply_post_refresh",
	}).CheckPlan(context.Background(), plancheck.CheckPlanRequest{Plan: test2Plan}, &resp)

	reportDir := t.TempDir()
	collector.reportDir = reportDir
	stderr.Reset()
	if code := finalizePackageOutputCheck(collector, 0, &stderr); code != 0 {
		t.Fatalf("expected exitCode 0 across union of Test 1 + Test 2, got %d:\n%s", code, stderr.String())
	}

	// Verify sensitive-safe JSONL report includes denylist annotations and zero secret leakage.
	matches, err := filepath.Glob(filepath.Join(reportDir, "output-fields-compute-*.jsonl"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected 1 JSONL report file, got %v (err=%v)", matches, err)
	}
	rawBytes, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawBytes), "SUPER-SECRET-TOKEN-VALUE") {
		t.Fatalf("sensitive raw attribute value leaked into JSONL report")
	}

	var foundDenylistedError, foundAllowZeroSize, foundChildDS bool
	scanner := bufio.NewScanner(strings.NewReader(string(rawBytes)))
	for scanner.Scan() {
		var e OutputFieldReportEntry
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			t.Fatalf("invalid JSONL line: %v", err)
		}
		if e.FieldPath == "error.code" && e.Denylisted == "ignore" {
			foundDenylistedError = true
		}
		if e.FieldPath == "size" && e.Denylisted == "allow_zero" {
			foundAllowZeroSize = true
		}
		if e.Address == "module.child.data.google_test_sdk_resource.d" && e.Status == OutputFieldPopulated {
			foundChildDS = true
		}
	}
	if !foundDenylistedError || !foundAllowZeroSize || !foundChildDS {
		t.Errorf("missing expected report entries: error=%v size=%v childDS=%v", foundDenylistedError, foundAllowZeroSize, foundChildDS)
	}
}

func TestPackageOutputCollector_ZeroHintAndNonZeroExit(t *testing.T) {
	idx := syntheticOutputSchemaIndex()
	collector := newPackageOutputCollector("compute", idx, newOutputFieldDenylist(), outputCheckError, "")

	collector.observeState("TestAccSynthetic_zero", &tfjson.State{
		Values: &tfjson.StateValues{
			RootModule: &tfjson.StateModule{
				Resources: []*tfjson.StateResource{
					{
						Mode:    tfjson.ManagedResourceMode,
						Type:    "google_test_sdk_resource",
						Address: "google_test_sdk_resource.a",
						AttributeValues: map[string]interface{}{
							"size": json.Number("0"),
						},
					},
				},
			},
		},
	}, 1, "post_apply_post_refresh")

	var stderr bytes.Buffer
	if code := finalizePackageOutputCheck(collector, 0, &stderr); code != 1 {
		t.Fatalf("expected exitCode 1, got %d", code)
	}
	if !strings.Contains(stderr.String(), "size: ZERO_OR_UNSET") || !strings.Contains(stderr.String(), "size?zero") {
		t.Errorf("expected ZERO_OR_UNSET + size?zero denylist hint, got:\n%s", stderr.String())
	}

	// Preserve non-zero m.Run() exit code without adding output-field noise.
	stderr.Reset()
	if code := finalizePackageOutputCheck(collector, 2, &stderr); code != 2 {
		t.Fatalf("expected exitCode 2 preserved, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Errorf("expected no extra stderr output when m.Run() already failed, got:\n%s", stderr.String())
	}
}
