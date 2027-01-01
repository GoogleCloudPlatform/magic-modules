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

func newFirestoreDatabaseTestServer(t *testing.T, forbiddenReads int32, forbiddenBody string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var reads atomic.Int32
	database := map[string]interface{}{
		"name":       "projects/my-project/databases/my-db",
		"locationId": "nam5",
		"type":       "FIRESTORE_NATIVE",
	}
	operation := map[string]interface{}{
		"name":     "projects/my-project/databases/my-db/operations/op-1",
		"done":     true,
		"response": database,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/projects/my-project/databases":
			_ = json.NewEncoder(w).Encode(operation)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/my-project/databases/my-db/operations/op-1":
			_ = json.NewEncoder(w).Encode(operation)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/projects/my-project/databases/my-db":
			if reads.Add(1) <= forbiddenReads {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"error": map[string]interface{}{"code": 403, "message": forbiddenBody, "status": "PERMISSION_DENIED"},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(database)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &reads
}

func testFirestoreDatabaseCreate(t *testing.T, srv *httptest.Server) (*schema.ResourceData, error) {
	t.Helper()
	config := &transport_tpg.Config{
		Client:          srv.Client(),
		Project:         "my-project",
		UserAgent:       "test",
		PollInterval:    1,
		CustomEndpoints: map[string]string{"firestore_custom_endpoint": srv.URL + "/v1/"},
	}
	d := schema.TestResourceDataRaw(t, ResourceFirestoreDatabase().Schema, map[string]interface{}{
		"name":        "my-db",
		"location_id": "nam5",
		"type":        "FIRESTORE_NATIVE",
	})
	return d, resourceFirestoreDatabaseCreate(d, config)
}

func TestUnitFirestoreDatabaseCreate_retries403WhilePermissionsPropagate(t *testing.T) {
	srv, reads := newFirestoreDatabaseTestServer(t, 2, "The caller does not have permission")
	d, err := testFirestoreDatabaseCreate(t, srv)
	if err != nil {
		t.Fatalf("create failed: %s", err)
	}
	if got, want := d.Id(), "projects/my-project/databases/my-db"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}
	if got := reads.Load(); got != 4 {
		t.Errorf("database was read %d times, want 4 (2 denied, 1 wait, 1 final read)", got)
	}
}

func TestUnitFirestoreDatabaseCreate_otherPermissionErrorFails(t *testing.T) {
	srv, reads := newFirestoreDatabaseTestServer(t, 1, "Permission 'datastore.databases.get' denied")
	if _, err := testFirestoreDatabaseCreate(t, srv); err == nil {
		t.Fatal("create succeeded, want the 403 to fail it")
	}
	if got := reads.Load(); got != 1 {
		t.Errorf("database was read %d times, want 1 (no retry)", got)
	}
}
