package networkmanagementv1

import (
	"fmt"
	"testing"

	"google.golang.org/api/googleapi"
)

func TestIsNetworkMonitoringProviderActivatingError(t *testing.T) {
	t.Parallel()

	activatingMessage := "Cannot delete the resource in state ACTIVATING"
	expectedReason := "NetworkMonitoringProvider is still in state ACTIVATING"

	cases := map[string]struct {
		err            error
		expected       bool
		expectedReason string
	}{
		"nil error": {
			err:            nil,
			expected:       false,
			expectedReason: "",
		},
		"googleapi 400 with ACTIVATING message in body": {
			err: &googleapi.Error{
				Code: 400,
				Body: fmt.Sprintf(`{"error":{"code":400,"message":%q,"status":"FAILED_PRECONDITION"}}`, activatingMessage),
			},
			expected:       true,
			expectedReason: expectedReason,
		},
		"googleapi 400 with ACTIVATING message in Message field": {
			err: &googleapi.Error{
				Code:    400,
				Message: activatingMessage,
			},
			expected:       true,
			expectedReason: expectedReason,
		},
		"googleapi 400 other error": {
			err: &googleapi.Error{
				Code:    400,
				Message: "Invalid request",
				Body:    `{"error":{"code":400,"message":"Invalid request","status":"INVALID_ARGUMENT"}}`,
			},
			expected:       false,
			expectedReason: "",
		},
		"googleapi 404 error": {
			err: &googleapi.Error{
				Code:    404,
				Message: "Resource not found",
			},
			expected:       false,
			expectedReason: "",
		},
		"non-googleapi error": {
			err:            fmt.Errorf("googleapi: Error 400: %s", activatingMessage),
			expected:       false,
			expectedReason: "",
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			isRetryable, reason := IsNetworkMonitoringProviderActivatingError(tc.err)
			if isRetryable != tc.expected || reason != tc.expectedReason {
				t.Errorf("IsNetworkMonitoringProviderActivatingError(%v) = (%v, %q), want (%v, %q)", tc.err, isRetryable, reason, tc.expected, tc.expectedReason)
			}
		})
	}
}
