package vertexai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

type endpointDeployedModelRoundTripper func(*http.Request) (*http.Response, error)

func (f endpointDeployedModelRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func endpointDeployedModelTestData(t *testing.T) *schema.ResourceData {
	t.Helper()
	return schema.TestResourceDataRaw(t, ResourceVertexAIEndpointDeployedModel().Schema, map[string]interface{}{
		"endpoint":          "projects/test-project/locations/us-central1/endpoints/123",
		"deployed_model_id": "456",
		"model":             "projects/test-project/locations/us-central1/models/example",
		"dedicated_resources": []interface{}{map[string]interface{}{
			"machine_spec":      []interface{}{map[string]interface{}{"machine_type": "n1-standard-2"}},
			"min_replica_count": 1,
		}},
	})
}

func TestVertexAIEndpointDeployedModelCreateUsesEndpointRegion(t *testing.T) {
	for _, providerRegion := range []string{"", "europe-west1"} {
		t.Run("provider_region_"+providerRegion, func(t *testing.T) {
			d := endpointDeployedModelTestData(t)
			var hosts []string
			client := &http.Client{Transport: endpointDeployedModelRoundTripper(func(req *http.Request) (*http.Response, error) {
				hosts = append(hosts, req.URL.Host)
				body := `{}`
				if req.Method == http.MethodGet {
					body = `{"deployedModels":[{"id":"456","model":"projects/test-project/locations/us-central1/models/example","dedicatedResources":{"machineSpec":{"machineType":"n1-standard-2"},"minReplicaCount":1}}]}`
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(body)),
					Request:    req,
				}, nil
			})}
			config := &transport_tpg.Config{Project: "test-project", Region: providerRegion, Client: client}

			if err := resourceVertexAIEndpointDeployedModelCreate(d, config); err != nil {
				t.Fatalf("create failed: %v", err)
			}
			if got := d.Get("region").(string); got != "us-central1" {
				t.Errorf("region = %q, want us-central1", got)
			}
			if len(hosts) != 2 {
				t.Fatalf("got %d requests, want create and read", len(hosts))
			}
			for _, host := range hosts {
				if host != "us-central1-aiplatform.googleapis.com" {
					t.Errorf("request host = %q, want us-central1-aiplatform.googleapis.com", host)
				}
			}
		})
	}
}

func TestVertexAIEndpointDeployedModelRegionFromEndpoint(t *testing.T) {
	tests := []struct {
		endpoint string
		want     string
	}{
		{endpoint: "projects/test-project/locations/us-central1/endpoints/123", want: "us-central1"},
		{endpoint: "projects/example.com:test-project/locations/europe-west4/endpoints/123", want: "europe-west4"},
		{endpoint: "invalid-endpoint"},
		{endpoint: "projects/test-project/locations/us-central1/endpoints/123/extra"},
	}
	for _, tt := range tests {
		t.Run(tt.endpoint, func(t *testing.T) {
			d := endpointDeployedModelTestData(t)
			if err := d.Set("endpoint", tt.endpoint); err != nil {
				t.Fatal(err)
			}
			err := setVertexAIEndpointDeployedModelRegion(d)
			if tt.want == "" {
				if err == nil || !strings.Contains(err.Error(), "Cannot determine region from endpoint") {
					t.Fatalf("got error %v, want an endpoint region error", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := d.Get("region").(string); got != tt.want {
				t.Errorf("region = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestVertexAIEndpointDeployedModelEmptyMachineSpec(t *testing.T) {
	raw := map[string]interface{}{
		"endpoint":          "projects/test-project/locations/us-central1/endpoints/123",
		"deployed_model_id": "456",
		"model":             "projects/test-project/locations/us-central1/models/example",
		"dedicated_resources": []interface{}{map[string]interface{}{
			"machine_spec":      []interface{}{map[string]interface{}{}},
			"min_replica_count": 1,
		}},
	}
	r := ResourceVertexAIEndpointDeployedModel()
	d := schema.TestResourceDataRaw(t, r.Schema, raw)
	var body map[string]interface{}
	client := &http.Client{Transport: endpointDeployedModelRoundTripper(func(req *http.Request) (*http.Response, error) {
		response := `{"deployedModels":[{"id":"456","model":"projects/test-project/locations/us-central1/models/example","dedicatedResources":{"machineSpec":{"machineType":"n1-standard-2"},"minReplicaCount":1}}]}`
		if req.Method == http.MethodPost {
			if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
				t.Fatalf("decode request: %v", err)
			}
			response = `{}`
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response)), Request: req}, nil
	})}
	if err := resourceVertexAIEndpointDeployedModelCreate(d, &transport_tpg.Config{Client: client}); err != nil {
		t.Fatalf("create failed: %v", err)
	}
	want := map[string]interface{}{"machineSpec": map[string]interface{}{}, "minReplicaCount": float64(1)}
	if got := body["deployedModel"].(map[string]interface{})["dedicatedResources"]; !reflect.DeepEqual(got, want) {
		t.Errorf("dedicatedResources = %#v, want %#v", got, want)
	}
	const machineTypeKey = "dedicated_resources.0.machine_spec.0.machine_type"
	diff, err := schema.InternalMap(r.Schema).Diff(context.Background(), d.State(), terraform.NewResourceConfigRaw(raw), nil, nil, false)
	if err != nil {
		t.Fatalf("plan after refresh failed: %v", err)
	}
	if diff != nil && diff.Attributes[machineTypeKey] != nil {
		t.Errorf("default machine type caused a plan diff: %#v", diff.Attributes[machineTypeKey])
	}
}

func TestVertexAIEndpointDeployedModelModelDiffSuppress(t *testing.T) {
	const model = "projects/test-project/locations/us-central1/models/example"
	tests := []struct {
		name     string
		old, new string
		want     bool
	}{
		{name: "project number", old: "projects/123456789/locations/us-central1/models/example", new: model, want: true},
		{name: "imported, pinned to deployed version", old: model, new: model + "@1", want: true},
		{name: "imported with project number, pinned to deployed version", old: "projects/123456789/locations/us-central1/models/example", new: model + "@1", want: true},
		{name: "imported, pinned to another version", old: model, new: model + "@2", want: false},
		{name: "imported, alias", old: model, new: model + "@default", want: false},
		{name: "version change", old: model + "@2", new: model + "@1", want: false},
		{name: "different model", old: "projects/test-project/locations/us-central1/models/other", new: model + "@1", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := endpointDeployedModelTestData(t)
			if err := d.Set("model_version_id", "1"); err != nil {
				t.Fatal(err)
			}
			if got := vertexAIEndpointDeployedModelModelDiffSuppress("model", tt.old, tt.new, d); got != tt.want {
				t.Errorf("suppress(%q, %q) = %v, want %v", tt.old, tt.new, got, tt.want)
			}
		})
	}
}

func TestVertexAIEndpointDeployedModelDecoderKeepsPinnedModelVersion(t *testing.T) {
	const pinned = "projects/test-project/locations/us-central1/models/example@1"
	for _, tt := range []struct {
		name, configured, api, want string
	}{
		{name: "version suffix", configured: pinned, api: "projects/test-project/locations/us-central1/models/example", want: pinned},
		{name: "project number", configured: pinned, api: "projects/123456789/locations/us-central1/models/example", want: pinned},
		{name: "suffix echoed", configured: pinned, api: pinned, want: pinned},
		{name: "different model", configured: pinned, api: "projects/test-project/locations/us-central1/models/other", want: "projects/test-project/locations/us-central1/models/other"},
		{name: "unpinned", configured: "projects/test-project/locations/us-central1/models/example", api: "projects/123456789/locations/us-central1/models/example", want: "projects/123456789/locations/us-central1/models/example"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := endpointDeployedModelTestData(t)
			if err := d.Set("model", tt.configured); err != nil {
				t.Fatal(err)
			}
			res, err := resourceVertexAIEndpointDeployedModelDecoder(d, &transport_tpg.Config{}, map[string]interface{}{
				"deployedModels": []interface{}{map[string]interface{}{"id": "456", "model": tt.api, "modelVersionId": "1"}},
			})
			if err != nil {
				t.Fatalf("decode failed: %v", err)
			}
			if got := res["model"]; got != tt.want {
				t.Errorf("model = %v, want %s", got, tt.want)
			}
		})
	}
}
