package compute

import (
	"reflect"
	"testing"
)

func TestExpandAccessConfigs(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		input       []interface{}
		includeName bool
		expect      []interface{}
	}{
		"with name included": {
			input: []interface{}{
				map[string]interface{}{
					"name":         "Custom NAT",
					"nat_ip":       "1.2.3.4",
					"network_tier": "STANDARD",
				},
			},
			includeName: true,
			expect: []interface{}{
				map[string]interface{}{
					"type":        "ONE_TO_ONE_NAT",
					"name":        "Custom NAT",
					"natIP":       "1.2.3.4",
					"networkTier": "STANDARD",
				},
			},
		},
		"with name omitted by default": {
			input: []interface{}{
				map[string]interface{}{
					"name":         "External NAT",
					"nat_ip":       "1.2.3.4",
					"network_tier": "PREMIUM",
				},
			},
			includeName: false,
			expect: []interface{}{
				map[string]interface{}{
					"type":        "ONE_TO_ONE_NAT",
					"natIP":       "1.2.3.4",
					"networkTier": "PREMIUM",
				},
			},
		},
		"without name key": {
			input: []interface{}{
				map[string]interface{}{
					"nat_ip":       "",
					"network_tier": "PREMIUM",
				},
			},
			includeName: true,
			expect: []interface{}{
				map[string]interface{}{
					"type":        "ONE_TO_ONE_NAT",
					"networkTier": "PREMIUM",
				},
			},
		},
		"empty name": {
			input: []interface{}{
				map[string]interface{}{
					"name":         "",
					"nat_ip":       "",
					"network_tier": "",
				},
			},
			includeName: true,
			expect: []interface{}{
				map[string]interface{}{
					"type": "ONE_TO_ONE_NAT",
				},
			},
		},
	}
	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			var got []interface{}
			if tc.includeName {
				got = expandAccessConfigsInternal(tc.input, true)
			} else {
				got = expandAccessConfigs(tc.input)
			}
			if !reflect.DeepEqual(got, tc.expect) {
				t.Errorf("got %#v, want %#v", got, tc.expect)
			}
		})
	}
}
