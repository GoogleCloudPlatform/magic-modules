package vertexai

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
	cloudresourcemanager "google.golang.org/api/cloudresourcemanager/v1"
	"google.golang.org/api/googleapi"
)

func TestIsVertexAIFeatureOnlineStoreCreateInternalError(t *testing.T) {
	t.Parallel()

	predicates := []transport_tpg.RetryErrorPredicateFunc{IsVertexAIFeatureOnlineStoreCreateInternalError}

	cases := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "polled create LRO INTERNAL error",
			err:      fmt.Errorf("Error waiting to create FeatureOnlineStore: %s", fmt.Errorf("Error waiting for Creating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL"}})),
			expected: true,
		},
		{
			name:     "immediate create LRO INTERNAL error",
			err:      fmt.Errorf("Error waiting to create FeatureOnlineStore: %s", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL"}}),
			expected: true,
		},
		{
			name:     "update LRO INTERNAL error is not retried",
			err:      fmt.Errorf("Error waiting for Updating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL"}}),
			expected: false,
		},
		{
			name:     "create LRO non-13 error is not retried",
			err:      fmt.Errorf("Error waiting for Creating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 3, Message: "INVALID_ARGUMENT"}}),
			expected: false,
		},
		{
			name:     "create LRO non-bare INTERNAL message is not retried",
			err:      fmt.Errorf("Error waiting for Creating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL: permanent failure"}}),
			expected: false,
		},
		{
			name: "wrapped 409 being created",
			err: fmt.Errorf("request failed: %w", &googleapi.Error{
				Code:    http.StatusConflict,
				Message: "Re-using the same name as a FeatureOnlineStore being created, projects/p/locations/us-central1/featureOnlineStores/fos.",
			}),
			expected: true,
		},
		{
			name: "409 already exists is not retried",
			err: &googleapi.Error{
				Code:    http.StatusConflict,
				Message: "FeatureOnlineStore `fos` already exists in projects/p/locations/us-central1.",
			},
			expected: false,
		},
		{
			name: "409 being deleted is not retried",
			err: &googleapi.Error{
				Code:    http.StatusConflict,
				Message: "Re-using the same name as a FeatureOnlineStore being deleted, projects/p/locations/us-central1/featureOnlineStores/fos.",
			},
			expected: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := transport_tpg.IsRetryableError(tc.err, predicates, nil); got != tc.expected {
				t.Errorf("IsRetryableError(%v) = %v, want %v", tc.err, got, tc.expected)
			}
		})
	}
}
