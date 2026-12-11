package logging

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
)

func TestIsSweepableLoggingSink(t *testing.T) {
	cases := map[string]struct {
		rawName string
		want    bool
	}{
		"default sink": {
			rawName: "_Default",
			want:    false,
		},
		"default sink full path": {
			rawName: "projects/my-proj/sinks/_Default",
			want:    false,
		},
		"required sink": {
			rawName: "_Required",
			want:    false,
		},
		"required sink full path": {
			rawName: "organizations/12345/sinks/_Required",
			want:    false,
		},
		"non-test org sink": {
			rawName: "sst_multiorg_activity_sink",
			want:    false,
		},
		"tf-test sink": {
			rawName: "tf-test-sink-92bpic78ch",
			want:    true,
		},
		"tf_test sink": {
			rawName: "tf_test_sink_abc123",
			want:    true,
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			name := tpgresource.GetResourceNameFromSelfLink(tc.rawName)
			if got := isSweepableLoggingSink(name); got != tc.want {
				t.Errorf("isSweepableLoggingSink(%q) = %v, want %v", name, got, tc.want)
			}
		})
	}
}

func TestIsSweepableLoggingExclusion(t *testing.T) {
	cases := map[string]struct {
		name string
		want bool
	}{
		"tf-test exclusion": {
			name: "tf-test-exclusion-abc123",
			want: true,
		},
		"non-test exclusion": {
			name: "prod-noise-filter",
			want: false,
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			if got := isSweepableLoggingExclusion(tc.name); got != tc.want {
				t.Errorf("isSweepableLoggingExclusion(%q) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestIsSweepableLoggingBucket(t *testing.T) {
	cases := map[string]struct {
		rawName        string
		lifecycleState string
		locked         bool
		want           bool
	}{
		"default bucket": {
			rawName:        "projects/p/locations/global/buckets/_Default",
			lifecycleState: "ACTIVE",
			want:           false,
		},
		"required bucket": {
			rawName:        "projects/p/locations/global/buckets/_Required",
			lifecycleState: "ACTIVE",
			want:           false,
		},
		"active test bucket": {
			rawName:        "projects/p/locations/global/buckets/tf-test-bucket-abc123",
			lifecycleState: "ACTIVE",
			want:           true,
		},
		"failed test bucket": {
			rawName:        "projects/p/locations/global/buckets/tf-test-bucket-abc123",
			lifecycleState: "FAILED",
			want:           true,
		},
		"delete requested test bucket": {
			rawName:        "projects/p/locations/global/buckets/tf-test-bucket-abc123",
			lifecycleState: "DELETE_REQUESTED",
			want:           false,
		},
		"locked test bucket": {
			rawName:        "projects/p/locations/global/buckets/tf-test-bucket-abc123",
			lifecycleState: "ACTIVE",
			locked:         true,
			want:           false,
		},
		"non-test active bucket": {
			rawName:        "projects/p/locations/global/buckets/prod-audit-bucket",
			lifecycleState: "ACTIVE",
			want:           false,
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			name := tpgresource.GetResourceNameFromSelfLink(tc.rawName)
			if got := isSweepableLoggingBucket(name, tc.lifecycleState, tc.locked); got != tc.want {
				t.Errorf("isSweepableLoggingBucket(%q, %q, %v) = %v, want %v", name, tc.lifecycleState, tc.locked, got, tc.want)
			}
		})
	}
}
