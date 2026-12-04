package secretmanagerregional

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
)

func TestSecretManagerRegionalSecretRotationCustomizeDiff(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		after     map[string]interface{}
		wantError bool
	}{
		{
			name:      "no rotation configured",
			after:     map[string]interface{}{},
			wantError: false,
		},
		{
			name: "rotation with topics and unset secret_type",
			after: map[string]interface{}{
				"rotation": []interface{}{
					map[string]interface{}{
						"next_rotation_time": "2114-11-30T00:00:00Z",
						"rotation_period":    "7200s",
					},
				},
				"topics": []interface{}{
					map[string]interface{}{
						"name": "projects/my-project/topics/my-topic",
					},
				},
			},
			wantError: false,
		},
		{
			name: "rotation without topics and CLOUD_SQL_DB_CREDENTIALS secret_type",
			after: map[string]interface{}{
				"secret_type": "CLOUD_SQL_DB_CREDENTIALS",
				"rotation": []interface{}{
					map[string]interface{}{
						"next_rotation_time": "2114-11-30T00:00:00Z",
						"rotation_period":    "7200s",
					},
				},
			},
			wantError: false,
		},
		{
			name: "rotation without topics and unset secret_type",
			after: map[string]interface{}{
				"rotation": []interface{}{
					map[string]interface{}{
						"next_rotation_time": "2114-11-30T00:00:00Z",
						"rotation_period":    "7200s",
					},
				},
			},
			wantError: true,
		},
		{
			name: "rotation without topics and ACCESS_KEY secret_type",
			after: map[string]interface{}{
				"secret_type": "ACCESS_KEY",
				"rotation": []interface{}{
					map[string]interface{}{
						"next_rotation_time": "2114-11-30T00:00:00Z",
						"rotation_period":    "7200s",
					},
				},
			},
			wantError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			diff := &tpgresource.ResourceDiffMock{
				After: tc.after,
			}
			err := secretManagerRegionalSecretRotationCustomizeDiffFunc(diff)
			if tc.wantError && err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !tc.wantError && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestExpandSecretManagerRegionalSecretRotationUpdateMask(t *testing.T) {
	t.Parallel()

	rotationBlock := []interface{}{
		map[string]interface{}{
			"next_rotation_time": "2114-11-30T00:00:00Z",
			"rotation_period":    "7200s",
		},
	}

	cases := []struct {
		name       string
		fields     map[string]interface{}
		hasChange  []string
		updateMask []string
		want       []string
	}{
		{
			name:       "unrelated fields unchanged",
			fields:     map[string]interface{}{},
			hasChange:  []string{"effective_labels"},
			updateMask: []string{"labels"},
			want:       []string{"labels"},
		},
		{
			name:       "add rotation with both subfields and labels",
			fields:     map[string]interface{}{"rotation": rotationBlock},
			hasChange:  []string{"rotation", "rotation.0.next_rotation_time", "rotation.0.rotation_period", "effective_labels"},
			updateMask: []string{"rotation", "labels"},
			want:       []string{"rotation.nextRotationTime", "rotation.rotationPeriod", "labels"},
		},
		{
			name:       "update only rotation_period",
			fields:     map[string]interface{}{"rotation": rotationBlock},
			hasChange:  []string{"rotation", "rotation.0.rotation_period"},
			updateMask: []string{"rotation"},
			want:       []string{"rotation.rotationPeriod"},
		},
		{
			name:       "update only next_rotation_time",
			fields:     map[string]interface{}{"rotation": rotationBlock},
			hasChange:  []string{"rotation", "rotation.0.next_rotation_time"},
			updateMask: []string{"rotation"},
			want:       []string{"rotation.nextRotationTime"},
		},
		{
			name:       "clear rotation block",
			fields:     map[string]interface{}{"rotation": []interface{}{}},
			hasChange:  []string{"rotation"},
			updateMask: []string{"rotation", "labels"},
			want:       []string{"rotation.nextRotationTime", "rotation.rotationPeriod", "labels"},
		},
		{
			name:       "fallback when rotation changed without subfield change flags",
			fields:     map[string]interface{}{"rotation": rotationBlock},
			hasChange:  []string{"rotation"},
			updateMask: []string{"rotation"},
			want:       []string{"rotation.nextRotationTime", "rotation.rotationPeriod"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := &tpgresource.ResourceDataMock{
				FieldsInSchema:      tc.fields,
				FieldsWithHasChange: tc.hasChange,
			}
			got := expandSecretManagerRegionalSecretRotationUpdateMask(d, tc.updateMask)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
