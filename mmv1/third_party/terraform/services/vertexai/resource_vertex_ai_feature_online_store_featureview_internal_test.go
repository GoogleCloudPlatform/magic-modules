package vertexai

import (
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
)

func TestUnitVertexAIFeatureOnlineStoreFeatureview_serviceAgentTypeCustomDiff(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		before   map[string]interface{}
		after    map[string]interface{}
		forceNew bool
	}{
		{
			name:     "no change unset",
			before:   map[string]interface{}{"service_agent_type": ""},
			after:    map[string]interface{}{"service_agent_type": ""},
			forceNew: false,
		},
		{
			name:     "no change project",
			before:   map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_PROJECT"},
			after:    map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_PROJECT"},
			forceNew: false,
		},
		{
			name:     "no change feature view",
			before:   map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_FEATURE_VIEW"},
			after:    map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_FEATURE_VIEW"},
			forceNew: false,
		},
		{
			name:     "unset to project in-place",
			before:   map[string]interface{}{"service_agent_type": ""},
			after:    map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_PROJECT"},
			forceNew: false,
		},
		{
			name:     "project to unset in-place",
			before:   map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_PROJECT"},
			after:    map[string]interface{}{"service_agent_type": ""},
			forceNew: false,
		},
		{
			name:     "unset to feature view in-place",
			before:   map[string]interface{}{"service_agent_type": ""},
			after:    map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_FEATURE_VIEW"},
			forceNew: false,
		},
		{
			name:     "project to feature view in-place",
			before:   map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_PROJECT"},
			after:    map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_FEATURE_VIEW"},
			forceNew: false,
		},
		{
			name: "project to feature view with continuous sync forces new",
			before: map[string]interface{}{
				"service_agent_type":       "SERVICE_AGENT_TYPE_PROJECT",
				"sync_config.0.continuous": true,
			},
			after: map[string]interface{}{
				"service_agent_type":       "SERVICE_AGENT_TYPE_FEATURE_VIEW",
				"sync_config.0.continuous": true,
			},
			forceNew: true,
		},
		{
			name: "unset to feature view with continuous sync forces new",
			before: map[string]interface{}{
				"service_agent_type":       "",
				"sync_config.0.continuous": true,
			},
			after: map[string]interface{}{
				"service_agent_type":       "SERVICE_AGENT_TYPE_FEATURE_VIEW",
				"sync_config.0.continuous": true,
			},
			forceNew: true,
		},
		{
			name: "unset to feature view with continuous sync and already provisioned email in-place",
			before: map[string]interface{}{
				"service_agent_type":       "",
				"service_account_email":    "p123-456@gcp-sa-aiplatform-fv.iam.gserviceaccount.com",
				"sync_config.0.continuous": true,
			},
			after: map[string]interface{}{
				"service_agent_type":       "SERVICE_AGENT_TYPE_FEATURE_VIEW",
				"service_account_email":    "p123-456@gcp-sa-aiplatform-fv.iam.gserviceaccount.com",
				"sync_config.0.continuous": true,
			},
			forceNew: false,
		},
		{
			name:     "feature view to project forces new",
			before:   map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_FEATURE_VIEW"},
			after:    map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_PROJECT"},
			forceNew: true,
		},
		{
			name:     "feature view to unset forces new",
			before:   map[string]interface{}{"service_agent_type": "SERVICE_AGENT_TYPE_FEATURE_VIEW"},
			after:    map[string]interface{}{"service_agent_type": ""},
			forceNew: true,
		},
		{
			name: "imported feature view with service account email to project forces new",
			before: map[string]interface{}{
				"service_agent_type":    "",
				"service_account_email": "p123-456@gcp-sa-aiplatform-fv.iam.gserviceaccount.com",
			},
			after: map[string]interface{}{
				"service_agent_type":    "SERVICE_AGENT_TYPE_PROJECT",
				"service_account_email": "p123-456@gcp-sa-aiplatform-fv.iam.gserviceaccount.com",
			},
			forceNew: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := &tpgresource.ResourceDiffMock{
				Before: tc.before,
				After:  tc.after,
			}
			if err := resourceVertexAIFeatureOnlineStoreFeatureviewServiceAgentTypeCustomDiffFunc(d); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if d.IsForceNew != tc.forceNew {
				t.Errorf("IsForceNew = %v, want %v", d.IsForceNew, tc.forceNew)
			}
		})
	}
}
