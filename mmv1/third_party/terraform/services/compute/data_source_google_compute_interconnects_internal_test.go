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

// TestDataSourceGoogleComputeInterconnectsRead checks paging and the fields of each interconnect against a fake API.
func TestDataSourceGoogleComputeInterconnectsRead(t *testing.T) {
	t.Parallel()

	// The first interconnect sets the fields a provisioned Dedicated Interconnect has, and the second is a bare Partner one with no labels.
	const page1JSON = `{
		"kind": "compute#interconnectList",
		"nextPageToken": "page-2",
		"items": [{
			"kind": "compute#interconnect",
			"id": "1111111111111111111",
			"name": "dedicated-a",
			"description": "primary link to the datacenter",
			"creationTimestamp": "2026-11-10T00:00:00.000-08:00",
			"selfLink": "https://www.googleapis.com/compute/v1/projects/test-project/global/interconnects/dedicated-a",
			"location": "https://www.googleapis.com/compute/v1/projects/test-project/global/interconnectLocations/iad-zone1-1",
			"linkType": "LINK_TYPE_ETHERNET_10G_LR",
			"requestedLinkCount": 2,
			"provisionedLinkCount": 2,
			"interconnectType": "DEDICATED",
			"adminEnabled": true,
			"nocContactEmail": "noc@example.com",
			"customerName": "example customer",
			"operationalStatus": "OS_ACTIVE",
			"state": "ACTIVE",
			"googleReferenceId": "ref-1111",
			"labels": {"env": "test", "team": "network"},
			"labelFingerprint": "42WmSpB8rSM=",
			"circuitInfos": [{"googleCircuitId": "circuit-1", "googleDemarcId": "demarc-1", "customerDemarcId": "customer-1"}],
			"interconnectAttachments": ["https://www.googleapis.com/compute/v1/projects/test-project/regions/us-east4/interconnectAttachments/attachment-a"],
			"interconnectGroups": ["https://www.googleapis.com/compute/v1/projects/test-project/global/interconnectGroups/group-a", "https://www.googleapis.com/compute/v1/projects/test-project/global/interconnectGroups/group-b"],
			"macsecEnabled": false
		}, {
			"kind": "compute#interconnect",
			"id": "2222222222222222222",
			"name": "partner-b",
			"location": "https://www.googleapis.com/compute/v1/projects/test-project/global/interconnectLocations/ord-zone1-7",
			"interconnectType": "PARTNER",
			"adminEnabled": false,
			"state": "UNPROVISIONED"
		}]
	}`
	const page2JSON = `{
		"kind": "compute#interconnectList",
		"items": [{
			"kind": "compute#interconnect",
			"id": "3333333333333333333",
			"name": "dedicated-c",
			"location": "https://www.googleapis.com/compute/v1/projects/test-project/global/interconnectLocations/iad-zone2-1",
			"linkType": "LINK_TYPE_ETHERNET_100G_LR",
			"requestedLinkCount": 1,
			"interconnectType": "DEDICATED",
			"adminEnabled": true,
			"state": "ACTIVE",
			"labels": {"env": "prod"},
			"macsecEnabled": true,
			"macsec": {"failOpen": true, "preSharedKeys": [{"name": "key-1", "startTime": "2026-11-01T00:00:00Z"}]}
		}]
	}`

	var mu sync.Mutex
	var pageTokens []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/compute/v1/projects/test-project/global/interconnects":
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
		case "/compute/v1/projects/empty-project/global/interconnects":
			if got, want := r.Header.Get("X-Goog-User-Project"), "empty-project"; got != want {
				t.Errorf("quota project header = %q, want the project %q when no billing project is set", got, want)
			}
			_, _ = w.Write([]byte(`{"kind": "compute#interconnectList"}`))
		case "/compute/v1/projects/bad-project/global/interconnects":
			_, _ = w.Write([]byte(`{"items": ["not-an-object"]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	ds := DataSourceGoogleComputeInterconnects()
	cfg := &transport_tpg.Config{
		Context:             context.Background(),
		Client:              server.Client(),
		Project:             "test-project",
		BillingProject:      "billing-project",
		UserProjectOverride: true,
		CustomEndpoints:     map[string]string{Product.CustomEndpointField: server.URL + "/compute/v1/"},
	}

	// These fields of the resource are not part of an interconnect: project repeats the argument, and the API returns neither deletion_policy nor params.
	interconnectSchema := ds.Schema["interconnects"].Elem.(*schema.Resource).Schema
	for _, field := range []string{"project", "deletion_policy", "params"} {
		if _, ok := interconnectSchema[field]; ok {
			t.Errorf("the schema of an interconnect has the field %q, want it left out", field)
		}
	}

	d := schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{})
	if err := ds.Read(d, cfg); err != nil {
		t.Fatalf("Read returned an error: %s", err)
	}

	if got, want := d.Id(), "projects/test-project/global/interconnects"; got != want {
		t.Errorf("id = %q, want %q", got, want)
	}
	if got, want := d.Get("project"), "test-project"; got != want {
		t.Errorf("project = %q, want %q", got, want)
	}

	// Only the attributes the fake API sets are compared, in the flat form of the state, so a field added to Interconnect.yaml needs no change here.
	want := map[string]string{
		"interconnects.#":                                    "3",
		"interconnects.0.id":                                 "projects/test-project/global/interconnects/dedicated-a",
		"interconnects.0.name":                               "dedicated-a",
		"interconnects.0.description":                        "primary link to the datacenter",
		"interconnects.0.creation_timestamp":                 "2026-11-10T00:00:00.000-08:00",
		"interconnects.0.location":                           "https://www.googleapis.com/compute/v1/projects/test-project/global/interconnectLocations/iad-zone1-1",
		"interconnects.0.link_type":                          "LINK_TYPE_ETHERNET_10G_LR",
		"interconnects.0.requested_link_count":               "2",
		"interconnects.0.provisioned_link_count":             "2",
		"interconnects.0.interconnect_type":                  "DEDICATED",
		"interconnects.0.admin_enabled":                      "true",
		"interconnects.0.noc_contact_email":                  "noc@example.com",
		"interconnects.0.customer_name":                      "example customer",
		"interconnects.0.operational_status":                 "OS_ACTIVE",
		"interconnects.0.state":                              "ACTIVE",
		"interconnects.0.google_reference_id":                "ref-1111",
		"interconnects.0.label_fingerprint":                  "42WmSpB8rSM=",
		"interconnects.0.labels.%":                           "2",
		"interconnects.0.labels.env":                         "test",
		"interconnects.0.labels.team":                        "network",
		"interconnects.0.terraform_labels.%":                 "2",
		"interconnects.0.terraform_labels.team":              "network",
		"interconnects.0.effective_labels.%":                 "2",
		"interconnects.0.effective_labels.team":              "network",
		"interconnects.0.interconnect_groups.#":              "2",
		"interconnects.0.circuit_infos.#":                    "1",
		"interconnects.0.circuit_infos.0.google_circuit_id":  "circuit-1",
		"interconnects.0.circuit_infos.0.google_demarc_id":   "demarc-1",
		"interconnects.0.circuit_infos.0.customer_demarc_id": "customer-1",
		"interconnects.0.interconnect_attachments.#":         "1",
		"interconnects.0.interconnect_attachments.0":         "https://www.googleapis.com/compute/v1/projects/test-project/regions/us-east4/interconnectAttachments/attachment-a",
		"interconnects.0.macsec_enabled":                     "false",
		"interconnects.0.macsec.#":                           "0",

		"interconnects.1.id":                 "projects/test-project/global/interconnects/partner-b",
		"interconnects.1.name":               "partner-b",
		"interconnects.1.location":           "https://www.googleapis.com/compute/v1/projects/test-project/global/interconnectLocations/ord-zone1-7",
		"interconnects.1.interconnect_type":  "PARTNER",
		"interconnects.1.admin_enabled":      "false",
		"interconnects.1.state":              "UNPROVISIONED",
		"interconnects.1.labels.%":           "0",
		"interconnects.1.terraform_labels.%": "0",
		"interconnects.1.effective_labels.%": "0",

		"interconnects.2.id":                              "projects/test-project/global/interconnects/dedicated-c",
		"interconnects.2.name":                            "dedicated-c",
		"interconnects.2.link_type":                       "LINK_TYPE_ETHERNET_100G_LR",
		"interconnects.2.requested_link_count":            "1",
		"interconnects.2.labels.%":                        "1",
		"interconnects.2.labels.env":                      "prod",
		"interconnects.2.terraform_labels.env":            "prod",
		"interconnects.2.effective_labels.env":            "prod",
		"interconnects.2.macsec_enabled":                  "true",
		"interconnects.2.macsec.#":                        "1",
		"interconnects.2.macsec.0.fail_open":              "true",
		"interconnects.2.macsec.0.pre_shared_keys.#":      "1",
		"interconnects.2.macsec.0.pre_shared_keys.0.name": "key-1",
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
		CustomEndpoints:     map[string]string{Product.CustomEndpointField: server.URL + "/compute/v1/"},
	}
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{"project": "empty-project"})
	if err := ds.Read(d, cfgNoBilling); err != nil {
		t.Fatalf("Read of a project with no interconnects returned an error: %s", err)
	}
	if got := d.Get("interconnects").([]interface{}); len(got) != 0 {
		t.Errorf("empty project returned %#v, want no interconnects", got)
	}
	if got, want := d.Get("project"), "empty-project"; got != want {
		t.Errorf("project = %q, want the project argument %q", got, want)
	}
	if got, want := d.Id(), "projects/empty-project/global/interconnects"; got != want {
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
		CustomEndpoints: map[string]string{Product.CustomEndpointField: server.URL + "/compute/v1/"},
	}
	d = schema.TestResourceDataRaw(t, ds.Schema, map[string]interface{}{})
	if err := ds.Read(d, cfgNoProject); err == nil {
		t.Errorf("Read with no project argument and no provider project returned no error")
	}
}
