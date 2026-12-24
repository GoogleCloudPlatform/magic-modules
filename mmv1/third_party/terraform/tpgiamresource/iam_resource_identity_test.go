package tpgiamresource

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func newTestIamIdentity(
	t *testing.T,
	params []IamIdentityParam,
	resourceAttrs map[string]interface{},
	identityAttrs map[string]string,
) (*schema.ResourceData, *schema.IdentityData) {
	t.Helper()

	resSchema := map[string]*schema.Schema{
		"project":  {Type: schema.TypeString, Optional: true},
		"region":   {Type: schema.TypeString, Optional: true},
		"zone":     {Type: schema.TypeString, Optional: true},
		"location": {Type: schema.TypeString, Optional: true},
	}
	idSchema := make(map[string]*schema.Schema, len(params))
	for _, p := range params {
		idSchema[p.IdentityKey] = &schema.Schema{
			Type:              schema.TypeString,
			OptionalForImport: true,
		}
	}

	r := &schema.Resource{
		Schema: resSchema,
		Identity: &schema.ResourceIdentity{
			Version: 1,
			SchemaFunc: func() map[string]*schema.Schema {
				return idSchema
			},
		},
	}

	rd := r.TestResourceData()
	for k, v := range resourceAttrs {
		if err := rd.Set(k, v); err != nil {
			t.Fatalf("setting resource attribute %q: %v", k, err)
		}
	}

	identity, err := rd.Identity()
	if err != nil {
		t.Fatalf("creating identity: %v", err)
	}
	for k, v := range identityAttrs {
		if err := identity.Set(k, v); err != nil {
			t.Fatalf("setting identity attribute %q: %v", k, err)
		}
	}

	return rd, identity
}

func TestParseIamResourceIdentity(t *testing.T) {
	t.Parallel()

	bucketCfg := IamResourceIdentityConfig{
		Params: []IamIdentityParam{
			{Key: "bucket", IdentityKey: "bucket"},
		},
		UriFormat: "b/%s",
	}
	subscriptionCfg := IamResourceIdentityConfig{
		Params: []IamIdentityParam{
			{Key: "project", IdentityKey: "project"},
			{Key: "subscription", IdentityKey: "subscription"},
		},
		UriFormat: "projects/%s/subscriptions/%s",
	}
	parentScopedCfg := IamResourceIdentityConfig{
		Params: []IamIdentityParam{
			{Key: "parent", IdentityKey: "parent"},
			{Key: "location", IdentityKey: "location"},
			{Key: "name", IdentityKey: "name"},
		},
		UriFormat: "%s/locations/%s/resources/%s",
	}
	literalDotCfg := IamResourceIdentityConfig{
		Params: []IamIdentityParam{
			{Key: "project", IdentityKey: "project"},
			{Key: "item", IdentityKey: "item"},
		},
		UriFormat: "v1.0/projects/%s/items/%s",
	}
	locationCfg := IamResourceIdentityConfig{
		Params: []IamIdentityParam{
			{Key: "project", IdentityKey: "project"},
			{Key: "location", IdentityKey: "location"},
			{Key: "dataStoreId", IdentityKey: "data_store_id"},
		},
		UriFormat: "projects/%s/locations/%s/collections/default_collection/dataStores/%s",
	}
	regionCfg := IamResourceIdentityConfig{
		Params: []IamIdentityParam{
			{Key: "project", IdentityKey: "project"},
			{Key: "region", IdentityKey: "region"},
			{Key: "disk", IdentityKey: "disk"},
		},
		UriFormat: "projects/%s/regions/%s/disks/%s",
	}
	zoneCfg := IamResourceIdentityConfig{
		Params: []IamIdentityParam{
			{Key: "project", IdentityKey: "project"},
			{Key: "zone", IdentityKey: "zone"},
			{Key: "instance", IdentityKey: "instance"},
		},
		UriFormat: "projects/%s/zones/%s/instances/%s",
	}

	tests := []struct {
		name          string
		rc            IamResourceIdentityConfig
		resourceAttrs map[string]interface{}
		identityAttrs map[string]string
		config        *transport_tpg.Config
		want          string
		wantErrSubstr string
	}{
		{
			name:          "single param short name",
			rc:            bucketCfg,
			identityAttrs: map[string]string{"bucket": "my-bucket"},
			want:          "b/my-bucket",
		},
		{
			name:          "single param canonical URI",
			rc:            bucketCfg,
			identityAttrs: map[string]string{"bucket": "b/my-bucket"},
			want:          "b/my-bucket",
		},
		{
			name: "multi param short values",
			rc:   subscriptionCfg,
			identityAttrs: map[string]string{
				"project":      "my-project",
				"subscription": "my-subscription",
			},
			want: "projects/my-project/subscriptions/my-subscription",
		},
		{
			name: "full URI in final param populates omitted earlier params",
			rc:   subscriptionCfg,
			identityAttrs: map[string]string{
				"subscription": "projects/uri-project/subscriptions/my-subscription",
			},
			want: "projects/uri-project/subscriptions/my-subscription",
		},
		{
			name: "full URI in final param overrides earlier param",
			rc:   subscriptionCfg,
			identityAttrs: map[string]string{
				"project":      "other-project",
				"subscription": "projects/uri-project/subscriptions/my-subscription",
			},
			want: "projects/uri-project/subscriptions/my-subscription",
		},
		{
			name: "parent format with slashes in non-final and final params",
			rc:   parentScopedCfg,
			identityAttrs: map[string]string{
				"name": "organizations/123456/locations/us-central1/resources/ns/my-res",
			},
			want: "organizations/123456/locations/us-central1/resources/ns/my-res",
		},
		{
			name: "URI format escapes regex metacharacters on match",
			rc:   literalDotCfg,
			identityAttrs: map[string]string{
				"item": "v1.0/projects/my-project/items/my-item",
			},
			want: "v1.0/projects/my-project/items/my-item",
		},
		{
			name: "URI format escapes regex metacharacters on mismatch",
			rc:   literalDotCfg,
			identityAttrs: map[string]string{
				"item": "v1X0/projects/my-project/items/my-item",
			},
			config:        &transport_tpg.Config{},
			wantErrSubstr: "project: required field is not set",
		},
		{
			name: "default project resolved from provider config",
			rc:   subscriptionCfg,
			identityAttrs: map[string]string{
				"subscription": "my-subscription",
			},
			config: &transport_tpg.Config{Project: "default-project"},
			want:   "projects/default-project/subscriptions/my-subscription",
		},
		{
			name:          "default project from resource data takes precedence over provider config",
			rc:            subscriptionCfg,
			resourceAttrs: map[string]interface{}{"project": "resource-project"},
			identityAttrs: map[string]string{
				"subscription": "my-subscription",
			},
			config: &transport_tpg.Config{Project: "default-project"},
			want:   "projects/resource-project/subscriptions/my-subscription",
		},
		{
			name: "default project and location resolved from provider config",
			rc:   locationCfg,
			identityAttrs: map[string]string{
				"data_store_id": "ds-1",
			},
			config: &transport_tpg.Config{Project: "default-project", Region: "us-central1"},
			want:   "projects/default-project/locations/us-central1/collections/default_collection/dataStores/ds-1",
		},
		{
			name: "default region resolved from provider config",
			rc:   regionCfg,
			identityAttrs: map[string]string{
				"disk": "disk-1",
			},
			config: &transport_tpg.Config{Project: "default-project", Region: "us-east1"},
			want:   "projects/default-project/regions/us-east1/disks/disk-1",
		},
		{
			name: "default zone resolved from provider config",
			rc:   zoneCfg,
			identityAttrs: map[string]string{
				"instance": "inst-1",
			},
			config: &transport_tpg.Config{Project: "default-project", Zone: "us-east1-b"},
			want:   "projects/default-project/zones/us-east1-b/instances/inst-1",
		},
		{
			name: "missing required non-defaultable param",
			rc:   subscriptionCfg,
			identityAttrs: map[string]string{
				"project": "my-project",
			},
			config:        &transport_tpg.Config{},
			wantErrSubstr: `import identity is missing attribute "subscription"`,
		},
		{
			name: "missing defaultable project without fallback",
			rc:   subscriptionCfg,
			identityAttrs: map[string]string{
				"subscription": "my-subscription",
			},
			config:        &transport_tpg.Config{},
			wantErrSubstr: "project: required field is not set",
		},
		{
			name: "missing defaultable location without fallback",
			rc:   locationCfg,
			identityAttrs: map[string]string{
				"project":       "my-project",
				"data_store_id": "ds-1",
			},
			config:        &transport_tpg.Config{},
			wantErrSubstr: "Unable to determine location",
		},
		{
			name: "missing non-defaultable parent when URI does not match",
			rc:   parentScopedCfg,
			identityAttrs: map[string]string{
				"location": "us-central1",
				"name":     "not-a-full-uri",
			},
			config:        &transport_tpg.Config{},
			wantErrSubstr: `import identity is missing attribute "parent"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rd, identity := newTestIamIdentity(t, tc.rc.Params, tc.resourceAttrs, tc.identityAttrs)

			got, err := ParseIamResourceIdentity(rd, identity, tc.config, tc.rc)
			if tc.wantErrSubstr != "" {
				if err == nil {
					t.Fatalf("ParseIamResourceIdentity() error = nil, want error containing %q (got %q)", tc.wantErrSubstr, got)
				}
				if !strings.Contains(err.Error(), tc.wantErrSubstr) {
					t.Fatalf("ParseIamResourceIdentity() error = %q, want substring %q", err.Error(), tc.wantErrSubstr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseIamResourceIdentity() unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("ParseIamResourceIdentity() = %q, want %q", got, tc.want)
			}
		})
	}
}
