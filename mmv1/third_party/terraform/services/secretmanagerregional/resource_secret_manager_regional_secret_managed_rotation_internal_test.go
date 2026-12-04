package secretmanagerregional

import (
	"context"
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

type secretManagerRegionalSecretManagedRotationDiffMock struct {
	tpgresource.ResourceDiffMock
	id string
}

func (d *secretManagerRegionalSecretManagedRotationDiffMock) Id() string {
	return d.id
}

func (d *secretManagerRegionalSecretManagedRotationDiffMock) HasChange(key string) bool {
	oldVal, newVal := d.GetChange(key)
	return !reflect.DeepEqual(oldVal, newVal)
}

func copyDiffMap(src map[string]interface{}, overrides map[string]interface{}) map[string]interface{} {
	dst := make(map[string]interface{}, len(src)+len(overrides))
	for k, v := range src {
		dst[k] = v
	}
	for k, v := range overrides {
		dst[k] = v
	}
	return dst
}

func TestSecretManagerRegionalSecretManagedRotationCustomizeDiff(t *testing.T) {
	t.Parallel()

	resourceId := "projects/my-project/locations/us-central1/secrets/my-secret"
	baseCreds := []interface{}{
		map[string]interface{}{
			"instance_id": "my-instance",
			"username":    "my-user",
			"password":    "initial-password",
		},
	}
	baseState := map[string]interface{}{
		"project":                           "my-project",
		"location":                          "us-central1",
		"secret_id":                         "my-secret",
		"cloud_sql_single_user_credentials": baseCreds,
		"cloud_sql_single_user_credentials.0.instance_id":         "my-instance",
		"cloud_sql_single_user_credentials.0.username":            "my-user",
		"cloud_sql_single_user_credentials.0.password":            "initial-password",
		"cloud_sql_single_user_credentials.0.password_wo_version": "",
	}
	writeOnlyBefore := map[string]interface{}{
		"project":                           "my-project",
		"location":                          "us-central1",
		"secret_id":                         "my-secret",
		"cloud_sql_single_user_credentials": []interface{}{map[string]interface{}{"instance_id": "my-instance", "username": "my-user", "password_wo_version": "1"}},
		"cloud_sql_single_user_credentials.0.instance_id":         "my-instance",
		"cloud_sql_single_user_credentials.0.username":            "my-user",
		"cloud_sql_single_user_credentials.0.password":            "",
		"cloud_sql_single_user_credentials.0.password_wo_version": "1",
	}

	cases := []struct {
		name      string
		id        string
		before    map[string]interface{}
		after     map[string]interface{}
		wantError bool
	}{
		{
			name:      "initial create",
			id:        "",
			before:    map[string]interface{}{},
			after:     baseState,
			wantError: false,
		},
		{
			name:      "no changes on existing resource",
			id:        resourceId,
			before:    baseState,
			after:     baseState,
			wantError: false,
		},
		{
			name:   "no changes on existing write-only resource with password_wo in proposed diff",
			id:     resourceId,
			before: writeOnlyBefore,
			after: copyDiffMap(writeOnlyBefore, map[string]interface{}{
				"cloud_sql_single_user_credentials":               []interface{}{map[string]interface{}{"instance_id": "my-instance", "username": "my-user", "password_wo": "initial-password", "password_wo_version": "1"}},
				"cloud_sql_single_user_credentials.0.password_wo": "initial-password",
			}),
			wantError: false,
		},
		{
			name: "imported resource without credentials in prior state",
			id:   resourceId,
			before: map[string]interface{}{
				"project":                           "my-project",
				"location":                          "us-central1",
				"secret_id":                         "my-secret",
				"cloud_sql_single_user_credentials": []interface{}{},
			},
			after:     baseState,
			wantError: false,
		},
		{
			name:   "modify instance_id on same secret",
			id:     resourceId,
			before: baseState,
			after: copyDiffMap(baseState, map[string]interface{}{
				"cloud_sql_single_user_credentials.0.instance_id": "other-instance",
			}),
			wantError: true,
		},
		{
			name:   "modify username on same secret",
			id:     resourceId,
			before: baseState,
			after: copyDiffMap(baseState, map[string]interface{}{
				"cloud_sql_single_user_credentials.0.username": "other-user",
			}),
			wantError: true,
		},
		{
			name:   "modify password on same secret",
			id:     resourceId,
			before: baseState,
			after: copyDiffMap(baseState, map[string]interface{}{
				"cloud_sql_single_user_credentials.0.password": "rotated-password",
			}),
			wantError: true,
		},
		{
			name:   "modify password_wo_version on same secret",
			id:     resourceId,
			before: writeOnlyBefore,
			after: copyDiffMap(writeOnlyBefore, map[string]interface{}{
				"cloud_sql_single_user_credentials.0.password_wo_version": "2",
			}),
			wantError: true,
		},
		{
			name:   "modify credentials alongside new secret_id",
			id:     resourceId,
			before: baseState,
			after: copyDiffMap(baseState, map[string]interface{}{
				"secret_id": "my-new-secret",
				"cloud_sql_single_user_credentials.0.instance_id": "other-instance",
				"cloud_sql_single_user_credentials.0.username":    "other-user",
				"cloud_sql_single_user_credentials.0.password":    "new-password",
			}),
			wantError: false,
		},
		{
			name:   "modify credentials alongside new location",
			id:     resourceId,
			before: baseState,
			after: copyDiffMap(baseState, map[string]interface{}{
				"location": "us-east1",
				"cloud_sql_single_user_credentials.0.instance_id": "other-instance",
				"cloud_sql_single_user_credentials.0.username":    "other-user",
				"cloud_sql_single_user_credentials.0.password":    "new-password",
			}),
			wantError: false,
		},
		{
			name:   "modify credentials alongside new project",
			id:     resourceId,
			before: baseState,
			after: copyDiffMap(baseState, map[string]interface{}{
				"project": "other-project",
				"cloud_sql_single_user_credentials.0.instance_id": "other-instance",
				"cloud_sql_single_user_credentials.0.username":    "other-user",
				"cloud_sql_single_user_credentials.0.password":    "new-password",
			}),
			wantError: false,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			diff := &secretManagerRegionalSecretManagedRotationDiffMock{
				ResourceDiffMock: tpgresource.ResourceDiffMock{
					Before: tc.before,
					After:  tc.after,
				},
				id: tc.id,
			}
			err := secretManagerRegionalSecretManagedRotationCustomizeDiffFunc(diff)
			if tc.wantError && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !tc.wantError && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestSecretManagerRegionalSecretManagedRotationSchemaDiff(t *testing.T) {
	t.Parallel()

	res := ResourceSecretManagerRegionalRegionalSecretManagedRotation()
	meta := &transport_tpg.Config{Project: "my-project"}

	existingState := &terraform.InstanceState{
		ID: "projects/my-project/locations/us-central1/secrets/my-secret",
		Attributes: map[string]string{
			"id":                                  "projects/my-project/locations/us-central1/secrets/my-secret",
			"project":                             "my-project",
			"location":                            "us-central1",
			"secret_id":                           "my-secret",
			"cloud_sql_single_user_credentials.#": "1",
			"cloud_sql_single_user_credentials.0.instance_id": "my-instance",
			"cloud_sql_single_user_credentials.0.username":    "my-user",
			"cloud_sql_single_user_credentials.0.password":    "initial-password",
		},
	}

	existingWriteOnlyState := &terraform.InstanceState{
		ID: "projects/my-project/locations/us-central1/secrets/my-secret",
		Attributes: map[string]string{
			"id":                                  "projects/my-project/locations/us-central1/secrets/my-secret",
			"project":                             "my-project",
			"location":                            "us-central1",
			"secret_id":                           "my-secret",
			"cloud_sql_single_user_credentials.#": "1",
			"cloud_sql_single_user_credentials.0.instance_id":         "my-instance",
			"cloud_sql_single_user_credentials.0.username":            "my-user",
			"cloud_sql_single_user_credentials.0.password_wo_version": "1",
		},
	}

	importedState := &terraform.InstanceState{
		ID: "projects/my-project/locations/us-central1/secrets/my-secret",
		Attributes: map[string]string{
			"id":                                  "projects/my-project/locations/us-central1/secrets/my-secret",
			"project":                             "my-project",
			"location":                            "us-central1",
			"secret_id":                           "my-secret",
			"cloud_sql_single_user_credentials.#": "0",
		},
	}

	cases := []struct {
		name            string
		state           *terraform.InstanceState
		config          map[string]interface{}
		wantError       bool
		wantRequiresNew bool
	}{
		{
			name:  "initial create succeeds",
			state: nil,
			config: map[string]interface{}{
				"project":   "my-project",
				"location":  "us-central1",
				"secret_id": "my-secret",
				"cloud_sql_single_user_credentials": []interface{}{
					map[string]interface{}{
						"instance_id": "my-instance",
						"username":    "my-user",
						"password":    "initial-password",
					},
				},
			},
			wantError:       false,
			wantRequiresNew: true,
		},
		{
			name:  "no-op plan on existing resource",
			state: existingState,
			config: map[string]interface{}{
				"project":   "my-project",
				"location":  "us-central1",
				"secret_id": "my-secret",
				"cloud_sql_single_user_credentials": []interface{}{
					map[string]interface{}{
						"instance_id": "my-instance",
						"username":    "my-user",
						"password":    "initial-password",
					},
				},
			},
			wantError:       false,
			wantRequiresNew: false,
		},
		{
			name:  "no-op plan on existing write-only resource",
			state: existingWriteOnlyState,
			config: map[string]interface{}{
				"project":   "my-project",
				"location":  "us-central1",
				"secret_id": "my-secret",
				"cloud_sql_single_user_credentials": []interface{}{
					map[string]interface{}{
						"instance_id":         "my-instance",
						"username":            "my-user",
						"password_wo":         "initial-password",
						"password_wo_version": "1",
					},
				},
			},
			wantError:       false,
			wantRequiresNew: false,
		},
		{
			name:  "bumping password_wo_version on same secret errors at plan time",
			state: existingWriteOnlyState,
			config: map[string]interface{}{
				"project":   "my-project",
				"location":  "us-central1",
				"secret_id": "my-secret",
				"cloud_sql_single_user_credentials": []interface{}{
					map[string]interface{}{
						"instance_id":         "my-instance",
						"username":            "my-user",
						"password_wo":         "rotated-password",
						"password_wo_version": "2",
					},
				},
			},
			wantError: true,
		},
		{
			name:  "editing username on same secret errors at plan time",
			state: existingState,
			config: map[string]interface{}{
				"project":   "my-project",
				"location":  "us-central1",
				"secret_id": "my-secret",
				"cloud_sql_single_user_credentials": []interface{}{
					map[string]interface{}{
						"instance_id": "my-instance",
						"username":    "other-user",
						"password":    "initial-password",
					},
				},
			},
			wantError: true,
		},
		{
			name:  "editing credentials with new secret_id plans replacement",
			state: existingState,
			config: map[string]interface{}{
				"project":   "my-project",
				"location":  "us-central1",
				"secret_id": "my-new-secret",
				"cloud_sql_single_user_credentials": []interface{}{
					map[string]interface{}{
						"instance_id": "other-instance",
						"username":    "other-user",
						"password":    "new-password",
					},
				},
			},
			wantError:       false,
			wantRequiresNew: true,
		},
		{
			name:  "imported state with empty credentials allows plan",
			state: importedState,
			config: map[string]interface{}{
				"project":   "my-project",
				"location":  "us-central1",
				"secret_id": "my-secret",
				"cloud_sql_single_user_credentials": []interface{}{
					map[string]interface{}{
						"instance_id": "my-instance",
						"username":    "my-user",
						"password":    "initial-password",
					},
				},
			},
			wantError:       false,
			wantRequiresNew: true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			diff, err := res.Diff(context.Background(), tc.state, terraform.NewResourceConfigRaw(tc.config), meta)
			if tc.wantError {
				if err == nil {
					t.Fatalf("expected error, got nil (diff=%v)", diff)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			gotRequiresNew := diff != nil && diff.RequiresNew()
			if gotRequiresNew != tc.wantRequiresNew {
				t.Fatalf("RequiresNew() = %v, want %v (diff=%v)", gotRequiresNew, tc.wantRequiresNew, diff)
			}
		})
	}
}
