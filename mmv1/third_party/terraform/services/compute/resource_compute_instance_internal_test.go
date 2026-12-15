package compute

import (
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
)

func TestComputeInstance_networkIPCustomizedDiff(t *testing.T) {
	t.Parallel()

	d := &tpgresource.ResourceDiffMock{
		Before: map[string]interface{}{
			"network_interface.#": 0,
		},
		After: map[string]interface{}{
			"network_interface.#": 1,
		},
	}

	err := forceNewIfNetworkIPNotUpdatableFunc(d)
	if err != nil {
		t.Error(err)
	}

	if d.IsForceNew {
		t.Errorf("Expected not force new if network_interface array size changes")
	}

	type NetworkInterface struct {
		Network           string
		Subnetwork        string
		SubnetworkProject string
		NetworkIP         string
	}
	NIBefore := NetworkInterface{
		Network:           "a",
		Subnetwork:        "a",
		SubnetworkProject: "a",
		NetworkIP:         "a",
	}

	cases := map[string]struct {
		ExpectedForceNew bool
		Before           NetworkInterface
		After            NetworkInterface
	}{
		"NetworkIP only change": {
			ExpectedForceNew: true,
			Before:           NIBefore,
			After: NetworkInterface{
				Network:           "a",
				Subnetwork:        "a",
				SubnetworkProject: "a",
				NetworkIP:         "b",
			},
		},
		"NetworkIP and Network change": {
			ExpectedForceNew: false,
			Before:           NIBefore,
			After: NetworkInterface{
				Network:           "b",
				Subnetwork:        "a",
				SubnetworkProject: "a",
				NetworkIP:         "b",
			},
		},
		"NetworkIP and Subnetwork change": {
			ExpectedForceNew: false,
			Before:           NIBefore,
			After: NetworkInterface{
				Network:           "a",
				Subnetwork:        "b",
				SubnetworkProject: "a",
				NetworkIP:         "b",
			},
		},
		"NetworkIP and SubnetworkProject change": {
			ExpectedForceNew: false,
			Before:           NIBefore,
			After: NetworkInterface{
				Network:           "a",
				Subnetwork:        "a",
				SubnetworkProject: "b",
				NetworkIP:         "b",
			},
		},
		"All change": {
			ExpectedForceNew: false,
			Before:           NIBefore,
			After: NetworkInterface{
				Network:           "b",
				Subnetwork:        "b",
				SubnetworkProject: "b",
				NetworkIP:         "b",
			},
		},
		"No change": {
			ExpectedForceNew: false,
			Before:           NIBefore,
			After: NetworkInterface{
				Network:           "a",
				Subnetwork:        "a",
				SubnetworkProject: "a",
				NetworkIP:         "a",
			},
		},
	}

	for tn, tc := range cases {
		d := &tpgresource.ResourceDiffMock{
			Before: map[string]interface{}{
				"network_interface.#":                    1,
				"network_interface.0.network":            tc.Before.Network,
				"network_interface.0.subnetwork":         tc.Before.Subnetwork,
				"network_interface.0.subnetwork_project": tc.Before.SubnetworkProject,
				"network_interface.0.network_ip":         tc.Before.NetworkIP,
			},
			After: map[string]interface{}{
				"network_interface.#":                    1,
				"network_interface.0.network":            tc.After.Network,
				"network_interface.0.subnetwork":         tc.After.Subnetwork,
				"network_interface.0.subnetwork_project": tc.After.SubnetworkProject,
				"network_interface.0.network_ip":         tc.After.NetworkIP,
			},
		}
		err := forceNewIfNetworkIPNotUpdatableFunc(d)
		if err != nil {
			t.Error(err)
		}
		if tc.ExpectedForceNew != d.IsForceNew {
			t.Errorf("%v: expected d.IsForceNew to be %v, but was %v", tn, tc.ExpectedForceNew, d.IsForceNew)
		}
	}
}

func TestPerformanceMonitoringUnitDiffSuppress(t *testing.T) {
	t.Parallel()

	newResource := schema.TestResourceDataRaw(t, map[string]*schema.Schema{}, map[string]interface{}{})
	existingResource := schema.TestResourceDataRaw(t, map[string]*schema.Schema{}, map[string]interface{}{})
	existingResource.SetId("existing")

	cases := map[string]struct {
		old, new string
		data     *schema.ResourceData
		want     bool
	}{
		"new resource preserves standard":                       {old: "", new: "STANDARD", data: newResource, want: false},
		"existing resource suppresses empty to standard":        {old: "", new: "STANDARD", data: existingResource, want: true},
		"existing resource suppresses standard to empty":        {old: "STANDARD", new: "", data: existingResource, want: true},
		"existing resource preserves empty to architectural":    {old: "", new: "ARCHITECTURAL", data: existingResource, want: false},
		"existing resource preserves architectural to standard": {old: "ARCHITECTURAL", new: "STANDARD", data: existingResource, want: false},
		"nil resource does not suppress":                        {old: "", new: "STANDARD", data: nil, want: false},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := performanceMonitoringUnitDiffSuppress("performance_monitoring_unit", tc.old, tc.new, tc.data); got != tc.want {
				t.Fatalf("performanceMonitoringUnitDiffSuppress(%q, %q) = %t, want %t", tc.old, tc.new, got, tc.want)
			}
		})
	}
}

func TestComputeInstance_accessConfigNameCustomizedDiff(t *testing.T) {
	t.Parallel()

	rawWithNatIP := func(natIP cty.Value) cty.Value {
		return cty.ObjectVal(map[string]cty.Value{
			"network_interface": cty.ListVal([]cty.Value{
				cty.ObjectVal(map[string]cty.Value{
					"access_config": cty.ListVal([]cty.Value{
						cty.ObjectVal(map[string]cty.Value{
							"name":   cty.StringVal("Updated NAT"),
							"nat_ip": natIP,
						}),
					}),
				}),
			}),
		})
	}

	cases := map[string]struct {
		before       map[string]interface{}
		after        map[string]interface{}
		rawConfig    cty.Value
		wantForceNew bool
	}{
		"add access_config does not force new": {
			before: map[string]interface{}{
				"network_interface.#":                 1,
				"network_interface.0.access_config.#": 0,
			},
			after: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Custom NAT",
			},
			rawConfig:    rawWithNatIP(cty.NullVal(cty.String)),
			wantForceNew: false,
		},
		"remove access_config does not force new": {
			before: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Custom NAT",
			},
			after: map[string]interface{}{
				"network_interface.#":                 1,
				"network_interface.0.access_config.#": 0,
			},
			rawConfig:    cty.NullVal(cty.EmptyObject),
			wantForceNew: false,
		},
		"unchanged name does not force new": {
			before: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Custom NAT",
			},
			after: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Custom NAT",
			},
			rawConfig:    rawWithNatIP(cty.NullVal(cty.String)),
			wantForceNew: false,
		},
		"rename with static nat_ip updates in place": {
			before: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Custom NAT",
			},
			after: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Updated NAT",
			},
			rawConfig:    rawWithNatIP(cty.StringVal("34.1.2.3")),
			wantForceNew: false,
		},
		"rename with unknown configured nat_ip updates in place": {
			before: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Custom NAT",
			},
			after: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Updated NAT",
			},
			rawConfig:    rawWithNatIP(cty.UnknownVal(cty.String)),
			wantForceNew: false,
		},
		"rename with ephemeral nat_ip forces new": {
			before: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Custom NAT",
			},
			after: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Updated NAT",
			},
			rawConfig:    rawWithNatIP(cty.NullVal(cty.String)),
			wantForceNew: true,
		},
		"rename with empty nat_ip forces new": {
			before: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Custom NAT",
			},
			after: map[string]interface{}{
				"network_interface.#":                      1,
				"network_interface.0.access_config.#":      1,
				"network_interface.0.access_config.0.name": "Updated NAT",
			},
			rawConfig:    rawWithNatIP(cty.StringVal("")),
			wantForceNew: true,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d := &tpgresource.ResourceDiffMock{
				Before:    tc.before,
				After:     tc.after,
				RawConfig: tc.rawConfig,
			}
			if err := forceNewIfAccessConfigNameHasEphemeralIPFunc(d); err != nil {
				t.Fatalf("forceNewIfAccessConfigNameHasEphemeralIPFunc error: %v", err)
			}
			if d.IsForceNew != tc.wantForceNew {
				t.Fatalf("IsForceNew = %t, want %t", d.IsForceNew, tc.wantForceNew)
			}
		})
	}
}
