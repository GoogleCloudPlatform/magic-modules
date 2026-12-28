package kms

import (
	"testing"
)

func TestUnitKmsCryptoKeyVersion_ekmConnectionBackendOverrideDiffSuppress(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		old      string
		new      string
		expected bool
	}{
		"identical project ID": {
			old:      "projects/my-project/locations/us-central1/ekmConnections/conn-1",
			new:      "projects/my-project/locations/us-central1/ekmConnections/conn-1",
			expected: true,
		},
		"identical project number": {
			old:      "projects/123456789/locations/us-central1/ekmConnections/conn-1",
			new:      "projects/123456789/locations/us-central1/ekmConnections/conn-1",
			expected: true,
		},
		"both empty": {
			old:      "",
			new:      "",
			expected: true,
		},
		"project ID in state vs project number in config": {
			old:      "projects/my-project/locations/us-central1/ekmConnections/conn-1",
			new:      "projects/123456789/locations/us-central1/ekmConnections/conn-1",
			expected: true,
		},
		"project number in state vs project ID in config": {
			old:      "projects/123456789/locations/us-central1/ekmConnections/conn-1",
			new:      "projects/my-project/locations/us-central1/ekmConnections/conn-1",
			expected: true,
		},
		"domain-scoped project ID vs project number": {
			old:      "projects/example.com:my-project/locations/us-central1/ekmConnections/conn-1",
			new:      "projects/123456789/locations/us-central1/ekmConnections/conn-1",
			expected: true,
		},
		"different ekm connection name": {
			old:      "projects/my-project/locations/us-central1/ekmConnections/conn-1",
			new:      "projects/123456789/locations/us-central1/ekmConnections/conn-2",
			expected: false,
		},
		"different location": {
			old:      "projects/my-project/locations/us-central1/ekmConnections/conn-1",
			new:      "projects/123456789/locations/us-east1/ekmConnections/conn-1",
			expected: false,
		},
		"different project IDs": {
			old:      "projects/project-a/locations/us-central1/ekmConnections/conn-1",
			new:      "projects/project-b/locations/us-central1/ekmConnections/conn-1",
			expected: false,
		},
		"different project numbers": {
			old:      "projects/111111/locations/us-central1/ekmConnections/conn-1",
			new:      "projects/222222/locations/us-central1/ekmConnections/conn-1",
			expected: false,
		},
		"clearing field to empty": {
			old:      "projects/my-project/locations/us-central1/ekmConnections/conn-1",
			new:      "",
			expected: false,
		},
		"setting field from empty": {
			old:      "",
			new:      "projects/123456789/locations/us-central1/ekmConnections/conn-1",
			expected: false,
		},
		"malformed path vs valid path": {
			old:      "not-a-valid-path",
			new:      "projects/123456789/locations/us-central1/ekmConnections/conn-1",
			expected: false,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := kmsCryptoKeyVersionEkmConnectionBackendOverrideDiffSuppress("", tc.old, tc.new, nil)
			if got != tc.expected {
				t.Errorf("kmsCryptoKeyVersionEkmConnectionBackendOverrideDiffSuppress(%q, %q) = %v, want %v", tc.old, tc.new, got, tc.expected)
			}
		})
	}
}
