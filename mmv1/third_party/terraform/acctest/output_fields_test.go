package acctest

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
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
			"reconciling":        {Type: schema.TypeBool, Computed: true},
			"tags":               {Type: schema.TypeList, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}},
			"effective_labels":   {Type: schema.TypeMap, Computed: true, Elem: &schema.Schema{Type: schema.TypeString}},
			"api_defaulted":      {Type: schema.TypeString, Optional: true, Computed: true},
			"error":              {Type: schema.TypeList, Computed: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{"code": {Type: schema.TypeInt, Computed: true}}}},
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
	dl, err := loadMergedOutputFieldDenylist(nil, "")
	if err != nil {
		t.Fatalf("embedded denylist error: %v", err)
	}
	if ig, z := denylistMatch(dl, "google_any_resource", "satisfies_pzs"); ig || !z {
		t.Errorf("expected global wildcard satisfies_pzs?zero, got ignore=%v allowZero=%v", ig, z)
	}

	compute, err := loadPackageOutputSchemas("compute")
	if err != nil || compute["google_compute_network_endpoint_group"] == nil || compute["google_storage_bucket"] != nil {
		t.Fatalf("unexpected compute schemas (err=%v)", err)
	}
	if _, ok := compute["google_compute_network_endpoint_group"].leaves["self_link"]; !ok {
		t.Errorf("expected self_link leaf on google_compute_network_endpoint_group")
	}
	if storage, err := loadPackageOutputSchemas("storage"); err != nil || storage["google_storage_notification"] == nil || storage["google_storage_notification"].isSDKv2 {
		t.Errorf("storage should own Framework resource google_storage_notification (err=%v)", err)
	}
}

func TestOutputFieldObservationAndDenylistMerge(t *testing.T) {
	schemas := syntheticOutputSchemas()
	wantSDK := []string{
		"cdn_policy.signed_url_key_names", "creation_timestamp", "effective_labels",
		"error.code", "id", "reconciling", "satisfies_pzs", "size", "tags", "used_by.reference",
	}
	if got := slices.Sorted(maps.Keys(schemas["google_test_sdk_resource"].leaves)); !slices.Equal(got, wantSDK) {
		t.Fatalf("SDKv2 leaves = %v, want %v", got, wantSDK)
	}
	wantFW := []string{"false_bool", "id", "named_endpoints.uri", "single_status.enabled", "single_status.state", "zero_int"}
	if got := slices.Sorted(maps.Keys(schemas["google_test_fw_resource"].leaves)); !slices.Equal(got, wantFW) {
		t.Fatalf("Framework leaves = %v, want %v", got, wantFW)
	}

	fwGot := map[string]fieldStatus{}
	observeAttrValues("", map[string]interface{}{
		"id": nil, "zero_int": json.Number("0"), "false_bool": false,
		"single_status":   map[string]interface{}{"state": "ACTIVE", "enabled": false},
		"named_endpoints": map[string]interface{}{"primary": map[string]interface{}{"uri": "https://example.com"}},
	}, schemas["google_test_fw_resource"], func(p string, st fieldStatus) {
		if st > fwGot[p] {
			fwGot[p] = st
		}
	})
	for f, want := range map[string]fieldStatus{
		"id": statusUnset, "zero_int": statusPopulated, "false_bool": statusPopulated,
		"single_status.state": statusPopulated, "single_status.enabled": statusPopulated, "named_endpoints.uri": statusPopulated,
	} {
		if fwGot[f] != want {
			t.Errorf("Framework %q = %s, want %s", f, fwGot[f], want)
		}
	}

	localFile := filepath.Join(t.TempDir(), "output_fields_denylist.yaml")
	if err := os.WriteFile(localFile, []byte("\"*\":\n  - package_wide_field\ngoogle_test_sdk_resource:\n  - size?zero\n  - reconciling\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dl, err := loadMergedOutputFieldDenylist(map[string][]string{
		"google_test_sdk_resource": {"error.*", "reconciling?zero"},
	}, localFile)
	if err != nil {
		t.Fatal(err)
	}
	igPZS, zPZS := denylistMatch(dl, "google_test_sdk_resource", "satisfies_pzs")
	igPkg, _ := denylistMatch(dl, "google_test_sdk_resource", "package_wide_field")
	igErr, _ := denylistMatch(dl, "google_test_sdk_resource", "error.code")
	igSize, zSize := denylistMatch(dl, "google_test_sdk_resource", "size")
	igRec, _ := denylistMatch(dl, "google_test_sdk_resource", "reconciling")
	if igPZS || !zPZS || !igPkg || !igErr || igSize || !zSize || !igRec {
		t.Errorf("unexpected merged denylist matches: pzs=(%v,%v) pkg=%v err=%v size=(%v,%v) rec=%v", igPZS, zPZS, igPkg, igErr, igSize, zSize, igRec)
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

	activePackageCollector.Store(&packageOutputCollector{pkgName: "compute", schemas: syntheticOutputSchemas(), observed: map[string]map[string]fieldStatus{}})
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

func TestPackageOutputCollector_ManagedOnlySplitAndDenylist(t *testing.T) {
	dl, err := loadMergedOutputFieldDenylist(map[string][]string{
		"google_test_sdk_resource": {"error.*", "reconciling?zero"},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	c := &packageOutputCollector{
		pkgName:  "compute",
		schemas:  syntheticOutputSchemas(),
		denylist: dl,
		observed: map[string]map[string]fieldStatus{},
	}
	var resp plancheck.CheckPlanResponse
	c.CheckPlan(context.Background(), plancheck.CheckPlanRequest{
		Plan: &tfjson.Plan{PriorState: &tfjson.State{Values: &tfjson.StateValues{RootModule: &tfjson.StateModule{
			Resources: []*tfjson.StateResource{
				// Data sources and other-package helpers must be ignored.
				{Mode: tfjson.DataResourceMode, Type: "google_test_fw_resource", AttributeValues: map[string]interface{}{}},
				{Mode: tfjson.ManagedResourceMode, Type: "google_other_pkg_helper", AttributeValues: map[string]interface{}{"id": ""}},
				{Mode: tfjson.ManagedResourceMode, Type: "google_test_sdk_resource", AttributeValues: map[string]interface{}{
					"id": "1", "creation_timestamp": "2026-12-23", "satisfies_pzs": false, "size": json.Number("0"),
					"reconciling": false, "tags": []interface{}{"a"}, "effective_labels": map[string]interface{}{"k": "v"},
				}},
			},
		}}}},
	}, &resp)

	var stderr bytes.Buffer
	if code := c.finalize(0, &stderr); code != 1 {
		t.Fatalf("expected exitCode 1, got %d", code)
	}
	for _, want := range []string{"size: ZERO_OR_UNSET", "size?zero", "used_by.reference: UNSET", "cdn_policy.signed_url_key_names: UNSET"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("expected %q in stderr:\n%s", want, stderr.String())
		}
	}
	for _, notWant := range []string{"error.code", "reconciling", "satisfies_pzs", "google_other_pkg_helper", "google_test_fw_resource"} {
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
						"size": json.Number("5"), "used_by": []interface{}{map[string]interface{}{"reference": "r1"}},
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
