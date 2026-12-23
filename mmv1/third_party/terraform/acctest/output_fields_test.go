package acctest

import (
	"bufio"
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
		schemas: map[schemaLookupKey]*resourceOutputSchema{
			{Mode: tfjson.ManagedResourceMode, Type: "google_test_sdk_resource"}: buildResourceOutputSchemaFromV5(
				tfjson.ManagedResourceMode, "google_test_sdk_resource", v5Resource, true,
			),
			{Mode: tfjson.DataResourceMode, Type: "google_test_sdk_resource"}: buildResourceOutputSchemaFromV5(
				tfjson.DataResourceMode, "google_test_sdk_resource", v5DataSource, true,
			),
			{Mode: tfjson.ManagedResourceMode, Type: "google_test_fw_resource"}: buildResourceOutputSchemaFromV6(
				tfjson.ManagedResourceMode, "google_test_fw_resource", v6FrameworkResource, false,
			),
		},
	}
}

func TestOutputFieldSchemaDiscovery_LiveProvider(t *testing.T) {
	idx, err := loadProviderOutputSchemas()
	if err != nil {
		t.Fatalf("loadProviderOutputSchemas() error = %v", err)
	}

	// Verify an SDKv2 resource schema is loaded with nested & top-level outputs.
	neg, ok := idx.get(tfjson.ManagedResourceMode, "google_compute_network_endpoint_group")
	if !ok {
		t.Fatalf("expected google_compute_network_endpoint_group in SDKv2 schema index")
	}
	if !neg.IsSDKv2 {
		t.Errorf("expected google_compute_network_endpoint_group IsSDKv2 = true")
	}
	if node, ok := neg.NodesByPath["self_link"]; !ok || !node.IsOutputOnly {
		t.Errorf("expected self_link to be IsOutputOnly on google_compute_network_endpoint_group, got %+v (ok=%v)", node, ok)
	}
	if !slices.Contains(neg.OutputLeaves, "self_link") {
		t.Errorf("expected OutputLeaves to include self_link, got %v", neg.OutputLeaves)
	}

	// Verify a data source schema is loaded distinctly under DataResourceMode.
	ds, ok := idx.get(tfjson.DataResourceMode, "google_compute_network_endpoint_group")
	if !ok {
		t.Fatalf("expected data.google_compute_network_endpoint_group in schema index")
	}
	if _, ok := ds.NodesByPath["self_link"]; !ok {
		t.Errorf("expected self_link on data.google_compute_network_endpoint_group")
	}

	// Verify a Plugin Framework resource is loaded with IsSDKv2 = false.
	fw, ok := idx.get(tfjson.ManagedResourceMode, "google_storage_notification")
	if !ok {
		t.Fatalf("expected google_storage_notification (Plugin Framework) in schema index")
	}
	if fw.IsSDKv2 {
		t.Errorf("expected google_storage_notification IsSDKv2 = false")
	}
	if node, ok := fw.NodesByPath["self_link"]; !ok || !node.IsOutputOnly {
		t.Errorf("expected self_link to be IsOutputOnly on google_storage_notification, got %+v (ok=%v)", node, ok)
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
	// Optional+Computed should be IsComputed but not IsOutputOnly.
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
		{"id", OutputFieldUnset}, // nil
		{"size", OutputFieldZeroOrUnset},
		{"reconciling", OutputFieldZeroOrUnset},
		{"tags", OutputFieldUnset},
		{"effective_labels", OutputFieldPopulated},
		{"used_by", OutputFieldUnset},
		{"used_by.reference", OutputFieldParentAbsent},
		{"resource_status", OutputFieldPopulated},
		{"resource_status.physical_host", OutputFieldPopulated}, // element 1 is populated
		{"resource_status.effective_metadata.enable_oslogin", OutputFieldPopulated},
		{"cdn_policy.signed_url_key_names", OutputFieldPopulated},
	}
	for _, tc := range sdkCases {
		if got := evaluateOutputField(sdkAttrs, sdkSchema, tc.field); got != tc.want {
			t.Errorf("SDKv2 evaluateOutputField(%q) = %s, want %s", tc.field, got, tc.want)
		}
	}

	// Non-zero SDKv2 number and true bool are POPULATED.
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

	// Plugin Framework distinguishes explicit 0/false from null.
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

	// Inline spec with multiple selectors, ?zero modifier, and data source.
	exps, err := parseOutputFieldSpecEnv(
		"google_test_sdk_resource:creation_timestamp,size?zero,used_by.reference; data.google_test_sdk_resource:creation_timestamp",
		false, EnvAssertOutputFields, idx,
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

	// JSON file spec with wildcard expansion.
	specFile := filepath.Join(t.TempDir(), "spec.json")
	if err := os.WriteFile(specFile, []byte(`{"data.google_test_sdk_resource": ["*"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	jsonExps, err := parseOutputFieldSpecEnv("@"+specFile, true, EnvAssertOutputFields, idx)
	if err != nil {
		t.Fatalf("parseOutputFieldSpecEnv JSON error = %v", err)
	}
	if len(jsonExps) != 1 || jsonExps[0].fieldPath != "creation_timestamp" || !jsonExps[0].requireResource {
		t.Errorf("unexpected wildcard JSON expectations: %+v", jsonExps)
	}

	// Error cases.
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
			_, err := parseOutputFieldSpecEnv(tc.spec, false, EnvAssertOutputFields, idx)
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
	// When no env vars or assertions are active, TestCase is returned unchanged.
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

	// Enable tracking via env var and verify exact step injection and preservation.
	t.Setenv(EnvAssertOutputFields, "google_compute_network_endpoint_group:self_link")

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

	// Step 0 (Config): existing check preserved + our PreRefresh & PostRefresh checks injected.
	if got := len(extended.Steps[0].ConfigPlanChecks.PostApplyPreRefresh); got != 1 {
		t.Errorf("step 0 PostApplyPreRefresh count = %d, want 1", got)
	}
	if got := len(extended.Steps[0].ConfigPlanChecks.PostApplyPostRefresh); got != 2 {
		t.Errorf("step 0 PostApplyPostRefresh count = %d, want 2 (1 existing + 1 injected)", got)
	}
	// Ensure caller's original slice was not mutated.
	if len(tc.Steps[0].ConfigPlanChecks.PostApplyPostRefresh) != 1 {
		t.Errorf("caller's original ConfigPlanChecks slice was mutated")
	}
	// Step 1 (ImportState): skipped.
	if len(extended.Steps[1].ConfigPlanChecks.PostApplyPostRefresh) != 0 {
		t.Errorf("step 1 (ImportState) should not have ConfigPlanChecks")
	}
	// Step 2 (RefreshState): RefreshPlanChecks.PostRefresh injected.
	if got := len(extended.Steps[2].RefreshPlanChecks.PostRefresh); got != 1 {
		t.Errorf("step 2 (RefreshState) PostRefresh count = %d, want 1", got)
	}
	// Steps 3-5 (PlanOnly, Destroy, ExpectError): skipped.
	for _, idx := range []int{3, 4, 5} {
		if len(extended.Steps[idx].ConfigPlanChecks.PostApplyPreRefresh) != 0 ||
			len(extended.Steps[idx].ConfigPlanChecks.PostApplyPostRefresh) != 0 {
			t.Errorf("step %d should not have output-field plan checks injected", idx)
		}
	}
}

func TestOutputFieldSession_MultiStepUnionAndReporting(t *testing.T) {
	idx := syntheticOutputSchemaIndex()
	reportDir := t.TempDir()

	session := &outputFieldSession{
		testName:          "TestAccSynthetic_multiStep",
		schemaIndex:       idx,
		reportDir:         reportDir,
		observeAll:        true,
		observedResources: make(map[observedResourceKey]struct{}),
		observedFields:    make(map[observedFieldKey]observedFieldRecord),
	}

	exps, err := parseOutputFieldSpecEnv(
		"google_test_sdk_resource:creation_timestamp,used_by.reference,size?zero",
		true, EnvAssertOutputFields, idx,
	)
	if err != nil {
		t.Fatal(err)
	}
	session.expectations = exps

	// Step 1 pre-refresh: used_by is still empty; non-google resource should be ignored;
	// sensitive value must never leak into the JSONL report.
	step1Pre := &tfjson.Plan{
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
							Address: "google_test_sdk_resource.default",
							AttributeValues: map[string]interface{}{
								"id":                 "res-1",
								"creation_timestamp": "2026-12-23T00:00:00Z",
								"secret_token":       "SUPER-SECRET-TOKEN-VALUE",
								"size":               json.Number("0"),
								"used_by":            []interface{}{},
							},
						},
					},
				},
			},
		},
	}

	check1Pre := &outputFieldPlanCheck{session: session, stepNum: 1, phase: "post_apply_pre_refresh"}
	var resp plancheck.CheckPlanResponse
	check1Pre.CheckPlan(context.Background(), plancheck.CheckPlanRequest{Plan: step1Pre}, &resp)
	if resp.Error != nil {
		t.Fatalf("unexpected CheckPlan error: %v", resp.Error)
	}

	// Before step 1 post-refresh, used_by.reference should fail with PARENT_ABSENT.
	if failures := session.evaluateExpectationsLocked(); len(failures) != 1 || !strings.Contains(failures[0], "PARENT_ABSENT") {
		t.Fatalf("expected 1 PARENT_ABSENT failure before refresh, got: %v", failures)
	}

	// Step 1 post-refresh: cross-resource side effect populates used_by (and child module resource appears).
	step1Post := &tfjson.Plan{
		PriorState: &tfjson.State{
			Values: &tfjson.StateValues{
				RootModule: &tfjson.StateModule{
					Resources: []*tfjson.StateResource{
						{
							Mode:    tfjson.ManagedResourceMode,
							Type:    "google_test_sdk_resource",
							Address: "google_test_sdk_resource.default",
							AttributeValues: map[string]interface{}{
								"id":                 "res-1",
								"creation_timestamp": "2026-12-23T00:00:00Z",
								"secret_token":       "SUPER-SECRET-TOKEN-VALUE",
								"size":               json.Number("0"),
								"used_by": []interface{}{
									map[string]interface{}{"reference": "https://compute.googleapis.com/.../proxies/p1"},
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

	check1Post := &outputFieldPlanCheck{session: session, stepNum: 1, phase: "post_apply_post_refresh"}
	check1Post.CheckPlan(context.Background(), plancheck.CheckPlanRequest{Plan: step1Post}, &resp)

	// Now all expectations (including size?zero and used_by.reference) pass!
	if failures := session.evaluateExpectationsLocked(); len(failures) != 0 {
		t.Fatalf("expected 0 failures after post-refresh, got: %v", failures)
	}

	// Write JSONL report and verify entries + absence of sensitive raw values.
	entries := session.buildReportEntriesLocked(false)
	if err := appendOutputFieldReport(reportDir, entries); err != nil {
		t.Fatalf("appendOutputFieldReport() error = %v", err)
	}

	matches, err := filepath.Glob(filepath.Join(reportDir, "output-fields-*.jsonl"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected 1 JSONL report file, got %v (err=%v)", matches, err)
	}
	rawBytes, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawBytes), "SUPER-SECRET-TOKEN-VALUE") {
		t.Fatalf("sensitive raw attribute value leaked into JSONL report!")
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
	if len(decoded) == 0 {
		t.Fatalf("expected non-empty JSONL report entries")
	}

	var foundUsedBy, foundChildDS bool
	for _, e := range decoded {
		if e.Address == "google_test_sdk_resource.default" && e.FieldPath == "used_by.reference" {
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
	if !foundUsedBy {
		t.Errorf("missing used_by.reference in JSONL report")
	}
	if !foundChildDS {
		t.Errorf("missing child module data source entry in JSONL report")
	}
}

func TestOutputFieldSession_FailuresAndRequireResource(t *testing.T) {
	idx := syntheticOutputSchemaIndex()

	// 1. SDKv2 zero value without AllowZeroValue fails with actionable hint.
	session := &outputFieldSession{
		testName:          "TestAccSynthetic_zeroFail",
		schemaIndex:       idx,
		observedResources: make(map[observedResourceKey]struct{}),
		observedFields:    make(map[observedFieldKey]observedFieldRecord),
	}
	exps, err := parseOutputFieldSpecEnv("google_test_sdk_resource:size", true, "AssertOutputFieldsSet", idx)
	if err != nil {
		t.Fatal(err)
	}
	session.expectations = exps
	session.observeState(&tfjson.State{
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

	failures := session.evaluateExpectationsLocked()
	if len(failures) != 1 || !strings.Contains(failures[0], "ZERO_OR_UNSET") || !strings.Contains(failures[0], "AllowZeroValue") {
		t.Errorf("expected ZERO_OR_UNSET failure with AllowZeroValue hint, got: %v", failures)
	}

	// 2. Resource not observed: fails when requireResource=true, passes when requireResource=false.
	emptySession := &outputFieldSession{
		testName:          "TestAccSynthetic_missingResource",
		schemaIndex:       idx,
		observedResources: make(map[observedResourceKey]struct{}),
		observedFields:    make(map[observedFieldKey]observedFieldRecord),
	}
	optExps, _ := parseOutputFieldSpecEnv("google_test_sdk_resource:creation_timestamp", false, EnvAssertOutputFields, idx)
	emptySession.expectations = optExps
	if f := emptySession.evaluateExpectationsLocked(); len(f) != 0 {
		t.Errorf("expected 0 failures when requireResource=false and resource absent, got: %v", f)
	}

	reqExps, _ := parseOutputFieldSpecEnv("google_test_sdk_resource:creation_timestamp", true, EnvAssertOutputFields, idx)
	emptySession.expectations = reqExps
	if f := emptySession.evaluateExpectationsLocked(); len(f) != 1 || !strings.Contains(f[0], "no matching resource was observed") {
		t.Errorf("expected missing-resource failure when requireResource=true, got: %v", f)
	}
}

func TestAssertOutputFieldsSet_EndToEndCleanup(t *testing.T) {
	// Registers expectations via public API, feeds state via injected PlanCheck,
	// and lets t.Cleanup verify everything cleanly with zero failures.
	t.Run("type_and_address_assertions_pass", func(t *testing.T) {
		AssertOutputFieldsSet(t, "google_compute_network_endpoint_group", "self_link")
		AssertResourceOutputFieldsSetWithOptions(
			t,
			"google_compute_network_endpoint_group.neg",
			[]string{"size"},
			AllowZeroValue(),
		)

		tc := extendWithOutputFieldChecks(t, resource.TestCase{
			Steps: []resource.TestStep{
				{Config: `resource "google_compute_network_endpoint_group" "neg" {}`},
			},
		})
		if len(tc.Steps[0].ConfigPlanChecks.PostApplyPostRefresh) != 1 {
			t.Fatalf("expected 1 injected PostApplyPostRefresh plan check")
		}

		plan := &tfjson.Plan{
			PriorState: &tfjson.State{
				Values: &tfjson.StateValues{
					RootModule: &tfjson.StateModule{
						Resources: []*tfjson.StateResource{
							{
								Mode:    tfjson.ManagedResourceMode,
								Type:    "google_compute_network_endpoint_group",
								Address: "google_compute_network_endpoint_group.neg",
								AttributeValues: map[string]interface{}{
									"self_link": "https://www.googleapis.com/compute/v1/projects/p/zones/us-central1-a/networkEndpointGroups/neg",
									"size":      json.Number("0"),
								},
							},
						},
					},
				},
			},
		}
		var resp plancheck.CheckPlanResponse
		tc.Steps[0].ConfigPlanChecks.PostApplyPostRefresh[0].CheckPlan(
			context.Background(),
			plancheck.CheckPlanRequest{Plan: plan},
			&resp,
		)
	})
}
