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
				{Name: "secret_token", Type: tftypes.String, Computed: true, Sensitive: true},
				{Name: "size", Type: tftypes.Number, Computed: true},
				{Name: "reconciling", Type: tftypes.Bool, Computed: true},
				{Name: "tags", Type: tftypes.List{ElementType: tftypes.String}, Computed: true},
				{Name: "effective_labels", Type: tftypes.Map{ElementType: tftypes.String}, Computed: true},
				{Name: "api_defaulted", Type: tftypes.String, Optional: true, Computed: true},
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

	v5DataSource := &tfprotov5.Schema{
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
				tfjson.DataResourceMode, "google_test_sdk_resource", "compute", v5DataSource, true,
			),
			{Mode: tfjson.ManagedResourceMode, Type: "google_test_fw_resource"}: buildResourceOutputSchemaFromV6(
				tfjson.ManagedResourceMode, "google_test_fw_resource", "storage", v6FrameworkResource, false,
			),
			{Mode: tfjson.ManagedResourceMode, Type: "google_test_unmapped_owner"}: buildResourceOutputSchemaFromV5(
				tfjson.ManagedResourceMode, "google_test_unmapped_owner", "legacy_alias", v5DataSource, true,
			),
		},
	}
}

func TestOutputFieldSchemaDiscovery_LiveProvider(t *testing.T) {
	idx, err := loadProviderOutputSchemas()
	if err != nil {
		t.Fatalf("loadProviderOutputSchemas() error = %v", err)
	}

	// SDKv2 resource schema and owning package.
	neg, ok := idx.get(tfjson.ManagedResourceMode, "google_compute_network_endpoint_group")
	if !ok {
		t.Fatalf("expected google_compute_network_endpoint_group in SDKv2 schema index")
	}
	if !neg.IsSDKv2 {
		t.Errorf("expected google_compute_network_endpoint_group IsSDKv2 = true")
	}
	if neg.OwnerPackage != "compute" {
		t.Errorf("google_compute_network_endpoint_group OwnerPackage = %q, want %q", neg.OwnerPackage, "compute")
	}
	if node, ok := neg.NodesByPath["self_link"]; !ok || !node.IsOutputOnly {
		t.Errorf("expected self_link to be IsOutputOnly on google_compute_network_endpoint_group, got %+v (ok=%v)", node, ok)
	}
	if !slices.Contains(neg.OutputLeaves, "self_link") {
		t.Errorf("expected OutputLeaves to include self_link, got %v", neg.OutputLeaves)
	}

	// Data source schema with distinct mode and owning package.
	ds, ok := idx.get(tfjson.DataResourceMode, "google_compute_network_endpoint_group")
	if !ok {
		t.Fatalf("expected data.google_compute_network_endpoint_group in schema index")
	}
	if ds.OwnerPackage != "compute" {
		t.Errorf("data.google_compute_network_endpoint_group OwnerPackage = %q, want %q", ds.OwnerPackage, "compute")
	}

	// Data source whose registry ProductName ("billing") differs from Go package ("cloudbilling").
	billingDS, ok := idx.get(tfjson.DataResourceMode, "google_billing_account")
	if !ok {
		t.Fatalf("expected data.google_billing_account in schema index")
	}
	if billingDS.OwnerPackage != "cloudbilling" {
		t.Errorf("data.google_billing_account OwnerPackage = %q, want %q", billingDS.OwnerPackage, "cloudbilling")
	}

	// Plugin Framework resource with IsSDKv2 = false and owning package.
	fw, ok := idx.get(tfjson.ManagedResourceMode, "google_storage_notification")
	if !ok {
		t.Fatalf("expected google_storage_notification (Plugin Framework) in schema index")
	}
	if fw.IsSDKv2 {
		t.Errorf("expected google_storage_notification IsSDKv2 = false")
	}
	if fw.OwnerPackage != "storage" {
		t.Errorf("google_storage_notification OwnerPackage = %q, want %q", fw.OwnerPackage, "storage")
	}

	// Test-only provider config data sources.
	sdkCfg, ok := idx.get(tfjson.DataResourceMode, "google_provider_config_sdk")
	if !ok || sdkCfg.OwnerPackage != "provider" {
		t.Errorf("google_provider_config_sdk = %+v (ok=%v), want OwnerPackage=provider", sdkCfg, ok)
	}
	fwCfg, ok := idx.get(tfjson.DataResourceMode, "google_provider_config_plugin_framework")
	if !ok || fwCfg.OwnerPackage != "fwprovider" || fwCfg.IsSDKv2 {
		t.Errorf("google_provider_config_plugin_framework = %+v (ok=%v), want OwnerPackage=fwprovider IsSDKv2=false", fwCfg, ok)
	}
}

func TestOutputFieldSchemaLeaves(t *testing.T) {
	idx := syntheticOutputSchemaIndex()

	sdkSchema, _ := idx.get(tfjson.ManagedResourceMode, "google_test_sdk_resource")
	wantSDKLeaves := []string{
		"cdn_policy.signed_url_key_names",
		"creation_timestamp",
		"effective_labels",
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

	sdkNonZero := map[string]interface{}{
		"size":        json.Number("5"),
		"reconciling": true,
		"tags":        []interface{}{"a"},
	}
	for _, f := range []string{"size", "reconciling", "tags"} {
		if got := evaluateOutputField(sdkNonZero, sdkSchema, f); got != OutputFieldPopulated {
			t.Errorf("SDKv2 non-zero evaluateOutputField(%q) = %s, want POPULATED", f, got)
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

func TestParseOutputFieldSelectorAndMatch(t *testing.T) {
	cases := []struct {
		raw       string
		wantMode  tfjson.ResourceMode
		wantType  string
		wantAddr  string
		match     []string
		noMatch   []string
		expectErr bool
	}{
		{
			raw:      "google_compute_instance",
			wantMode: tfjson.ManagedResourceMode,
			wantType: "google_compute_instance",
			match:    []string{"google_compute_instance.a", "google_compute_instance.b[0]"},
		},
		{
			raw:      "data.google_compute_instance",
			wantMode: tfjson.DataResourceMode,
			wantType: "google_compute_instance",
			match:    []string{"data.google_compute_instance.a"},
		},
		{
			raw:      "google_compute_instance.primary",
			wantMode: tfjson.ManagedResourceMode,
			wantType: "google_compute_instance",
			wantAddr: "google_compute_instance.primary",
			match:    []string{"google_compute_instance.primary", "google_compute_instance.primary[0]", `google_compute_instance.primary["k"]`},
			noMatch:  []string{"google_compute_instance.secondary"},
		},
		{
			raw:      "google_compute_instance.primary[0]",
			wantMode: tfjson.ManagedResourceMode,
			wantType: "google_compute_instance",
			wantAddr: "google_compute_instance.primary[0]",
			match:    []string{"google_compute_instance.primary[0]"},
			noMatch:  []string{"google_compute_instance.primary[1]"},
		},
		{
			raw:      "data.google_compute_instance.primary",
			wantMode: tfjson.DataResourceMode,
			wantType: "google_compute_instance",
			wantAddr: "data.google_compute_instance.primary",
			match:    []string{"data.google_compute_instance.primary"},
			noMatch:  []string{"data.google_compute_instance.other"},
		},
		{
			raw:      "module.net.google_compute_instance.primary",
			wantMode: tfjson.ManagedResourceMode,
			wantType: "google_compute_instance",
			wantAddr: "module.net.google_compute_instance.primary",
			match:    []string{"module.net.google_compute_instance.primary", "module.net.google_compute_instance.primary[0]"},
			noMatch:  []string{"google_compute_instance.primary"},
		},
		{raw: "", expectErr: true},
		{raw: "data.", expectErr: true},
		{raw: "google_foo.", expectErr: true},
		{raw: "module.only", expectErr: true},
	}

	for _, tc := range cases {
		sel, err := parseOutputFieldSelector(tc.raw)
		if tc.expectErr {
			if err == nil {
				t.Errorf("parseOutputFieldSelector(%q) expected error, got %+v", tc.raw, sel)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseOutputFieldSelector(%q) unexpected error: %v", tc.raw, err)
			continue
		}
		if sel.mode != tc.wantMode || sel.resType != tc.wantType || sel.address != tc.wantAddr {
			t.Errorf("parseOutputFieldSelector(%q) = %+v, want mode=%s type=%s addr=%s", tc.raw, sel, tc.wantMode, tc.wantType, tc.wantAddr)
		}
		for _, addr := range tc.match {
			res := &tfjson.StateResource{Mode: tc.wantMode, Type: tc.wantType, Address: addr}
			if !sel.matches(res) {
				t.Errorf("selector %q should match %q", tc.raw, addr)
			}
		}
		for _, addr := range tc.noMatch {
			res := &tfjson.StateResource{Mode: tc.wantMode, Type: tc.wantType, Address: addr}
			if sel.matches(res) {
				t.Errorf("selector %q should NOT match %q", tc.raw, addr)
			}
		}
	}
}

func TestParseOutputFieldSpecEnv(t *testing.T) {
	idx := syntheticOutputSchemaIndex()

	exps, err := parseOutputFieldSpecEnv(
		"google_test_sdk_resource:creation_timestamp,size?zero,used_by.reference; data.google_test_sdk_resource:creation_timestamp",
		EnvAssertOutputFields, idx,
	)
	if err != nil {
		t.Fatalf("parseOutputFieldSpecEnv inline error = %v", err)
	}
	if len(exps) != 4 {
		t.Fatalf("got %d expectations, want 4: %+v", len(exps), exps)
	}

	var foundZero bool
	for _, e := range exps {
		if e.fieldPath == "size" && e.allowZero {
			foundZero = true
		}
	}
	if !foundZero {
		t.Errorf("expected size expectation to have allowZero=true")
	}

	specFile := filepath.Join(t.TempDir(), "spec.json")
	if err := os.WriteFile(specFile, []byte(`{"data.google_test_sdk_resource": ["*"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	jsonExps, err := parseOutputFieldSpecEnv("@"+specFile, EnvAssertOutputFields, idx)
	if err != nil {
		t.Fatalf("parseOutputFieldSpecEnv JSON error = %v", err)
	}
	if len(jsonExps) != 1 || jsonExps[0].fieldPath != "creation_timestamp" {
		t.Errorf("unexpected wildcard JSON expectations: %+v", jsonExps)
	}

	errCases := []struct {
		name        string
		spec        string
		wantContain string
	}{
		{"unknown resource", "google_does_not_exist:foo", "unknown resource type"},
		{"unknown field with index hint", "google_test_sdk_resource:used_by.0.reference", "index-free schema path"},
		{"unknown field with count hint", "google_test_sdk_resource:used_by.#", "index-free schema path"},
		{"non-computed field", "google_test_sdk_resource:name", "is not Computed"},
		{"bad modifier", "google_test_sdk_resource:size?invalid", "unsupported modifier"},
		{"missing colon", "google_test_sdk_resource", "invalid entry"},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseOutputFieldSpecEnv(tc.spec, EnvAssertOutputFields, idx)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantContain)
			}
			if !strings.Contains(err.Error(), tc.wantContain) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantContain)
			}
		})
	}
}

func TestExtendWithOutputFieldChecks_StepSelection(t *testing.T) {
	t.Setenv("TF_ACC", "")
	t.Setenv(EnvAssertOutputFields, "")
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
		t.Fatalf("expected no checks injected when output-field tracking is disabled")
	}

	// TF_ACC_ASSERT_OUTPUT_FIELDS alone without TF_ACC does not enable tracking during unit tests.
	t.Setenv(EnvAssertOutputFields, "google_compute_network_endpoint_group:self_link")
	stillUnchanged := extendWithOutputFieldChecks(t, orig)
	if len(stillUnchanged.Steps[0].ConfigPlanChecks.PostApplyPostRefresh) != 0 {
		t.Fatalf("expected no checks injected when TF_ACC is unset")
	}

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
	for _, idx := range []int{3, 4, 5} {
		if len(extended.Steps[idx].ConfigPlanChecks.PostApplyPreRefresh) != 0 ||
			len(extended.Steps[idx].ConfigPlanChecks.PostApplyPostRefresh) != 0 {
			t.Errorf("step %d should not have output-field plan checks injected", idx)
		}
	}
}

func TestPackageOutputCollector_SplitAcrossTwoTestsAndReport(t *testing.T) {
	idx := syntheticOutputSchemaIndex()
	reportDir := t.TempDir()

	collector := newPackageOutputCollector("compute", idx)
	if err := collector.configure(
		"google_test_sdk_resource:creation_timestamp,used_by.reference,cdn_policy.signed_url_key_names,size?zero",
		reportDir,
		"",
		true,
	); err != nil {
		t.Fatalf("configure() error = %v", err)
	}

	// Test 1 ("basic"): populates creation_timestamp and size=0, leaves used_by & cdn_policy absent.
	// Also includes a non-google resource (ignored) and a sensitive field (must never leak to report).
	test1Plan := &tfjson.Plan{
		PriorState: &tfjson.State{
			Values: &tfjson.StateValues{
				RootModule: &tfjson.StateModule{
					Resources: []*tfjson.StateResource{
						{
							Mode:    tfjson.ManagedResourceMode,
							Type:    "time_sleep",
							Address: "time_sleep.wait",
							AttributeValues: map[string]interface{}{
								"id": "123",
							},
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
								"used_by":            []interface{}{},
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

	// After only Test 1, package check should fail on used_by.reference and cdn_policy.signed_url_key_names.
	var stderr bytes.Buffer
	if code := finalizePackageOutputCheck(collector, 0, &stderr); code != 1 {
		t.Fatalf("expected exitCode 1 with only Test 1 run, got %d (stderr=%q)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "used_by.reference") || !strings.Contains(stderr.String(), "cdn_policy.signed_url_key_names") {
		t.Errorf("stderr missing expected failure details:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "TestAccSynthetic_basic") {
		t.Errorf("stderr should name observing test:\n%s", stderr.String())
	}

	// Test 2 ("full"): populates cdn_policy.signed_url_key_names and (via post-refresh) used_by.reference,
	// plus a child module data source.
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
								"id":                 "res-2",
								"creation_timestamp": "",
								"used_by": []interface{}{
									map[string]interface{}{"reference": "https://compute.googleapis.com/.../proxies/p1"},
								},
								"cdn_policy": []interface{}{
									map[string]interface{}{
										"cache_mode":           "CACHE_ALL_STATIC",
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

	// Reset reportDir so we inspect the clean final report after both tests.
	finalReportDir := t.TempDir()
	collector.reportDir = finalReportDir
	stderr.Reset()
	if code := finalizePackageOutputCheck(collector, 0, &stderr); code != 0 {
		t.Fatalf("expected exitCode 0 across union of Test 1 + Test 2, got %d:\n%s", code, stderr.String())
	}

	// Verify sensitive-safe JSONL report.
	matches, err := filepath.Glob(filepath.Join(finalReportDir, "output-fields-compute-*.jsonl"))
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

	var decoded []OutputFieldReportEntry
	scanner := bufio.NewScanner(strings.NewReader(string(rawBytes)))
	for scanner.Scan() {
		var e OutputFieldReportEntry
		if err := json.Unmarshal(scanner.Bytes(), &e); err != nil {
			t.Fatalf("invalid JSONL line: %v", err)
		}
		decoded = append(decoded, e)
	}

	var foundUsedBy, foundChildDS bool
	for _, e := range decoded {
		if e.Package != "compute" {
			t.Errorf("report entry Package = %q, want compute", e.Package)
		}
		if e.TestName == "TestAccSynthetic_full" && e.FieldPath == "used_by.reference" {
			foundUsedBy = true
			if e.Status != OutputFieldPopulated || e.Phase != "post_apply_post_refresh" {
				t.Errorf("used_by.reference entry = %+v, want POPULATED at post_apply_post_refresh", e)
			}
		}
		if e.Address == "module.child.data.google_test_sdk_resource.d" && e.FieldPath == "creation_timestamp" {
			foundChildDS = true
			if e.Status != OutputFieldPopulated || e.Mode != string(tfjson.DataResourceMode) {
				t.Errorf("child module data source entry = %+v, want POPULATED data mode", e)
			}
		}
	}
	if !foundUsedBy || !foundChildDS {
		t.Errorf("missing expected report entries: foundUsedBy=%v foundChildDS=%v", foundUsedBy, foundChildDS)
	}
}

func TestPackageOutputCollector_PackageOwnershipAndZeroValues(t *testing.T) {
	idx := syntheticOutputSchemaIndex()

	// 1. Expectation for compute resource is skipped cleanly when running package "pubsub".
	pubsubCollector := newPackageOutputCollector("pubsub", idx)
	if err := pubsubCollector.configure("google_test_sdk_resource:creation_timestamp", "", "", true); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if code := finalizePackageOutputCheck(pubsubCollector, 0, &stderr); code != 0 {
		t.Fatalf("expected non-owning package pubsub to pass, got %d:\n%s", code, stderr.String())
	}

	// 2. Same expectation fails in owning package "compute" when no test observed the resource.
	computeCollector := newPackageOutputCollector("compute", idx)
	if err := computeCollector.configure("google_test_sdk_resource:creation_timestamp", "", "", true); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	if code := finalizePackageOutputCheck(computeCollector, 0, &stderr); code != 1 {
		t.Fatalf("expected owning package compute to fail when 0 tests observed resource, got %d", code)
	}
	if !strings.Contains(stderr.String(), `no test in package "compute" observed`) {
		t.Errorf("unexpected stderr:\n%s", stderr.String())
	}

	// 3. SDKv2 zero value fails without ?zero and reports actionable hint.
	zeroCollector := newPackageOutputCollector("compute", idx)
	if err := zeroCollector.configure("google_test_sdk_resource:size", "", "", true); err != nil {
		t.Fatal(err)
	}
	zeroCollector.observeState("TestAccSynthetic_zero", &tfjson.State{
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

	stderr.Reset()
	if code := finalizePackageOutputCheck(zeroCollector, 0, &stderr); code != 1 {
		t.Fatalf("expected ZERO_OR_UNSET failure without ?zero, got %d", code)
	}
	if !strings.Contains(stderr.String(), "ZERO_OR_UNSET") || !strings.Contains(stderr.String(), "?zero") {
		t.Errorf("expected ZERO_OR_UNSET + ?zero hint, got:\n%s", stderr.String())
	}

	// 4. Non-zero m.Run() exit code is preserved without piling on output-field failure noise.
	stderr.Reset()
	if code := finalizePackageOutputCheck(zeroCollector, 2, &stderr); code != 2 {
		t.Fatalf("expected exitCode 2 preserved, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Errorf("expected no extra stderr output when m.Run() already failed, got:\n%s", stderr.String())
	}

	// 5. Resource with unmapped owner falls back to enforcing in whichever package observes it.
	unmappedPubsub := newPackageOutputCollector("pubsub", idx)
	if err := unmappedPubsub.configure("google_test_unmapped_owner:creation_timestamp", "", "", true); err != nil {
		t.Fatal(err)
	}
	if code := finalizePackageOutputCheck(unmappedPubsub, 0, &stderr); code != 0 {
		t.Fatalf("expected unmapped owner not observed in pubsub to pass, got %d", code)
	}
	unmappedBilling := newPackageOutputCollector("cloudbilling", idx)
	if err := unmappedBilling.configure("google_test_unmapped_owner:creation_timestamp", "", "", true); err != nil {
		t.Fatal(err)
	}
	unmappedBilling.observeState("TestAccBilling_basic", &tfjson.State{
		Values: &tfjson.StateValues{
			RootModule: &tfjson.StateModule{
				Resources: []*tfjson.StateResource{
					{
						Mode:            tfjson.ManagedResourceMode,
						Type:            "google_test_unmapped_owner",
						Address:         "google_test_unmapped_owner.a",
						AttributeValues: map[string]interface{}{"creation_timestamp": ""},
					},
				},
			},
		},
	}, 1, "post_apply_post_refresh")
	stderr.Reset()
	if code := finalizePackageOutputCheck(unmappedBilling, 0, &stderr); code != 1 {
		t.Fatalf("expected unmapped owner observed unset in cloudbilling to fail, got %d", code)
	}
}
