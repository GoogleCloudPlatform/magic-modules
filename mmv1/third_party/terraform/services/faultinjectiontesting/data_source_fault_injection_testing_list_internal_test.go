package faultinjectiontesting

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestFlattenFaultInjectionTestingErrorDetails(t *testing.T) {
	cases := []struct {
		name  string
		input interface{}
		want  interface{}
	}{
		{name: "nil", input: nil, want: nil},
		{name: "empty_maps_only", input: []interface{}{map[string]interface{}{}, "bad"}, want: nil},
		{
			name: "nested_and_scalar_values",
			input: []interface{}{
				map[string]interface{}{
					"@type":    "type.googleapis.com/google.rpc.ErrorInfo",
					"reason":   "PERMISSION_DENIED",
					"metadata": map[string]interface{}{"resource": "vm-1", "count": json.Number("2")},
					"retry":    true,
					"empty":    nil,
				},
			},
			want: []interface{}{
				map[string]string{
					"@type":    "type.googleapis.com/google.rpc.ErrorInfo",
					"reason":   "PERMISSION_DENIED",
					"metadata": `{"count":2,"resource":"vm-1"}`,
					"retry":    "true",
					"empty":    "null",
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := flattenFaultInjectionTestingValidationErrorDetails(tc.input, nil, nil); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("validation error details = %#v, want %#v", got, tc.want)
			}
			if got := flattenFaultInjectionTestingExperimentErrorDetails(tc.input, nil, nil); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("experiment error details = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestFlattenFaultInjectionTestingStatusError(t *testing.T) {
	cases := []struct {
		name  string
		input interface{}
		want  interface{}
	}{
		{name: "nil", input: nil, want: nil},
		{name: "unrecognized_keys", input: map[string]interface{}{"unknown": "x"}, want: nil},
		{
			name: "json_number_and_nested_details",
			input: map[string]interface{}{
				"code":    json.Number("7"),
				"message": "denied",
				"details": []interface{}{
					map[string]interface{}{"@type": "ErrorInfo", "items": []interface{}{"a", 1}},
				},
			},
			want: []interface{}{
				map[string]interface{}{
					"code":    7,
					"message": "denied",
					"details": []interface{}{map[string]string{"@type": "ErrorInfo", "items": `["a",1]`}},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := flattenFaultInjectionTestingStatusError(tc.input); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("status error = %#v, want %#v", got, tc.want)
			}
		})
	}
}
