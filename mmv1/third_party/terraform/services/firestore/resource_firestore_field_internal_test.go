package firestore

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"

	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestUnitFirestoreFieldCreate_retriesCrossTransactionContention(t *testing.T) {
	const fieldPath = "/v1/projects/my-project/databases/my-db/collectionGroups/chatrooms/fields/expireAt"
	field := map[string]interface{}{
		"name":      "projects/my-project/databases/my-db/collectionGroups/chatrooms/fields/expireAt",
		"ttlConfig": map[string]interface{}{"state": "ACTIVE"},
	}
	operation := map[string]interface{}{
		"name":     "projects/my-project/databases/my-db/operations/op-1",
		"done":     true,
		"response": field,
	}

	var patches atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPatch && r.URL.Path == fieldPath:
			if patches.Add(1) == 1 {
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"error": map[string]interface{}{
						"code":    409,
						"message": "Aborted due to cross-transaction contention. This occurs when multiple transactions attempt to access the same data, requiring Firestore to abort at least one in order to enforce serializability.",
						"status":  "ABORTED",
					},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(operation)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/my-project/databases/my-db/operations/op-1":
			_ = json.NewEncoder(w).Encode(operation)
		case r.Method == http.MethodGet && r.URL.Path == fieldPath:
			_ = json.NewEncoder(w).Encode(field)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	config := &transport_tpg.Config{
		Client:          srv.Client(),
		Project:         "my-project",
		UserAgent:       "test",
		PollInterval:    1,
		CustomEndpoints: map[string]string{"firestore_custom_endpoint": srv.URL + "/v1/"},
	}
	d := schema.TestResourceDataRaw(t, ResourceFirestoreField().Schema, map[string]interface{}{
		"database":   "my-db",
		"collection": "chatrooms",
		"field":      "expireAt",
		"ttl_config": []interface{}{map[string]interface{}{}},
	})

	if err := resourceFirestoreFieldCreate(d, config); err != nil {
		t.Fatalf("create failed: %s", err)
	}
	if got := patches.Load(); got != 2 {
		t.Errorf("field was patched %d times, want 2 (1 aborted, 1 retry)", got)
	}
}
