package monitoring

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

// TestDataSourceMonitoringDashboardsRead checks paging and the fields of each dashboard against a fake API.
func TestDataSourceMonitoringDashboardsRead(t *testing.T) {
	t.Parallel()

	// The API names a dashboard with the project number, and returns the whole dashboard, of which only the name and the display name are kept.
	const page1JSON = `{
		"nextPageToken": "page-2",
		"dashboards": [{
			"name": "projects/123456789/dashboards/1111aaaa-0000-0000-0000-000000000001",
			"displayName": "service overview",
			"etag": "etag-1",
			"gridLayout": {"widgets": [{"blank": {}}]}
		}, {
			"name": "projects/123456789/dashboards/2222bbbb-0000-0000-0000-000000000002",
			"displayName": "database latency",
			"etag": "etag-2",
			"labels": {"team": "data"},
			"mosaicLayout": {"columns": 12, "tiles": [{"width": 6, "height": 4, "widget": {"title": "p99", "text": {"content": "latency"}}}]}
		}]
	}`
	const page2JSON = `{
		"dashboards": [{
			"name": "projects/123456789/dashboards/3333cccc-0000-0000-0000-000000000003",
			"displayName": "service overview",
			"etag": "etag-3",
			"rowLayout": {"rows": [{"weight": "1", "widgets": [{"blank": {}}]}]}
		}]
	}`

	var mu sync.Mutex
	var pageTokens []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/projects/test-project/dashboards":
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
			default:
				http.Error(w, "unexpected page token", http.StatusBadRequest)
			}
		case "/v1/projects/empty-project/dashboards":
			if got, want := r.Header.Get("X-Goog-User-Project"), "empty-project"; got != want {
				t.Errorf("quota project header = %q, want the project %q when no billing project is set", got, want)
			}
			_, _ = w.Write([]byte(`{}`))
		case "/v1/projects/bad-project/dashboards":
			_, _ = w.Write([]byte(`{"dashboards": ["not-an-object"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ds := DataSourceMonitoringDashboards()
	cfg := &transport_tpg.Config{
		Context:             context.Background(),
		Client:              server.Client(),
		Project:             "test-project",
		BillingProject:      "billing-project",
		UserProjectOverride: true,
		CustomEndpoints:     map[string]string{Product.CustomEndpointField: server.URL + "/"},
	}

	d := schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{})
	if err := ds.Read(d, cfg); err != nil {
		t.Fatalf("Read returned an error: %s", err)
	}

	if got, want := d.Id(), "projects/test-project/dashboards"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}
	if got, want := d.Get("project"), "test-project"; got != want {
		t.Errorf("project = %q, want %q", got, want)
	}

	// The first and the last dashboard share a display name, which the API allows, and both must be listed.
	want := map[string]string{
		"dashboards.#":              "3",
		"dashboards.0.id":           "projects/123456789/dashboards/1111aaaa-0000-0000-0000-000000000001",
		"dashboards.0.name":         "projects/123456789/dashboards/1111aaaa-0000-0000-0000-000000000001",
		"dashboards.0.display_name": "service overview",

		"dashboards.1.id":           "projects/123456789/dashboards/2222bbbb-0000-0000-0000-000000000002",
		"dashboards.1.name":         "projects/123456789/dashboards/2222bbbb-0000-0000-0000-000000000002",
		"dashboards.1.display_name": "database latency",

		"dashboards.2.id":           "projects/123456789/dashboards/3333cccc-0000-0000-0000-000000000003",
		"dashboards.2.name":         "projects/123456789/dashboards/3333cccc-0000-0000-0000-000000000003",
		"dashboards.2.display_name": "service overview",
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
	if !reflect.DeepEqual(gotTokens, []string{"", "page-2"}) {
		t.Errorf("list requests sent page tokens %q, want the first page and then page-2", gotTokens)
	}

	// Without a billing project, the project being read is the quota project.
	cfgNoBilling := &transport_tpg.Config{
		Context:             context.Background(),
		Client:              server.Client(),
		Project:             "test-project",
		UserProjectOverride: true,
		CustomEndpoints:     map[string]string{Product.CustomEndpointField: server.URL + "/"},
	}
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "empty-project"})
	if err := ds.Read(d, cfgNoBilling); err != nil {
		t.Fatalf("Read of a project with no dashboards returned an error: %s", err)
	}
	if got := d.Get("dashboards").([]interface{}); len(got) != 0 {
		t.Errorf("empty project returned %#v, want no dashboards", got)
	}
	if got, want := d.Get("project"), "empty-project"; got != want {
		t.Errorf("project = %q, want the project argument %q", got, want)
	}
	if got, want := d.Id(), "projects/empty-project/dashboards"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "bad-project"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read accepted a list item that is not an object, want an error")
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "missing-project"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read of a project the API does not know returned no error")
	}

	cfgNoProject := &transport_tpg.Config{
		Context:         context.Background(),
		Client:          server.Client(),
		CustomEndpoints: map[string]string{Product.CustomEndpointField: server.URL + "/"},
	}
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{})
	if err := ds.Read(d, cfgNoProject); err == nil {
		t.Errorf("Read with no project argument and no provider project returned no error")
	}
}
