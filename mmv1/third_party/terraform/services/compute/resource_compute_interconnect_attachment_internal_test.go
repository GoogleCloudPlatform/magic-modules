package compute

import (
	"errors"
	"testing"
)

const (
	testInterconnectByName = "https://www.googleapis.com/compute/v1/projects/my-project/global/interconnects/my-interconnect"
	testInterconnectById   = "https://www.googleapis.com/compute/v1/projects/my-project/global/interconnects/1234567890"
)

func TestComputeInterconnectAttachmentSameInterconnect(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		old, new   string
		lookupId   string
		lookupErr  error
		wantLookup bool
		want       bool
		wantErr    bool
	}{
		"same name in a different URL form": {
			old:  testInterconnectByName,
			new:  "projects/my-project/global/interconnects/my-interconnect",
			want: true,
		},
		"name to id of the same interconnect": {
			old:        testInterconnectByName,
			new:        testInterconnectById,
			lookupId:   "1234567890",
			wantLookup: true,
			want:       true,
		},
		"id to name of the same interconnect": {
			old:        testInterconnectById,
			new:        "projects/my-project/global/interconnects/my-interconnect",
			lookupId:   "1234567890",
			wantLookup: true,
			want:       true,
		},
		"name to id of a different interconnect": {
			old:        testInterconnectByName,
			new:        testInterconnectById,
			lookupId:   "999",
			wantLookup: true,
		},
		"value without a project uses the default project": {
			old:        testInterconnectByName,
			new:        "global/interconnects/1234567890",
			lookupId:   "1234567890",
			wantLookup: true,
			want:       true,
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
		"lookup error": {
			old:        testInterconnectByName,
			new:        testInterconnectById,
			lookupErr:  errors.New("lookup failed"),
			wantLookup: true,
			wantErr:    true,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			lookedUp := false
			getId := func(project, name string) (string, error) {
				lookedUp = true
				if project != "my-project" || name != "my-interconnect" {
					t.Errorf("getId(%q, %q), want getId(%q, %q)", project, name, "my-project", "my-interconnect")
				}
				return tc.lookupId, tc.lookupErr
			}

			got, err := computeInterconnectAttachmentSameInterconnect(tc.old, tc.new, "my-project", getId)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %t", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("same = %t, want %t", got, tc.want)
			}
			if lookedUp != tc.wantLookup {
				t.Errorf("looked up Interconnect = %t, want %t", lookedUp, tc.wantLookup)
			}
		})
	}
}
