package billingbudgets

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
)

func TestUnitBillingBudget_spendCapAddedCustomizeDiff(t *testing.T) {
	t.Parallel()

	configured := []interface{}{
		map[string]interface{}{"input_state": "CONFIGURED"},
	}
	lifted := []interface{}{
		map[string]interface{}{"input_state": "AWAITING_NEXT_PERIOD"},
	}

	cases := map[string]struct {
		id       string
		before   interface{}
		after    interface{}
		forceNew bool
	}{
		"new resource with spend_cap": {
			id:       "",
			before:   []interface{}{},
			after:    configured,
			forceNew: false,
		},
		"spend_cap added": {
			id:       "billingAccounts/000000-000000-000000/budgets/budget",
			before:   []interface{}{},
			after:    configured,
			forceNew: true,
		},
		"spend_cap added, no prior value": {
			id:       "billingAccounts/000000-000000-000000/budgets/budget",
			before:   nil,
			after:    configured,
			forceNew: true,
		},
		"spend_cap removed": {
			id:       "billingAccounts/000000-000000-000000/budgets/budget",
			before:   configured,
			after:    []interface{}{},
			forceNew: false,
		},
		"spend_cap kept": {
			id:       "billingAccounts/000000-000000-000000/budgets/budget",
			before:   configured,
			after:    configured,
			forceNew: false,
		},
		"spend_cap kept, input_state changed": {
			id:       "billingAccounts/000000-000000-000000/budgets/budget",
			before:   configured,
			after:    lifted,
			forceNew: false,
		},
		"no spend_cap": {
			id:       "billingAccounts/000000-000000-000000/budgets/budget",
			before:   []interface{}{},
			after:    []interface{}{},
			forceNew: false,
		},
	}

	for tn, tc := range cases {
		tc := tc
		t.Run(tn, func(t *testing.T) {
			t.Parallel()
			d := &tpgresource.ResourceDiffMock{
				Before: map[string]interface{}{"spend_cap": tc.before},
				After:  map[string]interface{}{"spend_cap": tc.after},
			}
			if err := billingBudgetSpendCapAddedCustomizeDiffFunc(d, tc.id); err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if d.IsForceNew != tc.forceNew {
				t.Errorf("ForceNew = %t, want %t", d.IsForceNew, tc.forceNew)
			}
		})
	}
}

func TestUnitBillingBudget_flattenSpendCap(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		apiResp         interface{}
		stateInputState string
		want            interface{}
	}{
		"nil response": {
			apiResp: nil,
			want:    nil,
		},
		"empty map response": {
			apiResp: map[string]interface{}{},
			want:    nil,
		},
		"import defaults input_state to CONFIGURED": {
			apiResp: map[string]interface{}{
				"outputState": "CONFIGURED",
				"reconciling": false,
			},
			want: []interface{}{
				map[string]interface{}{
					"input_state":  "CONFIGURED",
					"output_state": "CONFIGURED",
					"reconciling":  false,
				},
			},
		},
		"preserves state input_state when omitted by API": {
			apiResp: map[string]interface{}{
				"outputState": "AWAITING_NEXT_PERIOD",
				"reconciling": true,
			},
			stateInputState: "AWAITING_NEXT_PERIOD",
			want: []interface{}{
				map[string]interface{}{
					"input_state":  "AWAITING_NEXT_PERIOD",
					"output_state": "AWAITING_NEXT_PERIOD",
					"reconciling":  true,
				},
			},
		},
		"ignores empty API inputState and falls back to state": {
			apiResp: map[string]interface{}{
				"inputState":  "",
				"outputState": "ENFORCED",
				"reconciling": false,
			},
			stateInputState: "AWAITING_NEXT_PERIOD",
			want: []interface{}{
				map[string]interface{}{
					"input_state":  "AWAITING_NEXT_PERIOD",
					"output_state": "ENFORCED",
					"reconciling":  false,
				},
			},
		},
		"ignores STATE_UNSPECIFIED API inputState and falls back to state": {
			apiResp: map[string]interface{}{
				"inputState":  "STATE_UNSPECIFIED",
				"outputState": "ENFORCED",
				"reconciling": false,
			},
			stateInputState: "AWAITING_NEXT_PERIOD",
			want: []interface{}{
				map[string]interface{}{
					"input_state":  "AWAITING_NEXT_PERIOD",
					"output_state": "ENFORCED",
					"reconciling":  false,
				},
			},
		},
		"ignores STATE_UNSPECIFIED API inputState on import and defaults to CONFIGURED": {
			apiResp: map[string]interface{}{
				"inputState":  "STATE_UNSPECIFIED",
				"outputState": "CONFIGURED",
				"reconciling": false,
			},
			want: []interface{}{
				map[string]interface{}{
					"input_state":  "CONFIGURED",
					"output_state": "CONFIGURED",
					"reconciling":  false,
				},
			},
		},
		"uses API inputState when explicitly returned": {
			apiResp: map[string]interface{}{
				"inputState":  "AWAITING_NEXT_PERIOD",
				"outputState": "AWAITING_NEXT_PERIOD",
				"reconciling": false,
			},
			stateInputState: "CONFIGURED",
			want: []interface{}{
				map[string]interface{}{
					"input_state":  "AWAITING_NEXT_PERIOD",
					"output_state": "AWAITING_NEXT_PERIOD",
					"reconciling":  false,
				},
			},
		},
	}

	for tn, tc := range cases {
		tc := tc
		t.Run(tn, func(t *testing.T) {
			t.Parallel()
			d := ResourceBillingBudgetsBudget().TestResourceData()
			if tc.stateInputState != "" {
				if err := d.Set("spend_cap", []interface{}{
					map[string]interface{}{"input_state": tc.stateInputState},
				}); err != nil {
					t.Fatalf("failed to seed spend_cap state: %s", err)
				}
			}
			got := flattenBillingBudgetsBudgetSpendCap(tc.apiResp, d, nil)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("flattenBillingBudgetsBudgetSpendCap() = %#v, want %#v", got, tc.want)
			}
		})
	}
}
