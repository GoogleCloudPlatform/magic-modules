package acctest

import (
	"bytes"
	"context"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func syntheticOutputSchemas() map[string]*resourceOutputSchema {
	sdkRes := &schema.Resource{
		DeprecationMessage: "deprecated resource still under test",
		Schema: map[string]*schema.Schema{
			"name":               {Type: schema.TypeString, Required: true},
			"creation_timestamp": {Type: schema.TypeString, Computed: true},
			"legacy_field":       {Type: schema.TypeString, Computed: true, Deprecated: "old"},
			"satisfies_pzs":      {Type: schema.TypeBool, Computed: true},
			"size":               {Type: schema.TypeInt, Computed: true},
			"ratio":              {Type: schema.TypeFloat, Computed: true},
			"tags":               {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}},
			"effective_labels":   {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}},
			"api_defaulted":      {Type: schema.TypeString, Optional: true, Computed: true},
			"error":              {Type: schema.TypeList, Computed: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{"message": {Type: schema.TypeString, Computed: true}}}},
			"used_by":            {Type: schema.TypeList, Computed: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{"reference": {Type: schema.TypeString, Computed: true}}}},
			"cdn_policy":         {Type: schema.TypeList, Optional: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{"signed_url_key_names": {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}}}}},
		},
	}
	fwRes := &tfprotov6.Schema{
		Block: &tfprotov6.SchemaBlock{
			Deprecated: true,
			Attributes: []*tfprotov6.SchemaAttribute{
				{Name: "id", Type: tftypes.String, Computed: true},
				{Name: "zero_int", Type: tftypes.Number, Computed: true},
				{Name: "false_bool", Type: tftypes.Bool, Computed: true},
				{Name: "old_attr", Type: tftypes.String, Computed: true, Deprecated: true},
				{Name: "single_status", Computed: true, NestedType: &tfprotov6.SchemaObject{
					Nesting: tfprotov6.SchemaObjectNestingModeSingle,
					Attributes: []*tfprotov6.SchemaAttribute{
						{Name: "state", Type: tftypes.String, Computed: true},
						{Name: "enabled", Type: tftypes.Bool, Computed: true},
					},
				}},
				{Name: "named_endpoints", Computed: true, NestedType: &tfprotov6.SchemaObject{
					Nesting:    tfprotov6.SchemaObjectNestingModeMap,
					Attributes: []*tfprotov6.SchemaAttribute{{Name: "uri", Type: tftypes.String, Computed: true}},
				}},
			},
		},
	}
	return map[string]*resourceOutputSchema{
		"google_test_sdk_resource": buildSDKOutputSchema(sdkRes),
		"google_test_fw_resource":  buildV6OutputSchema(fwRes),
	}
}

func TestOutputFieldSchemaDiscovery_LiveProvider(t *testing.T) {
	compute, err := loadPackageOutputSchemas("compute")
	if err != nil || compute["google_compute_network_endpoint_group"] == nil || compute["google_storage_bucket"] != nil {
		t.Fatalf("unexpected compute schemas (err=%v)", err)
	}
	if _, ok := compute["google_compute_network_endpoint_group"].leaves["self_link"]; !ok {
		t.Errorf("expected self_link leaf on google_compute_network_endpoint_group")
	}
	if storage, err := loadPackageOutputSchemas("storage"); err != nil || storage["google_storage_notification"] == nil {
		t.Errorf("storage should own Framework resource google_storage_notification (err=%v)", err)
	}
}

func TestOutputFieldObservationAndExclusionMerge(t *testing.T) {
	schemas := syntheticOutputSchemas()
	// Booleans, ints, floats, deprecated fields, and optional+computed fields are omitted.
	wantSDK := []string{
		"cdn_policy.signed_url_key_names", "creation_timestamp", "effective_labels",
		"error.message", "id", "tags", "used_by.reference",
	}
	if got := slices.Sorted(maps.Keys(schemas["google_test_sdk_resource"].leaves)); !slices.Equal(got, wantSDK) {
		t.Fatalf("SDKv2 leaves = %v, want %v", got, wantSDK)
	}
	wantFW := []string{"id", "named_endpoints.uri", "single_status.state"}
	if got := slices.Sorted(maps.Keys(schemas["google_test_fw_resource"].leaves)); !slices.Equal(got, wantFW) {
		t.Fatalf("Framework leaves = %v, want %v", got, wantFW)
	}

	fwGot := map[string]bool{}
	observeAttrValues("", map[string]interface{}{
		"id":              nil,
		"single_status":   map[string]interface{}{"state": "ACTIVE"},
		"named_endpoints": map[string]interface{}{"primary": map[string]interface{}{"uri": "https://example.com"}},
	}, schemas["google_test_fw_resource"], func(p string) {
		fwGot[p] = true
	})
	if fwGot["id"] || !fwGot["single_status.state"] || !fwGot["named_endpoints.uri"] {
		t.Errorf("unexpected Framework observations: %v", fwGot)
	}

	t.Cleanup(func() {
		registeredExclusionsMu.Lock()
		registeredExclusions = map[string][]string{}
		registeredExclusionsMu.Unlock()
	})
	ExcludeOutputFields("*", "package_wide_field")
	ExcludeOutputFields("google_test_sdk_resource", "tags")

	exclusions := mergeOutputFieldExclusions(map[string][]string{
		"google_test_sdk_resource": {"error.*"},
	})
	if !isOutputFieldExcluded(exclusions, "google_test_sdk_resource", "package_wide_field") ||
		!isOutputFieldExcluded(exclusions, "google_test_sdk_resource", "error.message") ||
		!isOutputFieldExcluded(exclusions, "google_test_sdk_resource", "tags") ||
		isOutputFieldExcluded(exclusions, "google_test_sdk_resource", "creation_timestamp") {
		t.Errorf("unexpected merged exclusion matches: %v", exclusions)
	}
}

func TestExtendWithOutputFieldChecks_StepSelection(t *testing.T) {
	tc := resource.TestCase{
		Steps: []resource.TestStep{
			{Config: `resource "google_compute_network" "a" {}`, ConfigPlanChecks: resource.ConfigPlanChecks{PostApplyPostRefresh: []plancheck.PlanCheck{ExpectNoDelete()}}},
			{ResourceName: "google_compute_network.a", ImportState: true},
			{RefreshState: true},
			{Config: `resource "google_compute_network" "a" {}`, PlanOnly: true},
			{Config: `resource "google_compute_network" "a" {}`, Destroy: true},
			{Config: `resource "google_compute_network" "a" {}`, ExpectError: regexp.MustCompile("err")},
		},
	}
	if len(extendWithOutputFieldChecks(tc).Steps[0].ConfigPlanChecks.PostApplyPostRefresh) != 1 {
		t.Fatalf("expected no checks injected when collector is inactive")
	}

	activePackageCollector.Store(&packageOutputCollector{pkgName: "compute", schemas: syntheticOutputSchemas(), observed: map[string]map[string]bool{}})
	t.Cleanup(func() { activePackageCollector.Store(nil) })

	ext := extendWithOutputFieldChecks(tc)
	if len(ext.Steps[0].ConfigPlanChecks.PostApplyPreRefresh) != 1 ||
		len(ext.Steps[0].ConfigPlanChecks.PostApplyPostRefresh) != 2 ||
		len(tc.Steps[0].ConfigPlanChecks.PostApplyPostRefresh) != 1 ||
		len(ext.Steps[2].RefreshPlanChecks.PostRefresh) != 1 ||
		len(ext.Steps[1].ConfigPlanChecks.PostApplyPostRefresh)+len(ext.Steps[3].ConfigPlanChecks.PostApplyPostRefresh)+len(ext.Steps[4].ConfigPlanChecks.PostApplyPostRefresh)+len(ext.Steps[5].ConfigPlanChecks.PostApplyPostRefresh) != 0 {
		t.Fatalf("unexpected plancheck injection layout")
	}
}

func TestPackageOutputCollector_ManagedOnlySplitAndExclusions(t *testing.T) {
	c := &packageOutputCollector{
		pkgName: "compute",
		schemas: syntheticOutputSchemas(),
		exclusions: mergeOutputFieldExclusions(map[string][]string{
			"google_test_sdk_resource": {"error.*"},
		}),
		observed: map[string]map[string]bool{},
	}
	var resp plancheck.CheckPlanResponse
	c.CheckPlan(context.Background(), plancheck.CheckPlanRequest{
		Plan: &tfjson.Plan{PriorState: &tfjson.State{Values: &tfjson.StateValues{RootModule: &tfjson.StateModule{
			Resources: []*tfjson.StateResource{
				// Data sources and other-package helpers must be ignored.
				{Mode: tfjson.DataResourceMode, Type: "google_test_fw_resource", AttributeValues: map[string]interface{}{}},
				{Mode: tfjson.ManagedResourceMode, Type: "google_other_pkg_helper", AttributeValues: map[string]interface{}{"id": ""}},
				{Mode: tfjson.ManagedResourceMode, Type: "google_test_sdk_resource", AttributeValues: map[string]interface{}{
					"id": "1", "creation_timestamp": "2026-12-23",
					"tags": []interface{}{"a"}, "effective_labels": map[string]interface{}{"k": "v"},
				}},
			},
		}}}},
	}, &resp)

	var stderr bytes.Buffer
	if code := c.finalize(0, &stderr); code != 1 {
		t.Fatalf("expected exitCode 1, got %d", code)
	}
	for _, want := range []string{"used_by.reference: UNSET", "cdn_policy.signed_url_key_names: UNSET"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("expected %q in stderr:\n%s", want, stderr.String())
		}
	}
	for _, notWant := range []string{"error.message", "satisfies_pzs", "size", "google_other_pkg_helper", "google_test_fw_resource"} {
		if strings.Contains(stderr.String(), notWant) {
			t.Errorf("unexpected %q in stderr:\n%s", notWant, stderr.String())
		}
	}

	c.warnOnly = true
	stderr.Reset()
	if code := c.finalize(0, &stderr); code != 0 || !strings.Contains(stderr.String(), "WARN:") {
		t.Fatalf("warn mode failed: code=%d stderr=%q", code, stderr.String())
	}
	c.warnOnly = false
	stderr.Reset()
	if code := c.finalize(2, &stderr); code != 2 || stderr.Len() != 0 {
		t.Fatalf("non-zero exit not preserved: code=%d stderr=%q", code, stderr.String())
	}

	c.CheckPlan(context.Background(), plancheck.CheckPlanRequest{
		Plan: &tfjson.Plan{PriorState: &tfjson.State{Values: &tfjson.StateValues{RootModule: &tfjson.StateModule{
			ChildModules: []*tfjson.StateModule{{
				Resources: []*tfjson.StateResource{{
					Mode: tfjson.ManagedResourceMode, Type: "google_test_sdk_resource",
					AttributeValues: map[string]interface{}{
						"used_by":    []interface{}{map[string]interface{}{"reference": "r1"}},
						"cdn_policy": []interface{}{map[string]interface{}{"signed_url_key_names": []interface{}{"k1"}}},
					},
				}},
			}},
		}}}},
	}, &resp)
	stderr.Reset()
	if code := c.finalize(0, &stderr); code != 0 {
		t.Fatalf("expected union to pass, got code=%d stderr=%s", code, stderr.String())
	}
}
