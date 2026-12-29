package acctest

import (
	"context"
	"slices"
	"testing"

	tfjson "github.com/hashicorp/terraform-json"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestProductResourceSchemas(t *testing.T) {
	schemas, err := productResourceSchemas("storage")
	if err != nil {
		t.Fatal(err)
	}
	// google_storage_notification is a Plugin Framework resource.
	for _, name := range []string{"google_storage_bucket", "google_storage_notification"} {
		if schemas[name] == nil {
			t.Errorf("expected storage to own %s", name)
		}
	}
	if schemas["google_compute_network"] != nil {
		t.Errorf("expected storage not to own google_compute_network")
	}
}

func outputFieldTestSchema() *tfprotov5.Schema {
	statusType := tftypes.List{ElementType: tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"message": tftypes.String,
		"code":    tftypes.Number,
	}}}
	return &tfprotov5.Schema{Block: &tfprotov5.SchemaBlock{
		Attributes: []*tfprotov5.SchemaAttribute{
			{Name: "name", Type: tftypes.String, Required: true},
			{Name: "api_defaulted", Type: tftypes.String, Optional: true, Computed: true},
			{Name: "legacy", Type: tftypes.String, Computed: true, Deprecated: true},
			{Name: "enabled", Type: tftypes.Bool, Computed: true},
			{Name: "create_time", Type: tftypes.String, Computed: true},
			{Name: "labels", Type: tftypes.Map{ElementType: tftypes.String}, Computed: true},
			{Name: "status", Type: statusType, Computed: true},
			{Name: "marker", Type: tftypes.List{ElementType: tftypes.Object{}}, Computed: true},
		},
		BlockTypes: []*tfprotov5.SchemaNestedBlock{{
			TypeName: "config",
			Block: &tfprotov5.SchemaBlock{Attributes: []*tfprotov5.SchemaAttribute{
				{Name: "state", Type: tftypes.String, Computed: true},
			}},
		}},
	}}
}

func TestOutputLeaves(t *testing.T) {
	got := outputLeaves("", outputFieldTestSchema().Block)
	slices.Sort(got)
	want := []string{"config.state", "create_time", "labels", "marker", "status.message"}
	if !slices.Equal(got, want) {
		t.Errorf("outputLeaves() = %v, want %v", got, want)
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
		"refresh": {step: resource.TestStep{RefreshState: true}, refresh: 1},
		"import":  {step: resource.TestStep{ImportState: true}},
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
	schemas := map[string]*tfprotov5.Schema{"google_test": outputFieldTestSchema()}
	observe := func(module *tfjson.StateModule) {
		c.CheckPlan(context.Background(), plancheck.CheckPlanRequest{
			Plan: &tfjson.Plan{PriorState: &tfjson.State{Values: &tfjson.StateValues{RootModule: module}}},
		}, &plancheck.CheckPlanResponse{})
	}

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
	if got := c.report(schemas); got != want {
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
	if got := c.report(schemas); got != "" {
		t.Errorf("report() = %q, want empty", got)
	}
}
