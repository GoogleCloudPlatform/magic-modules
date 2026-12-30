package compute

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestDataSourceGoogleComputeNetwork_selfLinkParsing(t *testing.T) {
	t.Parallel()

	const defaultProject = "default-project"

	tests := []struct {
		name        string
		raw         map[string]interface{}
		wantProject string
		wantName    string
		wantErr     string
	}{
		{
			name: "full self_link",
			raw: map[string]interface{}{
				"self_link": "https://www.googleapis.com/compute/v1/projects/my-project/global/networks/my-network",
			},
			wantProject: "my-project",
			wantName:    "my-network",
		},
		{
			name: "beta self_link",
			raw: map[string]interface{}{
				"self_link": "https://www.googleapis.com/compute/beta/projects/test-proj/global/networks/test-net",
			},
			wantProject: "test-proj",
			wantName:    "test-net",
		},
		{
			name: "partial self_link with project",
			raw: map[string]interface{}{
				"self_link": "projects/partial-proj/global/networks/partial-net",
			},
			wantProject: "partial-proj",
			wantName:    "partial-net",
		},
		{
			name: "self_link without project falls back to provider project",
			raw: map[string]interface{}{
				"self_link": "global/networks/fallback-net",
			},
			wantProject: defaultProject,
			wantName:    "fallback-net",
		},
		{
			name: "name with provider-default project",
			raw: map[string]interface{}{
				"name": "named-net",
			},
			wantProject: defaultProject,
			wantName:    "named-net",
		},
		{
			name: "name with explicit project",
			raw: map[string]interface{}{
				"name":    "named-net",
				"project": "explicit-proj",
			},
			wantProject: "explicit-proj",
			wantName:    "named-net",
		},
		{
			name: "invalid self_link with trailing slash",
			raw: map[string]interface{}{
				"self_link": "https://www.googleapis.com/compute/v1/projects/my-project/global/networks/",
			},
			wantErr: "invalid self_link",
		},
		{
			name:    "missing both name and self_link",
			raw:     map[string]interface{}{},
			wantErr: "must provide either `self_link` or `name`",
		},
	}

	ds := DataSourceGoogleComputeNetwork()

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var gotPath, gotApiVersion string
			var calls int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				gotPath = r.URL.Path
				gotApiVersion = r.Header.Get("X-Goog-Api-Version")
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]interface{}{
					"id":       "12345",
					"name":     tc.wantName,
					"selfLink": "https://www.googleapis.com/compute/v1/projects/" + tc.wantProject + "/global/networks/" + tc.wantName,
				})
			}))
			defer server.Close()

			cfg := &transport_tpg.Config{
				Context:      context.Background(),
				Client:       server.Client(),
				Project:      defaultProject,
				PollInterval: time.Millisecond,
				CustomEndpoints: map[string]string{
					"compute_custom_endpoint": server.URL + "/",
				},
			}

			d := schema.TestResourceDataRaw(t, ds.Schema, tc.raw)
			err := ds.Read(d, cfg)

			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("Read() = nil, want error containing %q", tc.wantErr)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Read() error = %q, want substring %q", err.Error(), tc.wantErr)
				}
				if calls != 0 {
					t.Errorf("expected 0 HTTP requests on input error, got %d", calls)
				}
				return
			}

			if err != nil {
				t.Fatalf("Read() unexpected error: %v", err)
			}
			wantID := "projects/" + tc.wantProject + "/global/networks/" + tc.wantName
			if gotPath != "/"+wantID {
				t.Errorf("HTTP GET path = %q, want %q", gotPath, "/"+wantID)
			}
			if gotApiVersion != computeDataSourceApiVersion {
				t.Errorf("X-Goog-Api-Version = %q, want %q", gotApiVersion, computeDataSourceApiVersion)
			}
			if calls != 1 {
				t.Errorf("HTTP call count = %d, want 1", calls)
			}
			if got := d.Id(); got != wantID {
				t.Errorf("d.Id() = %q, want %q", got, wantID)
			}
			if got := d.Get("project").(string); got != tc.wantProject {
				t.Errorf("d.Get(project) = %q, want %q", got, tc.wantProject)
			}
			if got := d.Get("name").(string); got != tc.wantName {
				t.Errorf("d.Get(name) = %q, want %q", got, tc.wantName)
			}
			if got := d.Get("network_id").(int); got != 12345 {
				t.Errorf("d.Get(network_id) = %d, want 12345", got)
			}
			if got := d.Get("numeric_id").(string); got != "12345" {
				t.Errorf("d.Get(numeric_id) = %q, want %q", got, "12345")
			}
		})
	}
}
