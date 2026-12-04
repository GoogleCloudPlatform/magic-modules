package cloudrunv2

import "testing"

func TestCloudRunV2ServiceResourceLimitsDiffSuppress(t *testing.T) {
	cpuKey := "template.0.containers.0.resources.0.limits.cpu"
	cases := map[string]struct {
		key, old, new string
		expected      bool
	}{
		"cpu set by the API, not in config": {
			key:      cpuKey,
			old:      "1000m",
			new:      "",
			expected: true,
		},
		"cpu in millicores in state, cores in config": {
			key:      cpuKey,
			old:      "1000m",
			new:      "1",
			expected: true,
		},
		"cpu in cores in state, millicores in config": {
			key:      cpuKey,
			old:      "2",
			new:      "2000m",
			expected: true,
		},
		"fractional cpu": {
			key:      cpuKey,
			old:      "500m",
			new:      "0.5",
			expected: true,
		},
		"different cpu": {
			key:      cpuKey,
			old:      "1000m",
			new:      "2",
			expected: false,
		},
		"different fractional cpu": {
			key:      cpuKey,
			old:      "500m",
			new:      "1",
			expected: false,
		},
		"cpu added to config": {
			key:      cpuKey,
			old:      "",
			new:      "1",
			expected: false,
		},
		"invalid cpu value": {
			key:      cpuKey,
			old:      "1000m",
			new:      "one",
			expected: false,
		},
		"invalid millicores value": {
			key:      cpuKey,
			old:      "1",
			new:      "1.5m",
			expected: false,
		},
		"memory is never suppressed": {
			key:      "template.0.containers.0.resources.0.limits.memory",
			old:      "1Gi",
			new:      "",
			expected: false,
		},
		"gpu is never suppressed": {
			key:      "template.0.containers.0.resources.0.limits.nvidia.com/gpu",
			old:      "1",
			new:      "",
			expected: false,
		},
	}

	for tn, tc := range cases {
		if got := cloudRunV2ServiceResourceLimitsDiffSuppress(tc.key, tc.old, tc.new, nil); got != tc.expected {
			t.Errorf("%s: expected %t, got %t", tn, tc.expected, got)
		}
	}
}
