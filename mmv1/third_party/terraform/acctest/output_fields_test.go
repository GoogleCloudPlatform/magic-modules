package acctest

import (
	"context"
	"regexp"
	"slices"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/config"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestProductOutputLeaves(t *testing.T) {
	storage, err := productOutputLeaves("storage")
	if err != nil {
		t.Fatal(err)
	}
	// google_storage_notification is a Plugin Framework resource.
	for _, name := range []string{"google_storage_bucket", "google_storage_notification"} {
		if _, ok := storage[name]; !ok {
			t.Errorf("expected storage to own %s", name)
		}
	}
	if _, ok := storage["google_compute_network"]; ok {
		t.Errorf("expected storage not to own google_compute_network")
	}

	// Deprecated fields inside Computed-only nested SDKv2 blocks stay excluded.
	workstations, err := productOutputLeaves("workstations")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(workstations["google_workstations_workstation_cluster"], "conditions.details") {
		t.Errorf("expected deprecated nested field conditions.details to be excluded")
	}
}

func TestOutputLeaves(t *testing.T) {
	sdkFields := map[string]*schema.Schema{
		"name":          {Type: schema.TypeString, Required: true},
		"api_defaulted": {Type: schema.TypeString, Optional: true, Computed: true},
		"legacy":        {Type: schema.TypeString, Computed: true, Deprecated: "old"},
		"enabled":       {Type: schema.TypeBool, Computed: true},
		"count":         {Type: schema.TypeInt, Computed: true},
		"ratio":         {Type: schema.TypeFloat, Computed: true},
		"create_time":   {Type: schema.TypeString, Computed: true},
		"marker":        {Type: schema.TypeList, Computed: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{}}},
		"status": {Type: schema.TypeList, Computed: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"message": {Type: schema.TypeString, Computed: true},
			"details": {Type: schema.TypeString, Computed: true, Deprecated: "old"},
		}}},
		"config": {Type: schema.TypeList, Optional: true, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
			"state": {Type: schema.TypeString, Computed: true},
		}}},
	}
	gotSDK := sdkOutputLeaves("", sdkFields, false)
	slices.Sort(gotSDK)
	wantSDK := []string{"config.state", "create_time", "marker", "status.message"}
	if !slices.Equal(gotSDK, wantSDK) {
		t.Errorf("sdkOutputLeaves() = %v, want %v", gotSDK, wantSDK)
	}

	fwBlock := &tfprotov6.SchemaBlock{
		Deprecated: true, // Top-level resource deprecation does not exclude its fields.
		Attributes: []*tfprotov6.SchemaAttribute{
			{Name: "id", Type: tftypes.String, Computed: true},
			{Name: "enabled", Type: tftypes.Bool, Computed: true},
			{Name: "status", Computed: true, NestedType: &tfprotov6.SchemaObject{
				Nesting: tfprotov6.SchemaObjectNestingModeSingle,
				Attributes: []*tfprotov6.SchemaAttribute{
					{Name: "state", Type: tftypes.String, Computed: true},
					{Name: "legacy", Type: tftypes.String, Computed: true, Deprecated: true},
					{Name: "code", Type: tftypes.Number, Computed: true},
				},
			}},
		},
	}
	gotFW := v6BlockLeaves("", fwBlock, false)
	slices.Sort(gotFW)
	wantFW := []string{"id", "status.state"}
	if !slices.Equal(gotFW, wantFW) {
		t.Errorf("v6BlockLeaves() = %v, want %v", gotFW, wantFW)
	}
}

func TestParseOutputFieldsMode(t *testing.T) {
	for _, tc := range []struct {
		raw      string
		enabled  bool
		warnOnly bool
		wantErr  bool
	}{
		{raw: "", enabled: false},
		{raw: "0", enabled: false},
		{raw: " FALSE ", enabled: false},
		{raw: "off", enabled: false},
		{raw: "WARN", enabled: true, warnOnly: true},
		{raw: " warn ", enabled: true, warnOnly: true},
		{raw: "1", enabled: true},
		{raw: "true", enabled: true},
		{raw: "ERROR", enabled: true},
		{raw: "bogus", wantErr: true},
	} {
		enabled, warnOnly, err := parseOutputFieldsMode(tc.raw)
		if (err != nil) != tc.wantErr || enabled != tc.enabled || warnOnly != tc.warnOnly {
			t.Errorf("parseOutputFieldsMode(%q) = (%t, %t, %v), want (%t, %t, err=%t)", tc.raw, enabled, warnOnly, err, tc.enabled, tc.warnOnly, tc.wantErr)
		}
	}
}

func TestIsOutputFieldExcluded(t *testing.T) {
	original := outputFieldExclusions
	t.Cleanup(func() { outputFieldExclusions = original })
	outputFieldExclusions = map[string][]string{"*": {"reconciling"}}
	ExcludeOutputFields("google_test", "state", "status.*")

	for field, want := range map[string]bool{
		"reconciling":         true,
		"state":               true,
		"status.nested.field": true,
		"config.state":        false,
	} {
		if got := isOutputFieldExcluded("google_test", field); got != want {
			t.Errorf("isOutputFieldExcluded(%q) = %t, want %t", field, got, want)
		}
	}
	if isOutputFieldExcluded("google_other", "state") {
		t.Error("expected exclusion to apply only to google_test")
	}
}

func TestOutputFieldCollectorObserveStep(t *testing.T) {
	c := &outputFieldCollector{}
	for name, tc := range map[string]struct {
		step               resource.TestStep
		pre, post, refresh int
	}{
		"config": {
			step: resource.TestStep{Config: "config", ConfigPlanChecks: resource.ConfigPlanChecks{
				PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
			}},
			pre: 1, post: 2,
		},
		"config_file":  {step: resource.TestStep{ConfigFile: config.TestStepFile("main.tf")}, pre: 1, post: 1},
		"whitespace":   {step: resource.TestStep{Config: "  \n\t "}},
		"refresh":      {step: resource.TestStep{RefreshState: true}, refresh: 1},
		"import":       {step: resource.TestStep{ImportState: true}},
		"plan_only":    {step: resource.TestStep{Config: "config", PlanOnly: true}},
		"destroy":      {step: resource.TestStep{Config: "config", Destroy: true}},
		"expect_error": {step: resource.TestStep{Config: "config", ExpectError: regexp.MustCompile("err")}},
		"query":        {step: resource.TestStep{Config: "config", Query: true}},
		"state_store":  {step: resource.TestStep{Config: "config", StateStore: true}},
	} {
		got := c.observeStep(tc.step)
		if len(got.ConfigPlanChecks.PostApplyPreRefresh) != tc.pre ||
			len(got.ConfigPlanChecks.PostApplyPostRefresh) != tc.post ||
			len(got.RefreshPlanChecks.PostRefresh) != tc.refresh {
			t.Errorf("%s: unexpected plan checks: %+v", name, got)
		}
	}
}

func TestOutputFieldCollector(t *testing.T) {
	c := &outputFieldCollector{populated: map[string]map[string]bool{}}
	leaves := map[string][]string{"google_test": {"config.state", "create_time", "labels", "marker", "status.message"}}
	observe := func(module *tfjson.StateModule) {
		c.CheckPlan(context.Background(), plancheck.CheckPlanRequest{
			Plan: &tfjson.Plan{PriorState: &tfjson.State{Values: &tfjson.StateValues{RootModule: module}}},
		}, &plancheck.CheckPlanResponse{})
	}

	c.CheckPlan(context.Background(), plancheck.CheckPlanRequest{}, &plancheck.CheckPlanResponse{})
	observe(&tfjson.StateModule{Resources: []*tfjson.StateResource{
		{Mode: tfjson.ManagedResourceMode, Type: "google_test", AttributeValues: map[string]any{
			"create_time": "2026-01-01T00:00:00Z",
			"labels":      map[string]any{},
			"status":      []any{map[string]any{"message": ""}},
			"config":      []any{map[string]any{"state": nil}},
		}},
		{Mode: tfjson.ManagedResourceMode, Type: "google_other_package"},
		// Data sources share type names with resources but don't count.
		{Mode: tfjson.DataResourceMode, Type: "google_test", AttributeValues: map[string]any{
			"labels": map[string]any{"a": "b"},
		}},
	}})
	want := "  google_test:\n    - config.state: UNSET\n    - labels: UNSET\n    - marker: UNSET\n    - status.message: UNSET\n"
	if got := c.report(leaves); got != want {
		t.Errorf("report() = %q, want %q", got, want)
	}

	// Fields populated by another test, including in a child module, are combined.
	observe(&tfjson.StateModule{ChildModules: []*tfjson.StateModule{{Resources: []*tfjson.StateResource{
		{Mode: tfjson.ManagedResourceMode, Type: "google_test", AttributeValues: map[string]any{
			"labels": map[string]any{"a": "b"},
			"status": []any{map[string]any{"message": "ok"}},
			"config": []any{map[string]any{"state": "ACTIVE"}},
			"marker": []any{map[string]any{}},
		}},
	}}}})
	if got := c.report(leaves); got != "" {
		t.Errorf("report() = %q, want empty", got)
	}
}
