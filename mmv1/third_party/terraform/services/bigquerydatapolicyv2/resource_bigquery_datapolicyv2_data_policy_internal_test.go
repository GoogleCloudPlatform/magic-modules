package bigquerydatapolicyv2

import (
	"testing"
)

func TestBigqueryDatapolicyv2DataPolicyMatchingConditionForceNew(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		isCreate      bool
		hasChange     bool
		newValueKnown bool
		oldVal        interface{}
		newVal        interface{}
		wantForceNew  bool
	}{
		{
			name:          "create with matching_condition set",
			isCreate:      true,
			hasChange:     true,
			newValueKnown: true,
			oldVal:        "",
			newVal:        "COLUMN_HAS_TAG_KEY('proj/key')",
			wantForceNew:  false,
		},
		{
			name:          "update with no change to matching_condition",
			isCreate:      false,
			hasChange:     false,
			newValueKnown: true,
			oldVal:        "COLUMN_HAS_TAG_KEY('proj/key')",
			newVal:        "COLUMN_HAS_TAG_KEY('proj/key')",
			wantForceNew:  false,
		},
		{
			name:          "update from one non-empty matching_condition to another known value",
			isCreate:      false,
			hasChange:     true,
			newValueKnown: true,
			oldVal:        "COLUMN_HAS_TAG_KEY('proj/key1')",
			newVal:        "COLUMN_MATCH_TAG('proj/key1', 'val1')",
			wantForceNew:  false,
		},
		{
			name:          "update from non-empty matching_condition to unknown interpolated value",
			isCreate:      false,
			hasChange:     true,
			newValueKnown: false,
			oldVal:        "COLUMN_HAS_TAG_KEY('proj/key1')",
			newVal:        "",
			wantForceNew:  false,
		},
		{
			name:          "remove matching_condition from existing condition-based policy",
			isCreate:      false,
			hasChange:     true,
			newValueKnown: true,
			oldVal:        "COLUMN_HAS_TAG_KEY('proj/key1')",
			newVal:        "",
			wantForceNew:  true,
		},
		{
			name:          "add known matching_condition to existing condition-less policy",
			isCreate:      false,
			hasChange:     true,
			newValueKnown: true,
			oldVal:        "",
			newVal:        "COLUMN_HAS_TAG_KEY('proj/key1')",
			wantForceNew:  true,
		},
		{
			name:          "add unknown interpolated matching_condition to existing condition-less policy",
			isCreate:      false,
			hasChange:     true,
			newValueKnown: false,
			oldVal:        "",
			newVal:        "",
			wantForceNew:  true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := shouldForceNewMatchingCondition(tc.isCreate, tc.hasChange, tc.newValueKnown, tc.oldVal, tc.newVal)
			if got != tc.wantForceNew {
				t.Errorf("shouldForceNewMatchingCondition(%v, %v, %v, %q, %q) = %v, want %v",
					tc.isCreate, tc.hasChange, tc.newValueKnown, tc.oldVal, tc.newVal, got, tc.wantForceNew)
			}
		})
	}
}
