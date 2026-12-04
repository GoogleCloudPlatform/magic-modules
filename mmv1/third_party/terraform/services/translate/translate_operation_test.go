package translate

import (
	"testing"
	"time"

	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestTranslateOperationWaitTime(t *testing.T) {
	config := &transport_tpg.Config{}

	t.Run("synchronous call without name", func(t *testing.T) {
		if err := TranslateOperationWaitTime(config, map[string]interface{}{}, "my-project", "Updating Glossary", "ua", time.Minute); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("metadata state SUCCEEDED without done true", func(t *testing.T) {
		op := map[string]interface{}{
			"name": "projects/123/locations/us-central1/operations/op-1",
			"metadata": map[string]interface{}{
				"state": "SUCCEEDED",
			},
		}
		if err := TranslateOperationWaitTime(config, op, "my-project", "Deleting Glossary", "ua", time.Minute); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("done true with error surfaces operation error", func(t *testing.T) {
		op := map[string]interface{}{
			"name": "projects/123/locations/us-central1/operations/op-2",
			"done": true,
			"metadata": map[string]interface{}{
				"state": "SUCCEEDED",
			},
			"error": map[string]interface{}{
				"code":    3,
				"message": "invalid argument",
			},
		}
		if err := TranslateOperationWaitTime(config, op, "my-project", "Updating Glossary", "ua", time.Minute); err == nil {
			t.Fatalf("expected error, got nil")
		}
	})

	t.Run("with response unmarshals completed operation", func(t *testing.T) {
		op := map[string]interface{}{
			"name": "projects/123/locations/us-central1/operations/op-3",
			"done": true,
			"response": map[string]interface{}{
				"name": "projects/123/locations/us-central1/datasets/abc123",
			},
		}
		var resp map[string]interface{}
		if err := TranslateOperationWaitTimeWithResponse(config, op, &resp, "my-project", "Creating Dataset", "ua", time.Minute); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got, want := resp["name"], "projects/123/locations/us-central1/datasets/abc123"; got != want {
			t.Fatalf("got response name %q, want %q", got, want)
		}
	})
}
