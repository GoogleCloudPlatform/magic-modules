package secretmanagerregional

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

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
			name:  "editing instance_id on same secret errors at plan time",
			state: existingState,
			config: map[string]interface{}{
				"project":   "my-project",
				"location":  "us-central1",
				"secret_id": "my-secret",
				"cloud_sql_single_user_credentials": []interface{}{
					map[string]interface{}{
						"instance_id": "other-instance",
						"username":    "my-user",
						"password":    "initial-password",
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
			name:  "editing password on same secret errors at plan time",
			state: existingState,
			config: map[string]interface{}{
				"project":   "my-project",
				"location":  "us-central1",
				"secret_id": "my-secret",
				"cloud_sql_single_user_credentials": []interface{}{
					map[string]interface{}{
						"instance_id": "my-instance",
						"username":    "my-user",
						"password":    "rotated-password",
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
			name:  "editing credentials with new location plans replacement",
			state: existingState,
			config: map[string]interface{}{
				"project":   "my-project",
				"location":  "us-east1",
				"secret_id": "my-secret",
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
			name:  "editing credentials with new project plans replacement",
			state: existingState,
			config: map[string]interface{}{
				"project":   "other-project",
				"location":  "us-central1",
				"secret_id": "my-secret",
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
