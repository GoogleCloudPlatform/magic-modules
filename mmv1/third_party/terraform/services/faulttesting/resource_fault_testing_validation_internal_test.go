package faulttesting

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func TestUnitFaultTestingValidation_flattenErrorDetails(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		input interface{}
		want  interface{}
	}{
		"nil input": {
			input: nil,
			want:  nil,
		},
		"non-slice string input": {
			input: "not-a-slice",
			want:  nil,
		},
		"non-slice map input": {
			input: map[string]interface{}{"@type": "ErrorInfo"},
			want:  nil,
		},
		"empty slice": {
			input: []interface{}{},
			want:  nil,
		},
		"only non-map and empty-map elements": {
			input: []interface{}{map[string]interface{}{}, "bad", 123, nil},
			want:  nil,
		},
		"string values preserved verbatim": {
			input: []interface{}{
				map[string]interface{}{
					"@type":   "type.googleapis.com/google.rpc.ErrorInfo",
					"reason":  "PERMISSION_DENIED",
					"empty":   "",
					"message": `value with "quotes" and \slashes`,
				},
			},
			want: []interface{}{
				map[string]string{
					"@type":   "type.googleapis.com/google.rpc.ErrorInfo",
					"reason":  "PERMISSION_DENIED",
					"empty":   "",
					"message": `value with "quotes" and \slashes`,
				},
			},
		},
		"nested and scalar non-string values JSON-marshaled": {
			input: []interface{}{
				map[string]interface{}{
					"@type": "type.googleapis.com/google.rpc.BadRequest",
					"fieldViolations": []interface{}{
						map[string]interface{}{
							"field":       "action.gce_fail_compute",
							"description": "must specify a valid target",
						},
					},
					"metadata": map[string]interface{}{
						"resource": "vm-1",
						"count":    json.Number("2"),
					},
					"code":    float64(42),
					"ratio":   float64(3.14),
					"retry":   true,
					"fatal":   false,
					"missing": nil,
				},
			},
			want: []interface{}{
				map[string]string{
					"@type":           "type.googleapis.com/google.rpc.BadRequest",
					"fieldViolations": `[{"description":"must specify a valid target","field":"action.gce_fail_compute"}]`,
					"metadata":        `{"count":2,"resource":"vm-1"}`,
					"code":            "42",
					"ratio":           "3.14",
					"retry":           "true",
					"fatal":           "false",
					"missing":         "null",
				},
			},
		},
		"unmarshalable value falls back to fmt.Sprintf": {
			input: []interface{}{
				map[string]interface{}{
					"@type": "type.googleapis.com/google.rpc.DebugInfo",
					"value": math.NaN(),
				},
			},
			want: []interface{}{
				map[string]string{
					"@type": "type.googleapis.com/google.rpc.DebugInfo",
					"value": "NaN",
				},
			},
		},
		"mixed valid, empty, and non-map elements": {
			input: []interface{}{
				"skip-me",
				map[string]interface{}{},
				map[string]interface{}{
					"@type":  "type.googleapis.com/google.rpc.ErrorInfo",
					"reason": "FIRST",
				},
				nil,
				42,
				map[string]interface{}{
					"@type":   "type.googleapis.com/google.rpc.Help",
					"links":   []interface{}{map[string]interface{}{"url": "https://example.com"}},
					"enabled": true,
				},
				map[string]interface{}{},
			},
			want: []interface{}{
				map[string]string{
					"@type":  "type.googleapis.com/google.rpc.ErrorInfo",
					"reason": "FIRST",
				},
				map[string]string{
					"@type":   "type.googleapis.com/google.rpc.Help",
					"links":   `[{"url":"https://example.com"}]`,
					"enabled": "true",
				},
			},
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			t.Parallel()

			got := flattenFaultTestingValidationErrorDetails(tc.input, nil, nil)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("flattenFaultTestingValidationErrorDetails() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestUnitFaultTestingValidation_setErrorWithNestedDetails(t *testing.T) {
	t.Parallel()

	d := ResourceFaultTestingValidation().TestResourceData()
	apiErr := map[string]interface{}{
		"code":    float64(7),
		"message": "permission denied preparing validation",
		"details": []interface{}{
			map[string]interface{}{
				"@type":  "type.googleapis.com/google.rpc.ErrorInfo",
				"reason": "IAM_PERMISSION_DENIED",
				"metadata": map[string]interface{}{
					"permission": "compute.instances.get",
					"resource":   "projects/my-project/zones/us-central1-a/instances/vm-1",
				},
			},
			map[string]interface{}{
				"@type": "type.googleapis.com/google.rpc.BadRequest",
				"fieldViolations": []interface{}{
					map[string]interface{}{
						"field":       "action",
						"description": "invalid target",
					},
				},
			},
		},
	}

	if err := d.Set("error", flattenFaultTestingValidationError(apiErr, d, nil)); err != nil {
		t.Fatalf("d.Set(error) failed: %v", err)
	}

	want := []interface{}{
		map[string]interface{}{
			"code":    7,
			"message": "permission denied preparing validation",
			"details": []interface{}{
				map[string]interface{}{
					"@type":    "type.googleapis.com/google.rpc.ErrorInfo",
					"reason":   "IAM_PERMISSION_DENIED",
					"metadata": `{"permission":"compute.instances.get","resource":"projects/my-project/zones/us-central1-a/instances/vm-1"}`,
				},
				map[string]interface{}{
					"@type":           "type.googleapis.com/google.rpc.BadRequest",
					"fieldViolations": `[{"description":"invalid target","field":"action"}]`,
				},
			},
		},
	}

	if got := d.Get("error"); !reflect.DeepEqual(got, want) {
		t.Errorf("d.Get(error) = %#v, want %#v", got, want)
	}
}
