package compute

import "testing"

func TestRegionInstanceGroupManager_compareSelfLinkOrResourceNameNonEmpty(t *testing.T) {
	cases := []struct {
		name string
		old  string
		new  string
		want bool
	}{
		{
			name: "empty old and empty new must not suppress inside TypeSet",
			old:  "",
			new:  "",
			want: false,
		},
		{
			name: "empty old and non-empty new",
			old:  "",
			new:  "projects/p/zones/us-central1-a/storagePools/pool-1",
			want: false,
		},
		{
			name: "non-empty old and empty new",
			old:  "projects/p/zones/us-central1-a/storagePools/pool-1",
			new:  "",
			want: false,
		},
		{
			name: "identical non-empty projectless partial paths match",
			old:  "zones/us-central1-a/storagePools/pool-1",
			new:  "zones/us-central1-a/storagePools/pool-1",
			want: true,
		},
		{
			name: "full self link old matches projectless partial path new",
			old:  "https://www.googleapis.com/compute/v1/projects/p/zones/us-central1-a/storagePools/pool-1",
			new:  "zones/us-central1-a/storagePools/pool-1",
			want: true,
		},
		{
			name: "symmetric: projectless partial path old matches full self link new",
			old:  "zones/us-central1-a/storagePools/pool-1",
			new:  "https://www.googleapis.com/compute/v1/projects/p/zones/us-central1-a/storagePools/pool-1",
			want: true,
		},
		{
			name: "symmetric: different zones do not suppress",
			old:  "zones/us-central1-a/storagePools/pool-1",
			new:  "https://www.googleapis.com/compute/v1/projects/p/zones/us-central1-b/storagePools/pool-1",
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := compareSelfLinkOrResourceNameNonEmpty("", tc.old, tc.new, nil); got != tc.want {
				t.Errorf("compareSelfLinkOrResourceNameNonEmpty(%q, %q) = %v, want %v", tc.old, tc.new, got, tc.want)
			}
		})
	}
}
