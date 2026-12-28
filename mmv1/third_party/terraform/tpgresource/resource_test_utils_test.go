package tpgresource_test

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestReplaceVarsForTest(t *testing.T) {
	cases := []struct {
		name     string
		config   *transport_tpg.Config
		attrs    map[string]string
		linkTmpl string
		want     string
	}{
		{
			name:     "region from attribute",
			config:   &transport_tpg.Config{Region: "europe-west1"},
			attrs:    map[string]string{"region": "regions/us-central1"},
			linkTmpl: "https://{{region}}-aiplatform.googleapis.com/v1/",
			want:     "https://us-central1-aiplatform.googleapis.com/v1/",
		},
		{
			name:     "region falls back to location attribute",
			config:   &transport_tpg.Config{Region: "europe-west1"},
			attrs:    map[string]string{"location": "us-east1"},
			linkTmpl: "https://{{region}}-aiplatform.googleapis.com/v1/",
			want:     "https://us-east1-aiplatform.googleapis.com/v1/",
		},
		{
			name:     "region falls back to zone attribute",
			config:   &transport_tpg.Config{Region: "europe-west1"},
			attrs:    map[string]string{"zone": "zones/us-west1-b"},
			linkTmpl: "https://{{region}}-pubsublite.googleapis.com/v1/admin/",
			want:     "https://us-west1-pubsublite.googleapis.com/v1/admin/",
		},
		{
			name:     "region falls back to config.Region",
			config:   &transport_tpg.Config{Region: "us-central1", Zone: "europe-west1-b"},
			attrs:    map[string]string{},
			linkTmpl: "https://{{region}}-pubsublite.googleapis.com/v1/admin/",
			want:     "https://us-central1-pubsublite.googleapis.com/v1/admin/",
		},
		{
			name:     "region falls back to config.Zone",
			config:   &transport_tpg.Config{Zone: "asia-east1-a"},
			attrs:    map[string]string{},
			linkTmpl: "https://{{region}}-pubsublite.googleapis.com/v1/admin/",
			want:     "https://asia-east1-pubsublite.googleapis.com/v1/admin/",
		},
		{
			name:     "missing location expands to empty",
			config:   &transport_tpg.Config{Region: "us-central1"},
			attrs:    map[string]string{"parent": "projects/p/locations/us-central1/agents/a"},
			linkTmpl: "{{location}}",
			want:     "",
		},
		{
			name:     "present location expands to value",
			config:   &transport_tpg.Config{},
			attrs:    map[string]string{"location": "us-central1"},
			linkTmpl: "{{location}}",
			want:     "us-central1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rs := &terraform.ResourceState{
				Primary: &terraform.InstanceState{
					Attributes: tc.attrs,
				},
			}
			got, err := tpgresource.ReplaceVarsForTest(tc.config, rs, tc.linkTmpl)
			if err != nil {
				t.Fatalf("ReplaceVarsForTest() unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("ReplaceVarsForTest() = %q, want %q", got, tc.want)
			}
		})
	}
}
