package logging

import "testing"

func TestIsSweepableLoggingSink(t *testing.T) {
	cases := map[string]struct {
		name string
		want bool
	}{
		"default sink": {
			name: "_Default",
			want: false,
		},
		"required sink": {
			name: "_Required",
			want: false,
		},
		"non-test org sink": {
			name: "sst_multiorg_activity_sink",
			want: false,
		},
		"tf-test sink": {
			name: "tf-test-sink-92bpic78ch",
			want: true,
		},
		"tf_test sink": {
			name: "tf_test_sink_abc123",
			want: true,
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			if got := isSweepableLoggingSink(tc.name); got != tc.want {
				t.Errorf("isSweepableLoggingSink(%q) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}
