package compute

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
)

func TestComputeGlobalForwardingRule_allPortsCustomizeDiff(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		allPorts    bool
		ports       []interface{}
		portRange   string
		expectError bool
	}{
		"all_ports false with ports": {
			allPorts:    false,
			ports:       []interface{}{"80", "443"},
			expectError: false,
		},
		"all_ports false with port_range": {
			allPorts:    false,
			portRange:   "80",
			expectError: false,
		},
		"all_ports true alone": {
			allPorts:    true,
			expectError: false,
		},
		"all_ports true with ports": {
			allPorts:    true,
			ports:       []interface{}{"80"},
			expectError: true,
		},
		"all_ports true with port_range": {
			allPorts:    true,
			portRange:   "80",
			expectError: true,
		},
	}

	for tn, tc := range cases {
		d := &tpgresource.ResourceDiffMock{
			After: map[string]interface{}{
				"all_ports":  tc.allPorts,
				"ports":      schema.NewSet(schema.HashString, tc.ports),
				"port_range": tc.portRange,
			},
		}
		err := globalForwardingRuleCustomizeDiffFunc(d)
		if tc.expectError && err == nil {
			t.Errorf("%s: expected error, got nil", tn)
		}
		if !tc.expectError && err != nil {
			t.Errorf("%s: unexpected error: %s", tn, err)
		}
	}
}
