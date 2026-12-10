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
			name: "full self link and partial path match",
			old:  "https://www.googleapis.com/compute/v1/projects/p/zones/us-central1-a/storagePools/pool-1",
			new:  "projects/p/zones/us-central1-a/storagePools/pool-1",
			want: true,
		},
		{
			name: "partial path and projectless zone path match",
			old:  "projects/p/zones/us-central1-a/storagePools/pool-1",
			new:  "zones/us-central1-a/storagePools/pool-1",
			want: true,
		},
		{
			name: "partial path and short resource name match",
			old:  "projects/p/zones/us-central1-a/storagePools/pool-1",
			new:  "pool-1",
			want: true,
		},
		{
			name: "same pool name in different zones does not suppress",
			old:  "projects/p/zones/us-central1-a/storagePools/pool-1",
			new:  "projects/p/zones/us-central1-b/storagePools/pool-1",
			want: false,
		},
		{
			name: "different pool names in same zone do not suppress",
			old:  "projects/p/zones/us-central1-a/storagePools/pool-1",
			new:  "projects/p/zones/us-central1-a/storagePools/pool-2",
			want: false,
		},
		{
			name: "different licenses do not suppress",
			old:  "projects/vm-options/global/licenses/enable-vmx",
			new:  "projects/debian-cloud/global/licenses/debian-12-bookworm",
			want: false,
		},
		{
			name: "full license self link and partial path match",
			old:  "https://www.googleapis.com/compute/v1/projects/vm-options/global/licenses/enable-vmx",
			new:  "projects/vm-options/global/licenses/enable-vmx",
			want: true,
		},
		{
			name: "replica zone full self link and partial path match",
			old:  "https://www.googleapis.com/compute/v1/projects/p/zones/us-central1-a",
			new:  "projects/p/zones/us-central1-a",
			want: true,
		},
		{
			name: "different replica zones do not suppress",
			old:  "projects/p/zones/us-central1-a",
			new:  "projects/p/zones/us-central1-b",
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
