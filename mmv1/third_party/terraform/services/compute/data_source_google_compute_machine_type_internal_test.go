package compute

import (
	"reflect"
	"testing"
)

func TestFlattenComputeMachineTypeInt(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input interface{}
		want  interface{}
	}{
		{name: "nil", input: nil, want: nil},
		{name: "float64", input: float64(16384), want: 16384},
		{name: "int64_string", input: "263168", want: 263168},
		{name: "int64", input: int64(128), want: 128},
		{name: "int", input: 4, want: 4},
		{name: "invalid_string", input: "not-a-number", want: "not-a-number"},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := flattenComputeMachineTypeInt(tc.input)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("flattenComputeMachineTypeInt(%v) = %#v, want %#v", tc.input, got, tc.want)
			}
		})
	}
}

func TestFlattenComputeMachineTypeAccelerators(t *testing.T) {
	t.Parallel()

	if got := flattenComputeMachineTypeAccelerators(nil); got != nil {
		t.Errorf("expected nil for nil input, got %#v", got)
	}
	if got := flattenComputeMachineTypeAccelerators([]interface{}{}); got != nil {
		t.Errorf("expected nil for empty slice, got %#v", got)
	}

	input := []interface{}{
		map[string]interface{}{
			"guestAcceleratorType":  "nvidia-l4",
			"guestAcceleratorCount": float64(1),
		},
		map[string]interface{}{},
	}
	want := []map[string]interface{}{
		{
			"guest_accelerator_type":  "nvidia-l4",
			"guest_accelerator_count": 1,
		},
	}
	if got := flattenComputeMachineTypeAccelerators(input); !reflect.DeepEqual(got, want) {
		t.Errorf("flattenComputeMachineTypeAccelerators() = %#v, want %#v", got, want)
	}
}

func TestFlattenComputeMachineTypeBundledLocalSsds(t *testing.T) {
	t.Parallel()

	if got := flattenComputeMachineTypeBundledLocalSsds(nil); got != nil {
		t.Errorf("expected nil for nil input, got %#v", got)
	}
	if got := flattenComputeMachineTypeBundledLocalSsds(map[string]interface{}{}); got != nil {
		t.Errorf("expected nil for empty map, got %#v", got)
	}

	input := map[string]interface{}{
		"defaultInterface": "NVME",
		"partitionCount":   float64(2),
	}
	want := []map[string]interface{}{
		{
			"default_interface": "NVME",
			"partition_count":   2,
		},
	}
	if got := flattenComputeMachineTypeBundledLocalSsds(input); !reflect.DeepEqual(got, want) {
		t.Errorf("flattenComputeMachineTypeBundledLocalSsds() = %#v, want %#v", got, want)
	}
}

func TestFlattenComputeMachineTypeDeprecated(t *testing.T) {
	t.Parallel()

	if got := flattenComputeMachineTypeDeprecated(nil); got != nil {
		t.Errorf("expected nil for nil input, got %#v", got)
	}
	if got := flattenComputeMachineTypeDeprecated(map[string]interface{}{}); got != nil {
		t.Errorf("expected nil for empty map, got %#v", got)
	}

	input := map[string]interface{}{
		"state":       "DEPRECATED",
		"replacement": "https://www.googleapis.com/compute/v1/projects/my-project/zones/us-central1-a/machineTypes/e2-standard-2",
		"deprecated":  "2025-01-01T00:00:00.000-08:00",
		"obsolete":    "2026-01-01T00:00:00.000-08:00",
		"deleted":     "2027-01-01T00:00:00.000-08:00",
	}
	want := []map[string]interface{}{
		{
			"state":       "DEPRECATED",
			"replacement": "https://www.googleapis.com/compute/v1/projects/my-project/zones/us-central1-a/machineTypes/e2-standard-2",
			"deprecated":  "2025-01-01T00:00:00.000-08:00",
			"obsolete":    "2026-01-01T00:00:00.000-08:00",
			"deleted":     "2027-01-01T00:00:00.000-08:00",
		},
	}
	if got := flattenComputeMachineTypeDeprecated(input); !reflect.DeepEqual(got, want) {
		t.Errorf("flattenComputeMachineTypeDeprecated() = %#v, want %#v", got, want)
	}
}
