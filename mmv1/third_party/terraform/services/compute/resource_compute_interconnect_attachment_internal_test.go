package compute

import (
	"testing"
)

const (
	testInterconnectByName = "https://www.googleapis.com/compute/v1/projects/my-project/global/interconnects/my-interconnect"
	testInterconnectById   = "https://www.googleapis.com/compute/v1/projects/my-project/global/interconnects/1234567890"
)

func TestComputeInterconnectAttachmentIsNameIdSwitch(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		old, new string
		want     bool
	}{
		"name to id": {
			old:  testInterconnectByName,
			new:  testInterconnectById,
			want: true,
		},
		"id to name": {
			old:  testInterconnectById,
			new:  "projects/my-project/global/interconnects/my-interconnect",
			want: true,
		},
		"value without a project uses the default project": {
			old:  testInterconnectByName,
			new:  "global/interconnects/1234567890",
			want: true,
		},
		"same name": {
			old: testInterconnectByName,
			new: "projects/my-project/global/interconnects/my-interconnect",
		},
		"different names": {
			old: testInterconnectByName,
			new: "projects/my-project/global/interconnects/other-interconnect",
		},
		"different ids": {
			old: testInterconnectById,
			new: "projects/my-project/global/interconnects/999",
		},
		"different projects": {
			old: testInterconnectByName,
			new: "projects/other-project/global/interconnects/1234567890",
		},
		"removed": {
			old: testInterconnectByName,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := computeInterconnectAttachmentIsNameIdSwitch(tc.old, tc.new, "my-project"); got != tc.want {
				t.Errorf("computeInterconnectAttachmentIsNameIdSwitch(%q, %q) = %t, want %t", tc.old, tc.new, got, tc.want)
			}
		})
	}
}
