package compute

import (
	"testing"
)

func TestComputeBackendServiceBackendHash_preference(t *testing.T) {
	t.Parallel()

	backend := func(preference interface{}, includeKey bool) map[string]interface{} {
		b := map[string]interface{}{
			"group":           "https://www.googleapis.com/compute/v1/projects/my-project/zones/us-central1-a/instanceGroups/my-group",
			"balancing_mode":  "UTILIZATION",
			"capacity_scaler": 1.0,
			"description":     "",
			"max_utilization": 0.8,
		}
		if includeKey {
			b["preference"] = preference
		}
		return b
	}

	withoutKey := resourceGoogleComputeBackendServiceBackendHash(backend(nil, false))

	cases := []struct {
		name      string
		a, b      map[string]interface{}
		wantEqual bool
	}{
		{
			name:      "missing key and nil preference match",
			a:         backend(nil, false),
			b:         backend(nil, true),
			wantEqual: true,
		},
		{
			name:      "missing key and empty preference match",
			a:         backend(nil, false),
			b:         backend("", true),
			wantEqual: true,
		},
		{
			name:      "same preference matches",
			a:         backend("PREFERRED", true),
			b:         backend("PREFERRED", true),
			wantEqual: true,
		},
		{
			name:      "PREFERRED and empty differ",
			a:         backend("PREFERRED", true),
			b:         backend("", true),
			wantEqual: false,
		},
		{
			name:      "PREFERRED and DEFAULT differ",
			a:         backend("PREFERRED", true),
			b:         backend("DEFAULT", true),
			wantEqual: false,
		},
		{
			name:      "DEFAULT and empty differ",
			a:         backend("DEFAULT", true),
			b:         backend("", true),
			wantEqual: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ha := resourceGoogleComputeBackendServiceBackendHash(tc.a)
			hb := resourceGoogleComputeBackendServiceBackendHash(tc.b)
			if (ha == hb) != tc.wantEqual {
				t.Errorf("hash(%v) = %d, hash(%v) = %d, wantEqual = %v", tc.a["preference"], ha, tc.b["preference"], hb, tc.wantEqual)
			}
		})
	}

	if got := resourceGoogleComputeBackendServiceBackendHash(backend("", true)); got != withoutKey {
		t.Errorf("empty preference hash %d != missing-key hash %d", got, withoutKey)
	}
}
