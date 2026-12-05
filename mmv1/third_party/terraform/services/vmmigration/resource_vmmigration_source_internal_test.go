package vmmigration

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
)

func TestUnitVmmigrationSource_sourceTypeCustomizeDiff(t *testing.T) {
	t.Parallel()

	vmwareBlock := []interface{}{map[string]interface{}{"username": "u1"}}
	vmwareUpdated := []interface{}{map[string]interface{}{"username": "u2"}}
	awsBlock := []interface{}{map[string]interface{}{"aws_region": "us-east-1"}}
	awsUpdated := []interface{}{map[string]interface{}{"aws_region": "us-east-1", "inventory_security_group_names": []interface{}{"sg-1"}}}
	azureBlock := []interface{}{map[string]interface{}{"azure_location": "eastus"}}
	azureUpdated := []interface{}{map[string]interface{}{"azure_location": "eastus", "migration_resources_user_tags": map[string]interface{}{"k": "v"}}}

	cases := []struct {
		name         string
		before       map[string]interface{}
		after        map[string]interface{}
		wantForceNew bool
	}{
		{
			name:         "create vmware does not force new",
			before:       map[string]interface{}{},
			after:        map[string]interface{}{"vmware": vmwareBlock},
			wantForceNew: false,
		},
		{
			name:         "in-place vmware update does not force new",
			before:       map[string]interface{}{"vmware": vmwareBlock},
			after:        map[string]interface{}{"vmware": vmwareUpdated},
			wantForceNew: false,
		},
		{
			name:         "in-place aws update does not force new",
			before:       map[string]interface{}{"aws": awsBlock},
			after:        map[string]interface{}{"aws": awsUpdated},
			wantForceNew: false,
		},
		{
			name:         "in-place azure update does not force new",
			before:       map[string]interface{}{"azure": azureBlock},
			after:        map[string]interface{}{"azure": azureUpdated},
			wantForceNew: false,
		},
		{
			name:         "switching vmware to aws forces new",
			before:       map[string]interface{}{"vmware": vmwareBlock},
			after:        map[string]interface{}{"aws": awsBlock},
			wantForceNew: true,
		},
		{
			name:         "switching aws to azure forces new",
			before:       map[string]interface{}{"aws": awsBlock},
			after:        map[string]interface{}{"azure": azureBlock},
			wantForceNew: true,
		},
		{
			name:         "switching azure to vmware forces new",
			before:       map[string]interface{}{"azure": azureBlock},
			after:        map[string]interface{}{"vmware": vmwareBlock},
			wantForceNew: true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := &tpgresource.ResourceDiffMock{
				Before: tc.before,
				After:  tc.after,
			}
			if err := vmmigrationSourceTypeCustomizeDiffFunc(d); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if d.IsForceNew != tc.wantForceNew {
				t.Errorf("IsForceNew = %v, want %v", d.IsForceNew, tc.wantForceNew)
			}
		})
	}
}
