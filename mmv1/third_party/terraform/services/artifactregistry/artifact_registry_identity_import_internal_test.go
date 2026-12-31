package artifactregistry

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestArtifactRegistryIdentityImport_location(t *testing.T) {
	t.Parallel()

	repository := map[string]string{"project": "my-project", "repository_id": "my-repo"}
	projectConfig := map[string]string{"project": "my-project"}

	cases := map[string]struct {
		resource *schema.Resource
		identity map[string]string
		location string
		config   *transport_tpg.Config
		wantId   string
		wantErr  bool
	}{
		"repository defaults to the provider region": {
			resource: ResourceArtifactRegistryRepository(),
			identity: repository,
			config:   &transport_tpg.Config{Region: "us-central1"},
			wantId:   "projects/my-project/locations/us-central1/repositories/my-repo",
		},
		"repository defaults to the region of the provider zone": {
			resource: ResourceArtifactRegistryRepository(),
			identity: repository,
			config:   &transport_tpg.Config{Zone: "us-central1-a"},
			wantId:   "projects/my-project/locations/us-central1/repositories/my-repo",
		},
		"repository keeps the location from the identity": {
			resource: ResourceArtifactRegistryRepository(),
			identity: repository,
			location: "us",
			config:   &transport_tpg.Config{Region: "us-central1"},
			wantId:   "projects/my-project/locations/us/repositories/my-repo",
		},
		"repository fails without a location, region or zone": {
			resource: ResourceArtifactRegistryRepository(),
			identity: repository,
			config:   &transport_tpg.Config{},
			wantErr:  true,
		},
		"rule defaults to the provider region": {
			resource: ResourceArtifactRegistryRule(),
			identity: map[string]string{"project": "my-project", "repository_id": "my-repo", "rule_id": "my-rule"},
			config:   &transport_tpg.Config{Region: "us-central1"},
			wantId:   "projects/my-project/locations/us-central1/repositories/my-repo/rules/my-rule",
		},
		"project config defaults to the provider region": {
			resource: ResourceArtifactRegistryProjectConfig(),
			identity: projectConfig,
			config:   &transport_tpg.Config{Region: "us-central1"},
			wantId:   "projects/my-project/locations/us-central1/projectConfig",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d := tc.resource.Data(nil)
			identity, err := d.Identity()
			if err != nil {
				t.Fatalf("error getting identity: %s", err)
			}
			for k, v := range tc.identity {
				if err := identity.Set(k, v); err != nil {
					t.Fatalf("error setting identity %s: %s", k, err)
				}
			}
			if tc.location != "" {
				if err := identity.Set("location", tc.location); err != nil {
					t.Fatalf("error setting identity location: %s", err)
				}
			}

			_, err = tc.resource.Importer.State(d, tc.config)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got id %q", d.Id())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if d.Id() != tc.wantId {
				t.Errorf("got id %q, want %q", d.Id(), tc.wantId)
			}
		})
	}
}
