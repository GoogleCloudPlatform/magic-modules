package vertexai

import (
	"errors"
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

	const (
		reasonLROInternal  = "Waiting for transient FeatureOnlineStore creation internal error to retry"
		reasonBeingCreated = "Waiting for failed FeatureOnlineStore creation cleanup to finish"
	)

	var typedNilGoogleAPIError *googleapi.Error

	cases := []struct {
		name           string
		err            error
		expected       bool
		expectedReason string
	}{
		{
			name:     "nil error",
			err:      nil,
			expected: false,
		},
		{
			name:     "typed-nil googleapi.Error is not retried",
			err:      typedNilGoogleAPIError,
			expected: false,
		},
		{
			name:           "OperationWait Creating FeatureOnlineStore INTERNAL error",
			err:            fmt.Errorf("Error waiting for Creating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL"}}),
			expected:       true,
			expectedReason: reasonLROInternal,
		},
		{
			name:           "immediate done true create LRO INTERNAL error",
			err:            fmt.Errorf("Error waiting to create FeatureOnlineStore: %s", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL"}}),
			expected:       true,
			expectedReason: reasonLROInternal,
		},
		{
			name:           "outer wrapped Creating FeatureOnlineStore INTERNAL error",
			err:            errors.New("Error waiting to create FeatureOnlineStore: Error waiting for Creating FeatureOnlineStore: Error code 13, message: INTERNAL"),
			expected:       true,
			expectedReason: reasonLROInternal,
		},
		{
			name: "Creating FeatureOnlineStore LRO INTERNAL error with Details",
			err: fmt.Errorf("Error waiting for Creating FeatureOnlineStore: %w", &tpgresource.CommonOpError{
				Status: &cloudresourcemanager.Status{
					Code:    13,
					Message: "INTERNAL",
					Details: []googleapi.RawMessage{
						googleapi.RawMessage(`{"@type":"type.googleapis.com/google.rpc.DebugInfo","detail":"transient"}`),
					},
				},
			}),
			expected:       true,
			expectedReason: reasonLROInternal,
		},
		{
			name:     "bare CommonOpError without Creating FeatureOnlineStore context",
			err:      &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL"}},
			expected: false,
		},
		{
			name:     "Updating FeatureOnlineStore LRO INTERNAL error is not retried",
			err:      fmt.Errorf("Error waiting for Updating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL"}}),
			expected: false,
		},
		{
			name:     "Deleting FeatureOnlineStore LRO INTERNAL error is not retried",
			err:      fmt.Errorf("Error waiting for Deleting FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL"}}),
			expected: false,
		},
		{
			name:     "Creating FeatureOnlineStore LRO non-13 code is not retried",
			err:      fmt.Errorf("Error waiting for Creating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 3, Message: "INVALID_ARGUMENT"}}),
			expected: false,
		},
		{
			name:     "Creating FeatureOnlineStore LRO code 13 non-INTERNAL message is not retried",
			err:      fmt.Errorf("Error waiting for Creating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "UNKNOWN"}}),
			expected: false,
		},
		{
			name:     "Creating FeatureOnlineStore LRO code 13 INTERNAL_FOO prefix is not retried",
			err:      fmt.Errorf("Error waiting for Creating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL_FOO"}}),
			expected: false,
		},
		{
			name:     "Creating FeatureOnlineStore LRO code 13 INTERNAL colon suffix is not retried",
			err:      fmt.Errorf("Error waiting for Creating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL: permanent failure"}}),
			expected: false,
		},
		{
			name: "409 being created in Message",
			err: &googleapi.Error{
				Code:    http.StatusConflict,
				Message: "Re-using the same name as a FeatureOnlineStore being created, projects/p/locations/us-central1/featureOnlineStores/fos.",
			},
			expected:       true,
			expectedReason: reasonBeingCreated,
		},
		{
			name: "409 being created in Body only",
			err: &googleapi.Error{
				Code: http.StatusConflict,
				Body: `{"error":{"code":409,"message":"Re-using the same name as a FeatureOnlineStore being created, projects/p/locations/us-central1/featureOnlineStores/fos.","status":"ALREADY_EXISTS"}}`,
			},
			expected:       true,
			expectedReason: reasonBeingCreated,
		},
		{
			name: "direct %w-wrapped 409 being created returns false without walkError",
			err: fmt.Errorf("request failed: %w", &googleapi.Error{
				Code: http.StatusConflict,
				Body: `{"error":{"code":409,"message":"Re-using the same name as a FeatureOnlineStore being created, projects/p/locations/us-central1/featureOnlineStores/fos."}}`,
			}),
			expected: false,
		},
		{
			name: "%s-formatted outer 409 being created is not retried",
			err: fmt.Errorf("Error creating FeatureOnlineStore: %s", &googleapi.Error{
				Code:    http.StatusConflict,
				Message: "Re-using the same name as a FeatureOnlineStore being created, projects/p/locations/us-central1/featureOnlineStores/fos.",
			}),
			expected: false,
		},
		{
			name: "409 already exists is not retried",
			err: &googleapi.Error{
				Code:    http.StatusConflict,
				Message: "FeatureOnlineStore `fos` already exists in projects/p/locations/us-central1.",
				Body:    `{"error":{"code":409,"message":"FeatureOnlineStore ` + "`fos`" + ` already exists in projects/p/locations/us-central1.","status":"ALREADY_EXISTS"}}`,
			},
			expected: false,
		},
		{
			name: "409 being deleted is not retried",
			err: &googleapi.Error{
				Code:    http.StatusConflict,
				Message: "Re-using the same name as a FeatureOnlineStore being deleted, projects/p/locations/us-central1/featureOnlineStores/fos. Please use a new name or try again later.",
				Body:    `{"error":{"code":409,"message":"Re-using the same name as a FeatureOnlineStore being deleted, projects/p/locations/us-central1/featureOnlineStores/fos. Please use a new name or try again later."}}`,
			},
			expected: false,
		},
		{
			name: "non-409 with same message is not retried",
			err: &googleapi.Error{
				Code:    http.StatusBadRequest,
				Message: "Re-using the same name as a FeatureOnlineStore being created, projects/p/locations/us-central1/featureOnlineStores/fos.",
			},
			expected: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, reason := IsVertexAIFeatureOnlineStoreCreateInternalError(tc.err)
			if got != tc.expected || reason != tc.expectedReason {
				t.Errorf("IsVertexAIFeatureOnlineStoreCreateInternalError(%v) = (%v, %q), want (%v, %q)", tc.err, got, reason, tc.expected, tc.expectedReason)
			}
		})
	}
}

func TestIsVertexAIFeatureOnlineStoreCreateInternalErrorViaIsRetryableError(t *testing.T) {
	t.Parallel()

	predicates := []transport_tpg.RetryErrorPredicateFunc{IsVertexAIFeatureOnlineStoreCreateInternalError}

	cases := []struct {
		name     string
		err      error
		expected bool
	}{
		{
			name:     "nil error is not retried",
			err:      nil,
			expected: false,
		},
		{
			name: "wrapped 409 being created",
			err: fmt.Errorf("request failed: %w", &googleapi.Error{
				Code: http.StatusConflict,
				Body: `{"error":{"code":409,"message":"Re-using the same name as a FeatureOnlineStore being created, projects/p/locations/us-central1/featureOnlineStores/fos."}}`,
			}),
			expected: true,
		},
		{
			name: "errors.Join wrapped 409 being created",
			err: errors.Join(errors.New("outer"), &googleapi.Error{
				Code:    http.StatusConflict,
				Message: "Re-using the same name as a FeatureOnlineStore being created, projects/p/locations/us-central1/featureOnlineStores/fos.",
			}),
			expected: true,
		},
		{
			name:     "%s-formatted outer Create LRO INTERNAL error",
			err:      fmt.Errorf("Error waiting to create FeatureOnlineStore: %s", fmt.Errorf("Error waiting for Creating FeatureOnlineStore: %w", &tpgresource.CommonOpError{Status: &cloudresourcemanager.Status{Code: 13, Message: "INTERNAL"}})),
			expected: true,
		},
		{
			name: "wrapped 409 already exists is not retried",
			err: fmt.Errorf("request failed: %w", &googleapi.Error{
				Code:    http.StatusConflict,
				Message: "FeatureOnlineStore `fos` already exists in projects/p/locations/us-central1.",
			}),
			expected: false,
		},
		{
			name: "%s-formatted outer 409 being created is not retried",
			err: fmt.Errorf("Error creating FeatureOnlineStore: %s", &googleapi.Error{
				Code:    http.StatusConflict,
				Message: "Re-using the same name as a FeatureOnlineStore being created, projects/p/locations/us-central1/featureOnlineStores/fos.",
			}),
			expected: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := transport_tpg.IsRetryableError(tc.err, predicates, nil)
			if got != tc.expected {
				t.Errorf("IsRetryableError(%v) = %v, want %v", tc.err, got, tc.expected)
			}
		})
	}
}
