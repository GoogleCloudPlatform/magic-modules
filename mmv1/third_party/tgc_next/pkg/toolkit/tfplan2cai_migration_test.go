package toolkit

import (
	"testing"
)

func TestIsSupported(t *testing.T) {
	migratedMap := map[string]bool{
		"google_compute_instance": true,
	}

	tests := []struct {
		name     string
		resource string
		expected bool
	}{
		{
			name:     "Migrated resource",
			resource: "google_compute_instance",
			expected: true,
		},
		{
			name:     "Legacy resource",
			resource: "google_project", // Assuming this is in legacy converters
			expected: true,
		},
		{
			name:     "Unsupported resource",
			resource: "google_invalid_resource",
			expected: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := IsSupported(tc.resource, migratedMap)
			if got != tc.expected {
				t.Errorf("IsSupported(%q) = %v, want %v", tc.resource, got, tc.expected)
			}
		})
	}
}
