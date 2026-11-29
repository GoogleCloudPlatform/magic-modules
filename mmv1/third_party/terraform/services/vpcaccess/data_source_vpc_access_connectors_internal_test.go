package vpcaccess

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

// TestDataSourceVPCAccessConnectorsRead checks the list of one region and of every region against a fake API.
func TestDataSourceVPCAccessConnectorsRead(t *testing.T) {
	t.Parallel()

	// The API reports the regions out of order and over two pages.
	const locationsPage1JSON = `{
		"nextPageToken": "locations-2",
		"locations": [
			{"name": "projects/test-project/locations/us-central1", "locationId": "us-central1"},
			{"name": "projects/test-project/locations/europe-west1", "locationId": "europe-west1"}
		]
	}`
	const locationsPage2JSON = `{
		"locations": [{"name": "projects/test-project/locations/asia-east1", "locationId": "asia-east1"}]
	}`
	const usCentral1Page1JSON = `{
		"nextPageToken": "page-2",
		"connectors": [{
			"name": "projects/test-project/locations/us-central1/connectors/connector-a",
			"network": "default",
			"ipCidrRange": "10.8.0.0/28",
			"state": "READY",
			"machineType": "e2-micro",
			"minThroughput": 200,
			"maxThroughput": 300,
			"minInstances": 2,
			"maxInstances": 3,
			"connectedProjects": ["test-project", "service-project"]
		}]
	}`
	const usCentral1Page2JSON = `{
		"connectors": [{
			"name": "projects/test-project/locations/us-central1/connectors/connector-b",
			"state": "READY",
			"machineType": "e2-standard-4",
			"minInstances": 2,
			"maxInstances": 10,
			"subnet": {"name": "connector-subnet", "projectId": "host-project"}
		}]
	}`
	// This name carries a project number and this network a full path, to show which values are kept as the API sends them.
	const asiaEast1JSON = `{
		"connectors": [{
			"name": "projects/123456789/locations/asia-east1/connectors/connector-c",
			"network": "projects/host-project/global/networks/shared-vpc",
			"ipCidrRange": "10.9.0.0/28",
			"state": "CREATING",
			"machineType": "f1-micro"
		}]
	}`

	var mu sync.Mutex
	var requests []string
	// takeRequests returns the requests the fake API has seen since the last call, as "path pageToken".
	takeRequests := func() []string {
		mu.Lock()
		defer mu.Unlock()
		taken := requests
		requests = nil
		return taken
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		path := strings.TrimPrefix(r.URL.Path, "/v1/projects/")
		pageToken := r.URL.Query().Get("pageToken")
		mu.Lock()
		requests = append(requests, path+" "+pageToken)
		mu.Unlock()

		// Without a billing project, the project being read is the quota project.
		wantQuotaProject := "billing-project"
		if strings.HasPrefix(path, "empty-project/") {
			wantQuotaProject = "empty-project"
		}
		if got := r.Header.Get("X-Goog-User-Project"); got != wantQuotaProject {
			t.Errorf("quota project header of %s = %q, want %q", path, got, wantQuotaProject)
		}

		switch path + " " + pageToken {
		case "test-project/locations ":
			_, _ = w.Write([]byte(locationsPage1JSON))
		case "test-project/locations locations-2":
			_, _ = w.Write([]byte(locationsPage2JSON))
		case "test-project/locations/us-central1/connectors ":
			_, _ = w.Write([]byte(usCentral1Page1JSON))
		case "test-project/locations/us-central1/connectors page-2":
			_, _ = w.Write([]byte(usCentral1Page2JSON))
		case "test-project/locations/europe-west1/connectors ":
			_, _ = w.Write([]byte(`{}`))
		case "test-project/locations/asia-east1/connectors ":
			_, _ = w.Write([]byte(asiaEast1JSON))
		case "empty-project/locations ":
			_, _ = w.Write([]byte(`{"locations": [{"locationId": "us-central1"}]}`))
		case "empty-project/locations/us-central1/connectors ":
			_, _ = w.Write([]byte(`{}`))
		case "denied-project/locations ":
			_, _ = w.Write([]byte(`{"locations": [{"locationId": "us-central1"}, {"locationId": "europe-west1"}]}`))
		case "denied-project/locations/europe-west1/connectors ":
			_, _ = w.Write([]byte(`{"connectors": [{"name": "projects/denied-project/locations/europe-west1/connectors/connector-d"}]}`))
		case "denied-project/locations/us-central1/connectors ":
			http.Error(w, `{"error": {"code": 403, "message": "permission denied", "status": "PERMISSION_DENIED"}}`, http.StatusForbidden)
		case "bad-project/locations/us-central1/connectors ":
			_, _ = w.Write([]byte(`{"connectors": ["not-an-object"]}`))
		case "bad-project/locations/europe-west1/connectors ":
			_, _ = w.Write([]byte(`{"connectors": [{"network": "default"}]}`))
		case "no-locations-project/locations ":
			_, _ = w.Write([]byte(`{}`))
		case "unnamed-project/locations ":
			_, _ = w.Write([]byte(`{"locations": [{"name": "projects/unnamed-project/locations/us-central1"}]}`))
		// A location with no locationId gives an empty region, which must be refused before this path is asked for.
		case "unnamed-project/locations//connectors ":
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ds := DataSourceVPCAccessConnectors()
	// The provider region is set to a region the fake API does not know: the data source must not use it.
	cfg := &transport_tpg.Config{
		Context:             context.Background(),
		Client:              server.Client(),
		Project:             "test-project",
		Region:              "provider-region",
		BillingProject:      "billing-project",
		UserProjectOverride: true,
		CustomEndpoints:     map[string]string{Product.CustomEndpointField: server.URL + "/v1/"},
	}

	// These fields of the resource are not part of a connector: project repeats the argument, and deletion_policy is a setting the API never returns.
	connectorSchema := ds.Schema["connectors"].Elem.(*schema.Resource).Schema
	for _, field := range []string{"project", "deletion_policy"} {
		if _, ok := connectorSchema[field]; ok {
			t.Errorf("the schema of a connector has the field %q, want it left out", field)
		}
	}

	// With no region argument, every region the API reports is listed.
	d := schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{})
	if err := ds.Read(d, cfg); err != nil {
		t.Fatalf("Read of every region returned an error: %s", err)
	}

	if got, want := d.Id(), "projects/test-project/locations/-/connectors"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}
	if got, want := d.Get("project"), "test-project"; got != want {
		t.Errorf("project = %q, want %q", got, want)
	}
	if got := d.Get("region"); got != "" {
		t.Errorf("region = %q, want it left empty when every region is listed", got)
	}

	// Only the attributes the fake API sets are compared, in the flat form of the state, so a field added to Connector.yaml needs no change here.
	want := map[string]string{
		"connectors.#": "3",

		"connectors.0.id":            "projects/test-project/locations/asia-east1/connectors/connector-c",
		"connectors.0.name":          "connector-c",
		"connectors.0.region":        "asia-east1",
		"connectors.0.self_link":     "projects/123456789/locations/asia-east1/connectors/connector-c",
		"connectors.0.network":       "shared-vpc",
		"connectors.0.ip_cidr_range": "10.9.0.0/28",
		"connectors.0.state":         "CREATING",
		"connectors.0.machine_type":  "f1-micro",

		"connectors.1.id":                   "projects/test-project/locations/us-central1/connectors/connector-a",
		"connectors.1.name":                 "connector-a",
		"connectors.1.region":               "us-central1",
		"connectors.1.self_link":            "projects/test-project/locations/us-central1/connectors/connector-a",
		"connectors.1.network":              "default",
		"connectors.1.ip_cidr_range":        "10.8.0.0/28",
		"connectors.1.state":                "READY",
		"connectors.1.machine_type":         "e2-micro",
		"connectors.1.min_throughput":       "200",
		"connectors.1.max_throughput":       "300",
		"connectors.1.min_instances":        "2",
		"connectors.1.max_instances":        "3",
		"connectors.1.connected_projects.#": "2",
		"connectors.1.connected_projects.0": "test-project",
		"connectors.1.connected_projects.1": "service-project",

		"connectors.2.id":                  "projects/test-project/locations/us-central1/connectors/connector-b",
		"connectors.2.name":                "connector-b",
		"connectors.2.region":              "us-central1",
		"connectors.2.self_link":           "projects/test-project/locations/us-central1/connectors/connector-b",
		"connectors.2.machine_type":        "e2-standard-4",
		"connectors.2.min_instances":       "2",
		"connectors.2.max_instances":       "10",
		"connectors.2.subnet.#":            "1",
		"connectors.2.subnet.0.name":       "connector-subnet",
		"connectors.2.subnet.0.project_id": "host-project",
	}
	attributes := d.State().Attributes
	for key, wantValue := range want {
		if got, ok := attributes[key]; !ok || got != wantValue {
			t.Errorf("%s = %q (present: %t), want %q", key, got, ok, wantValue)
		}
	}

	// The regions are read first, over both pages, and then each region in sorted order.
	wantRequests := []string{
		"test-project/locations ",
		"test-project/locations locations-2",
		"test-project/locations/asia-east1/connectors ",
		"test-project/locations/europe-west1/connectors ",
		"test-project/locations/us-central1/connectors ",
		"test-project/locations/us-central1/connectors page-2",
	}
	if got := takeRequests(); !reflect.DeepEqual(got, wantRequests) {
		t.Errorf("requests for every region = %q, want %q", got, wantRequests)
	}

	// With a region argument, only that region is listed, and the regions are not read.
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"region": "us-central1"})
	if err := ds.Read(d, cfg); err != nil {
		t.Fatalf("Read of one region returned an error: %s", err)
	}
	if got, want := d.Id(), "projects/test-project/locations/us-central1/connectors"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}
	wantOneRegion := map[string]string{
		"region":              "us-central1",
		"connectors.#":        "2",
		"connectors.0.name":   "connector-a",
		"connectors.0.region": "us-central1",
		"connectors.1.name":   "connector-b",
	}
	attributes = d.State().Attributes
	for key, wantValue := range wantOneRegion {
		if got, ok := attributes[key]; !ok || got != wantValue {
			t.Errorf("one region: %s = %q (present: %t), want %q", key, got, ok, wantValue)
		}
	}
	wantRequests = []string{
		"test-project/locations/us-central1/connectors ",
		"test-project/locations/us-central1/connectors page-2",
	}
	if got := takeRequests(); !reflect.DeepEqual(got, wantRequests) {
		t.Errorf("requests for one region = %q, want %q", got, wantRequests)
	}

	// The region can be given as a self link, as in the google_vpc_access_connector resource.
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"region": "https://www.googleapis.com/compute/v1/projects/test-project/regions/asia-east1"})
	if err := ds.Read(d, cfg); err != nil {
		t.Fatalf("Read of a region given as a self link returned an error: %s", err)
	}
	if got, want := d.Id(), "projects/test-project/locations/asia-east1/connectors"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}
	if got, want := d.State().Attributes["connectors.0.region"], "asia-east1"; got != want {
		t.Errorf("region of the connector = %q, want the name %q", got, want)
	}
	takeRequests()

	cfgNoBilling := &transport_tpg.Config{
		Context:             context.Background(),
		Client:              server.Client(),
		Project:             "test-project",
		UserProjectOverride: true,
		CustomEndpoints:     map[string]string{Product.CustomEndpointField: server.URL + "/v1/"},
	}
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "empty-project"})
	if err := ds.Read(d, cfgNoBilling); err != nil {
		t.Fatalf("Read of a project with no connectors returned an error: %s", err)
	}
	if got := d.Get("connectors").([]interface{}); len(got) != 0 {
		t.Errorf("empty project returned %#v, want no connectors", got)
	}
	if got, want := d.Get("project"), "empty-project"; got != want {
		t.Errorf("project = %q, want the project argument %q", got, want)
	}
	if got, want := d.Id(), "projects/empty-project/locations/-/connectors"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}

	// A region that cannot be read must fail the read: otherwise it looks like a region with no connectors.
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "denied-project"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read returned no error although one region could not be listed")
	} else if !strings.Contains(err.Error(), "locations/us-central1/connectors") {
		t.Errorf("error = %q, want it to keep the request that failed, which names the region", err)
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "bad-project", "region": "us-central1"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read accepted a list item that is not an object, want an error")
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "bad-project", "region": "europe-west1"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read accepted a connector with no name, want an error")
	}

	// A region the API does not know answers 404, which must fail the read like any other error.
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"region": "unknown-region"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read of a region the API does not know returned no error")
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "no-locations-project"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read accepted an empty list of locations, want an error")
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "unnamed-project"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read accepted a location with no locationId, want an error")
	}

	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "missing-project"})
	if err := ds.Read(d, cfg); err == nil {
		t.Errorf("Read of a project the API does not know returned no error")
	}

	cfgNoProject := &transport_tpg.Config{
		Context:         context.Background(),
		Client:          server.Client(),
		CustomEndpoints: map[string]string{Product.CustomEndpointField: server.URL + "/v1/"},
	}
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{})
	if err := ds.Read(d, cfgNoProject); err == nil {
		t.Errorf("Read with no project argument and no provider project returned no error")
	}
}
