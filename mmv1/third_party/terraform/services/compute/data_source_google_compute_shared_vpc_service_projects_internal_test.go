package compute

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// TestDataSourceGoogleComputeSharedVpcServiceProjectsRead checks paging and the fields of each attached project against a fake API.
func TestDataSourceGoogleComputeSharedVpcServiceProjectsRead(t *testing.T) {
	t.Parallel()

	const page1JSON = `{
		"kind": "compute#projectsGetXpnResources",
		"nextPageToken": "page-2",
		"resources": [
			{"id": "service-project-a", "type": "PROJECT"},
			{"id": "service-project-b", "type": "PROJECT"}
		]
	}`
	// The second page is empty and still names a next page, which must be followed.
	const page2JSON = `{
		"kind": "compute#projectsGetXpnResources",
		"nextPageToken": "page-3"
	}`
	// The second type is the other value the API defines, to show that type is passed on as it comes.
	const page3JSON = `{
		"kind": "compute#projectsGetXpnResources",
		"resources": [{"id": "service-project-c", "type": "XPN_RESOURCE_TYPE_UNSPECIFIED"}]
	}`

	var mu sync.Mutex
	var pageTokens []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/compute/v1/projects/host-project/getXpnResources":
			if got, want := r.Header.Get("X-Goog-User-Project"), "billing-project"; got != want {
				t.Errorf("quota project header = %q, want the billing project %q", got, want)
			}
			pageToken := r.URL.Query().Get("pageToken")
			mu.Lock()
			pageTokens = append(pageTokens, pageToken)
			requests := len(pageTokens)
			mu.Unlock()
			switch {
			// A second request for the first page means paging is broken, and the read would never end.
			case pageToken == "" && requests > 1:
				http.Error(w, "first page requested twice", http.StatusBadRequest)
			case pageToken == "":
				_, _ = w.Write([]byte(page1JSON))
			case pageToken == "page-2":
				_, _ = w.Write([]byte(page2JSON))
			case pageToken == "page-3":
				_, _ = w.Write([]byte(page3JSON))
			default:
				http.Error(w, "unexpected page token", http.StatusBadRequest)
			}
		case "/compute/v1/projects/empty-host/getXpnResources":
			if got, want := r.Header.Get("X-Goog-User-Project"), "empty-host"; got != want {
				t.Errorf("quota project header = %q, want the host project %q when no billing project is set", got, want)
			}
			_, _ = w.Write([]byte(`{"kind": "compute#projectsGetXpnResources"}`))
		case "/compute/v1/projects/bad-host/getXpnResources":
			_, _ = w.Write([]byte(`{"resources": ["not-an-object"]}`))
		case "/compute/v1/projects/odd-host/getXpnResources":
			_, _ = w.Write([]byte(`{"resources": {"id": "service-project-a", "type": "PROJECT"}}`))
		// This is projects.get, which a host project holding an unescaped "?" would reach.
		case "/compute/v1/projects/host-project":
			_, _ = w.Write([]byte(`{"kind": "compute#project", "name": "host-project"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ds := DataSourceGoogleComputeSharedVpcServiceProjects()
	// The provider project is set to a project the fake API does not know: only host_project selects the project.
	cfg := &transport_tpg.Config{
		Context:             context.Background(),
		Client:              server.Client(),
		Project:             "provider-project",
		BillingProject:      "billing-project",
		UserProjectOverride: true,
		CustomEndpoints:     map[string]string{Product.CustomEndpointField: server.URL + "/compute/v1/"},
	}

	d := schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"host_project": "host-project"})
	if err := ds.Read(d, cfg); err != nil {
		t.Fatalf("Read returned an error: %s", err)
	}

	if got, want := d.Id(), "projects/host-project/getXpnResources"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}

	want := map[string]string{
		"service_projects.#":      "3",
		"service_projects.0.id":   "service-project-a",
		"service_projects.0.type": "PROJECT",
		"service_projects.1.id":   "service-project-b",
		"service_projects.1.type": "PROJECT",
		"service_projects.2.id":   "service-project-c",
		"service_projects.2.type": "XPN_RESOURCE_TYPE_UNSPECIFIED",
	}
	attributes := d.State().Attributes
	for key, wantValue := range want {
		if got, ok := attributes[key]; !ok || got != wantValue {
			t.Errorf("%s = %q (present: %t), want %q", key, got, ok, wantValue)
		}
	}

	mu.Lock()
	gotTokens := pageTokens
	mu.Unlock()
	if !reflect.DeepEqual(gotTokens, []string{"", "page-2", "page-3"}) {
		t.Errorf("list requests sent page tokens %q, want the first page, then page-2 and page-3", gotTokens)
	}

	// Without a billing project, the host project is the quota project.
	cfgNoBilling := &transport_tpg.Config{
		Context:             context.Background(),
		Client:              server.Client(),
		Project:             "provider-project",
		UserProjectOverride: true,
		CustomEndpoints:     map[string]string{Product.CustomEndpointField: server.URL + "/compute/v1/"},
	}
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"host_project": "empty-host"})
	if err := ds.Read(d, cfgNoBilling); err != nil {
		t.Fatalf("Read of a host project with no service projects returned an error: %s", err)
	}
	if got := d.Get("service_projects").([]interface{}); len(got) != 0 {
		t.Errorf("host project with no service projects returned %#v, want none", got)
	}
	if got, want := d.Id(), "projects/empty-host/getXpnResources"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"host_project": "bad-host"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read accepted a list item that is not an object, want an error")
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"host_project": "odd-host"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read accepted resources that are not a list, want an error")
	}

	// Unescaped, this value would read the project itself and report no service projects.
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"host_project": "host-project?x="})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read of a host project that is not a valid ID returned no error")
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"host_project": "missing-host"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read of a host project the API does not know returned no error")
	}
}
