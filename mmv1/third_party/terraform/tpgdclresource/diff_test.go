package tpgdclresource

import "testing"

func TestDiffMapWithBoolFields(t *testing.T) {
	t.Parallel()

	type item struct {
		Enabled *bool `json:"enabled"`
	}

	info := DiffInfo{
		OperationSelector: TriggersOperation("updateOp"),
	}

	cases := []struct {
		name     string
		desired  map[string]item
		actual   map[string]item
		wantDiff bool
	}{
		{
			name:     "false to true (actual nil)",
			desired:  map[string]item{"a": {Enabled: Bool(true)}},
			actual:   map[string]item{"a": {Enabled: nil}},
			wantDiff: true,
		},
		{
			name:     "false to true (actual false)",
			desired:  map[string]item{"a": {Enabled: Bool(true)}},
			actual:   map[string]item{"a": {Enabled: Bool(false)}},
			wantDiff: true,
		},
		{
			name:     "true to false",
			desired:  map[string]item{"a": {Enabled: Bool(false)}},
			actual:   map[string]item{"a": {Enabled: Bool(true)}},
			wantDiff: true,
		},
		{
			name:     "false matches nil",
			desired:  map[string]item{"a": {Enabled: Bool(false)}},
			actual:   map[string]item{"a": {Enabled: nil}},
			wantDiff: false,
		},
		{
			name:     "true matches true",
			desired:  map[string]item{"a": {Enabled: Bool(true)}},
			actual:   map[string]item{"a": {Enabled: Bool(true)}},
			wantDiff: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			diffs, err := Diff(tc.desired, tc.actual, info, FieldName{FieldName: "Items"})
			if err != nil {
				t.Fatalf("Diff returned unexpected error: %v", err)
			}
			gotDiff := len(diffs) > 0
			if gotDiff != tc.wantDiff {
				t.Fatalf("Diff() gotDiff=%v (diffs=%v), want %v", gotDiff, diffs, tc.wantDiff)
			}
		})
	}
}
