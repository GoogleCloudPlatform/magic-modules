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

// TestDataSourceMonitoringGroupsRead checks paging and the fields of each group against a fake API.
func TestDataSourceMonitoringGroupsRead(t *testing.T) {
	t.Parallel()

	// The API returns the list under the singular key group, and the second group is a subgroup of the first.
	const page1JSON = `{
		"nextPageToken": "page-2",
		"group": [{
			"name": "projects/test-project/groups/1111",
			"displayName": "europe",
			"parentName": "",
			"filter": "resource.metadata.region=\"europe-west2\"",
			"isCluster": false
		}, {
			"name": "projects/test-project/groups/2222",
			"displayName": "europe databases",
			"parentName": "projects/test-project/groups/1111",
			"filter": "resource.metadata.name=starts_with(\"db-\")"
		}]
	}`
	const page2JSON = `{
		"group": [{
			"name": "projects/test-project/groups/3333",
			"displayName": "web cluster",
			"filter": "resource.metadata.name=starts_with(\"web-\")",
			"isCluster": true
		}]
	}`

	var mu sync.Mutex
	var pageTokens []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v3/projects/test-project/groups":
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
		case "/v3/projects/empty-project/groups":
			if got, want := r.Header.Get("X-Goog-User-Project"), "empty-project"; got != want {
				t.Errorf("quota project header = %q, want the project %q when no billing project is set", got, want)
			}
			_, _ = w.Write([]byte(`{}`))
		case "/v3/projects/bad-project/groups":
			_, _ = w.Write([]byte(`{"group": ["not-an-object"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ds := DataSourceMonitoringGroups()
	cfg := &transport_tpg.Config{
		Context:             context.Background(),
		Client:              server.Client(),
		Project:             "test-project",
		BillingProject:      "billing-project",
		UserProjectOverride: true,
		CustomEndpoints:     map[string]string{Product.CustomEndpointField: server.URL + "/"},
	}

	// These fields of the resource are not part of a group: project repeats the argument, and deletion_policy is a setting the API never returns.
	groupSchema := ds.Schema["groups"].Elem.(*schema.Resource).Schema
	for _, field := range []string{"project", "deletion_policy"} {
		if _, ok := groupSchema[field]; ok {
			t.Errorf("the schema of a group has the field %q, want it left out", field)
		}
	}

	d := schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{})
	if err := ds.Read(d, cfg); err != nil {
		t.Fatalf("Read returned an error: %s", err)
	}

	if got, want := d.Id(), "projects/test-project/groups"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}
	if got, want := d.Get("project"), "test-project"; got != want {
		t.Errorf("project = %q, want %q", got, want)
	}

	// Only the attributes the fake API sets are compared, in the flat form of the state, so a field added to Group.yaml needs no change here.
	want := map[string]string{
		"groups.#":              "3",
		"groups.0.id":           "projects/test-project/groups/1111",
		"groups.0.name":         "projects/test-project/groups/1111",
		"groups.0.display_name": "europe",
		"groups.0.parent_name":  "",
		"groups.0.filter":       `resource.metadata.region="europe-west2"`,
		"groups.0.is_cluster":   "false",

		"groups.1.id":           "projects/test-project/groups/2222",
		"groups.1.name":         "projects/test-project/groups/2222",
		"groups.1.display_name": "europe databases",
		"groups.1.parent_name":  "projects/test-project/groups/1111",
		"groups.1.filter":       `resource.metadata.name=starts_with("db-")`,
		"groups.1.is_cluster":   "false",

		"groups.2.id":           "projects/test-project/groups/3333",
		"groups.2.name":         "projects/test-project/groups/3333",
		"groups.2.display_name": "web cluster",
		"groups.2.parent_name":  "",
		"groups.2.filter":       `resource.metadata.name=starts_with("web-")`,
		"groups.2.is_cluster":   "true",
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
		t.Fatalf("Read of a project with no groups returned an error: %s", err)
	}
	if got := d.Get("groups").([]interface{}); len(got) != 0 {
		t.Errorf("empty project returned %#v, want no groups", got)
	}
	if got, want := d.Get("project"), "empty-project"; got != want {
		t.Errorf("project = %q, want the project argument %q", got, want)
	}
	if got, want := d.Id(), "projects/empty-project/groups"; got != want {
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
