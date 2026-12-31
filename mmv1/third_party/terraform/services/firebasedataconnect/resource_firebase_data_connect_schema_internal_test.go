package firebasedataconnect

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
)

func TestUnitFirebaseDataConnectSchema_cloudSqlCustomizeDiff(t *testing.T) {
	t.Parallel()

	primary := []interface{}{
		map[string]interface{}{"instance": "projects/my-project/locations/us-central1/instances/primary"},
	}
	secondary := []interface{}{
		map[string]interface{}{"instance": "projects/my-project/locations/us-central1/instances/secondary"},
	}
	schemaID := "projects/my-project/locations/us-central1/services/my-service/schemas/main"

	cases := map[string]struct {
		id       string
		before   interface{}
		after    interface{}
		forceNew bool
	}{
		"new resource with cloud_sql": {
			id:       "",
			before:   []interface{}{},
			after:    primary,
			forceNew: false,
		},
		"cloud_sql added to unlinked schema": {
			id:       schemaID,
			before:   []interface{}{},
			after:    primary,
			forceNew: false,
		},
		"cloud_sql added with nil prior value": {
			id:       schemaID,
			before:   nil,
			after:    primary,
			forceNew: false,
		},
		"cloud_sql unchanged": {
			id:       schemaID,
			before:   primary,
			after:    primary,
			forceNew: false,
		},
		"cloud_sql instance modified": {
			id:       schemaID,
			before:   primary,
			after:    secondary,
			forceNew: false,
		},
		"cloud_sql removed": {
			id:       schemaID,
			before:   primary,
			after:    []interface{}{},
			forceNew: true,
		},
		"cloud_sql removed to nil": {
			id:       schemaID,
			before:   primary,
			after:    nil,
			forceNew: true,
		},
		"unlinked schema without cloud_sql": {
			id:       schemaID,
			before:   []interface{}{},
			after:    []interface{}{},
			forceNew: false,
		},
	}

	for tn, tc := range cases {
		tc := tc
		t.Run(tn, func(t *testing.T) {
			t.Parallel()
			d := &tpgresource.ResourceDiffMock{
				Before: map[string]interface{}{"datasources.0.postgresql.0.cloud_sql": tc.before},
				After:  map[string]interface{}{"datasources.0.postgresql.0.cloud_sql": tc.after},
			}
			if err := firebasedataconnectSchemaCloudSqlCustomizeDiffFunc(d, tc.id); err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if d.IsForceNew != tc.forceNew {
				t.Errorf("ForceNew = %t, want %t", d.IsForceNew, tc.forceNew)
			}
		})
	}
}
