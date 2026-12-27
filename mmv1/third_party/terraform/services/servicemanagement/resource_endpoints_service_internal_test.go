package servicemanagement

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
	"google.golang.org/api/servicemanagement/v1"
)

func TestEndpointsService_trafficPercentStrategyExpandFlatten(t *testing.T) {
	input := []interface{}{
		map[string]interface{}{
			"percentages": map[string]interface{}{
				"2026-12-17r0": 20.0,
				"2026-12-17r1": 80.0,
			},
		},
	}

	expanded := expandServiceManagementTrafficPercentStrategy(input)
	expectedExpanded := &servicemanagement.TrafficPercentStrategy{
		Percentages: map[string]float64{
			"2026-12-17r0": 20.0,
			"2026-12-17r1": 80.0,
		},
	}
	if !reflect.DeepEqual(expanded, expectedExpanded) {
		t.Fatalf("expandServiceManagementTrafficPercentStrategy got %#v, want %#v", expanded, expectedExpanded)
	}

	flattened := flattenServiceManagementTrafficPercentStrategy(expanded)
	expectedFlattened := []map[string]interface{}{
		{
			"percentages": map[string]interface{}{
				"2026-12-17r0": 20.0,
				"2026-12-17r1": 80.0,
			},
		},
	}
	if !reflect.DeepEqual(flattened, expectedFlattened) {
		t.Fatalf("flattenServiceManagementTrafficPercentStrategy got %#v, want %#v", flattened, expectedFlattened)
	}

	if got := expandServiceManagementTrafficPercentStrategy(nil); got != nil {
		t.Fatalf("expected nil for nil input, got %#v", got)
	}
	if got := flattenServiceManagementTrafficPercentStrategy(nil); got != nil {
		t.Fatalf("expected nil for nil strategy, got %#v", got)
	}

	mixedInput := []interface{}{
		map[string]interface{}{
			"percentages": map[string]interface{}{
				"c1": json.Number("20"),
				"c2": "80.0",
			},
		},
	}
	expectedMixed := &servicemanagement.TrafficPercentStrategy{
		Percentages: map[string]float64{
			"c1": 20.0,
			"c2": 80.0,
		},
	}
	if got := expandServiceManagementTrafficPercentStrategy(mixedInput); !reflect.DeepEqual(got, expectedMixed) {
		t.Fatalf("expandServiceManagementTrafficPercentStrategy(mixed) got %#v, want %#v", got, expectedMixed)
	}
}

func TestEndpointsService_rawConfigHelpers(t *testing.T) {
	rawSet := cty.ObjectVal(map[string]cty.Value{
		"rollout_id": cty.StringVal("rollout-1"),
		"traffic_percent_strategy": cty.ListVal([]cty.Value{
			cty.ObjectVal(map[string]cty.Value{
				"percentages": cty.MapVal(map[string]cty.Value{"c1": cty.NumberFloatVal(100)}),
			}),
		}),
	})
	if !isRawConfigStringSet(rawSet, "rollout_id") {
		t.Fatalf("expected rollout_id to be detected as set")
	}
	if !isRawConfigBlockSet(rawSet, "traffic_percent_strategy") {
		t.Fatalf("expected traffic_percent_strategy to be detected as set")
	}

	rawUnset := cty.ObjectVal(map[string]cty.Value{
		"rollout_id":               cty.NullVal(cty.String),
		"traffic_percent_strategy": cty.ListValEmpty(cty.Object(map[string]cty.Type{"percentages": cty.Map(cty.Number)})),
	})
	if isRawConfigStringSet(rawUnset, "rollout_id") {
		t.Fatalf("expected null rollout_id to be detected as unset")
	}
	if isRawConfigBlockSet(rawUnset, "traffic_percent_strategy") {
		t.Fatalf("expected empty traffic_percent_strategy to be detected as unset")
	}
}

func TestEndpointsService_grpcMigrateState(t *testing.T) {
	cases := map[string]struct {
		StateVersion       int
		Attributes         map[string]string
		ExpectedAttributes map[string]string
		Meta               interface{}
	}{
		"update from protoc_output to protoc_output_base64": {
			StateVersion: 0,
			Attributes: map[string]string{
				"protoc_output": "123456789",
				"name":          "testcase",
			},
			ExpectedAttributes: map[string]string{
				"protoc_output_base64": "MTIzNDU2Nzg5",
				"protoc_output":        "",
				"name":                 "testcase",
			},
			Meta: &transport_tpg.Config{Project: "gcp-project", Region: "us-central1"},
		},
		"update from non-protoc_output": {
			StateVersion: 0,
			Attributes: map[string]string{
				"openapi_config": "foo bar baz",
				"name":           "testcase-2",
			},
			ExpectedAttributes: map[string]string{
				"openapi_config": "foo bar baz",
				"name":           "testcase-2",
			},
			Meta: &transport_tpg.Config{Project: "gcp-project", Region: "us-central1"},
		},
	}

	for tn, tc := range cases {
		is := &terraform.InstanceState{
			ID:         tc.Attributes["name"],
			Attributes: tc.Attributes,
		}

		is, err := migrateEndpointsService(tc.StateVersion, is, tc.Meta)

		if err != nil {
			t.Fatalf("bad: %s, err: %#v", tn, err)
		}

		if !reflect.DeepEqual(is.Attributes, tc.ExpectedAttributes) {
			t.Fatalf("Attributes should be `%s` but are `%s`", tc.ExpectedAttributes, is.Attributes)
		}
	}
}
