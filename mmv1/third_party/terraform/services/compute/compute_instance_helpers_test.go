package compute

import (
	"testing"
)

func TestHasTerminationTimeChanged(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		Old, New map[string]interface{}
		Expect   bool
	}{
		"empty": {
			Old:    map[string]interface{}{"termination_time": ""},
			New:    map[string]interface{}{"termination_time": ""},
			Expect: false,
		},
		"new": {
			Old:    map[string]interface{}{"termination_time": ""},
			New:    map[string]interface{}{"termination_time": "2025-01-31T15:04:05Z"},
			Expect: true,
		},
		"changed": {
			Old:    map[string]interface{}{"termination_time": "2025-01-30T15:04:05Z"},
			New:    map[string]interface{}{"termination_time": "2025-01-31T15:04:05Z"},
			Expect: true,
		},
		"same": {
			Old:    map[string]interface{}{"termination_time": "2025-01-30T15:04:05Z"},
			New:    map[string]interface{}{"termination_time": "2025-01-30T15:04:05Z"},
			Expect: false,
		},
	}
	for tn, tc := range cases {
		if hasTerminationTimeChanged(tc.Old, tc.New) != tc.Expect {
			t.Errorf("%s: expected %t for whether termination time matched for old = %q, new = %q", tn, tc.Expect, tc.Old, tc.New)
		}
	}
}

func TestFlattenNetworkInterfaces_InternalNicLoadBalancingIpv6(t *testing.T) {
	t.Parallel()
	d := ResourceComputeInstance().TestResourceData()
	raw := []interface{}{
		map[string]interface{}{
			"network":                             "projects/p/global/networks/default",
			"subnetwork":                          "projects/p/regions/us-central1/subnetworks/default",
			"networkIP":                           "10.0.0.2",
			"internalNicLoadBalancingIpv6Address": "fd20:1::1",
			"internalNicLoadBalancingIpv6PrefixLength": float64(96),
		},
		map[string]interface{}{
			"network":    "projects/p/global/networks/default",
			"subnetwork": "projects/p/regions/us-central1/subnetworks/default",
			"networkIP":  "10.0.0.3",
		},
	}

	flattened, _, _, _, err := flattenNetworkInterfaces(d, nil, raw)
	if err != nil {
		t.Fatalf("flattenNetworkInterfaces returned unexpected error: %v", err)
	}
	if got := flattened[0]["internal_nic_load_balancing_ipv6_address"]; got != "fd20:1::1" {
		t.Errorf("got address %v, want fd20:1::1", got)
	}
	if got := flattened[0]["internal_nic_load_balancing_ipv6_prefix_length"]; got != int64(96) {
		t.Errorf("got prefix length %v, want 96", got)
	}
	if _, exists := flattened[1]["internal_nic_load_balancing_ipv6_address"]; exists {
		t.Errorf("expected address to be omitted when unset")
	}
	if _, exists := flattened[1]["internal_nic_load_balancing_ipv6_prefix_length"]; exists {
		t.Errorf("expected prefix length to be omitted when unset")
	}
}
