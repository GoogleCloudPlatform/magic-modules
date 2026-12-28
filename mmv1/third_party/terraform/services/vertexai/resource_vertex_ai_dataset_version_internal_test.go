package vertexai

import (
	"errors"
	"fmt"
	"testing"

	"google.golang.org/api/googleapi"
)

func TestTransformVertexAIDatasetVersionReadError(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("network failure")
	for _, tc := range []struct {
		name     string
		err      error
		wantCode int
		wantErr  error
	}{
		{
			name: "missing_version_400_remapped_to_404",
			err: &googleapi.Error{
				Code:    400,
				Message: "DatasetVersion (Project Number: 123456, Dataset ID: 789, Dataset Version ID: 1) is missing.",
			},
			wantCode: 404,
		},
		{
			name: "wrapped_missing_version_400_remapped_to_404",
			err: fmt.Errorf("request failed: %w", &googleapi.Error{
				Code:    400,
				Message: "DatasetVersion (Project Number: 123456, Dataset ID: 789, Dataset Version ID: 2) is missing.",
			}),
			wantCode: 404,
		},
		{
			name: "partial_match_400_unchanged",
			err: &googleapi.Error{
				Code:    400,
				Message: "DatasetVersion (1) invalid: required field is missing.",
			},
			wantCode: 400,
		},
		{
			name: "unrelated_400_unchanged",
			err: &googleapi.Error{
				Code:    400,
				Message: "There are other operations running on the dataset version.",
			},
			wantCode: 400,
		},
		{
			name: "non_400_matching_message_unchanged",
			err: &googleapi.Error{
				Code:    403,
				Message: "DatasetVersion (Project Number: 123456, Dataset ID: 789, Dataset Version ID: 1) is missing.",
			},
			wantCode: 403,
		},
		{
			name:    "non_googleapi_error_unchanged",
			err:     sentinel,
			wantErr: sentinel,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := transformVertexAIDatasetVersionReadError(tc.err)
			if tc.wantErr != nil {
				if !errors.Is(got, tc.wantErr) {
					t.Errorf("got err = %v, want %v", got, tc.wantErr)
				}
				return
			}
			if !errors.Is(got, tc.err) {
				t.Errorf("got err = %v, lost outer error %v", got, tc.err)
			}
			var gErr *googleapi.Error
			if !errors.As(got, &gErr) {
				t.Fatalf("got err type %T, want *googleapi.Error", got)
			}
			if gErr.Code != tc.wantCode {
				t.Errorf("got code = %d, want %d", gErr.Code, tc.wantCode)
			}
		})
	}
}
