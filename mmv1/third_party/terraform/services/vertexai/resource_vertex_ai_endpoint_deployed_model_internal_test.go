package vertexai

import (
	"context"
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

func TestVertexAIEndpointDeployedModelRejectsRegionMismatch(t *testing.T) {
	d := endpointDeployedModelTestData(t)
	if err := d.Set("region", "europe-west1"); err != nil {
		t.Fatal(err)
	}

	err := setVertexAIEndpointDeployedModelRegion(d)
	if err == nil || !strings.Contains(err.Error(), `Region "europe-west1" does not match endpoint region "us-central1"`) {
		t.Fatalf("region validation error = %v, want explicit endpoint-region mismatch", err)
	}
}

func TestVertexAIEndpointDeployedModelAcceptsMatchingRegion(t *testing.T) {
	d := endpointDeployedModelTestData(t)
	if err := d.Set("region", "us-central1"); err != nil {
		t.Fatal(err)
	}

	if err := setVertexAIEndpointDeployedModelRegion(d); err != nil {
		t.Fatalf("region validation failed: %v", err)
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
		{name: "different project numbers", old: "projects/111/locations/us-central1/models/example", new: "projects/222/locations/us-central1/models/example", want: false},
		{name: "different project numbers with matching version", old: "projects/111/locations/us-central1/models/example@default", new: "projects/222/locations/us-central1/models/example@1", want: false},
		{name: "imported, pinned to deployed version", old: model, new: model + "@1", want: true},
		{name: "imported with project number, pinned to deployed version", old: "projects/123456789/locations/us-central1/models/example", new: model + "@1", want: true},
		{name: "alias changed to deployed version", old: model + "@default", new: model + "@1", want: true},
		{name: "alias changed to deployed version with project number", old: "projects/123456789/locations/us-central1/models/example@default", new: model + "@1", want: true},
		{name: "alias changed to another version", old: model + "@default", new: model + "@2", want: false},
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

func TestVertexAIEndpointDeployedModelProjectDiffSuppress(t *testing.T) {
	tests := []struct {
		name, old, new string
		want           bool
	}{
		{
			name: "same model project number and ID",
			old:  "projects/123456789/locations/us-central1/models/example",
			new:  "projects/test-project/locations/us-central1/models/example",
			want: true,
		},
		{
			name: "different model project numbers",
			old:  "projects/111/locations/us-central1/models/example",
			new:  "projects/222/locations/us-central1/models/example",
			want: false,
		},
		{
			name: "different shared resource pool project numbers",
			old:  "projects/111/locations/us-central1/deploymentResourcePools/pool",
			new:  "projects/222/locations/us-central1/deploymentResourcePools/pool",
			want: false,
		},
		{
			name: "different model project IDs",
			old:  "projects/first-project/locations/us-central1/models/example",
			new:  "projects/second-project/locations/us-central1/models/example",
			want: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := endpointDeployedModelTestData(t)
			if got := vertexAIEndpointDeployedModelProjectDiffSuppress("project", tt.old, tt.new, d); got != tt.want {
				t.Errorf("suppress(%q, %q) = %v, want %v", tt.old, tt.new, got, tt.want)
			}
		})
	}
}

func TestVertexAIEndpointDeployedModelDecoderKeepsModelAlias(t *testing.T) {
	const alias = "projects/test-project/locations/us-central1/models/example@default"
	for _, tt := range []struct {
		name, configured, api, want string
	}{
		{name: "alias suffix", configured: alias, api: "projects/test-project/locations/us-central1/models/example", want: alias},
		{name: "project number", configured: alias, api: "projects/123456789/locations/us-central1/models/example", want: alias},
		{name: "different project number", configured: "projects/222/locations/us-central1/models/example@default", api: "projects/111/locations/us-central1/models/example", want: "projects/111/locations/us-central1/models/example"},
		{name: "numeric version", configured: "projects/test-project/locations/us-central1/models/example@1", api: "projects/test-project/locations/us-central1/models/example", want: "projects/test-project/locations/us-central1/models/example"},
		{name: "different model", configured: alias, api: "projects/test-project/locations/us-central1/models/other", want: "projects/test-project/locations/us-central1/models/other"},
		{name: "unpinned", configured: "projects/test-project/locations/us-central1/models/example", api: "projects/123456789/locations/us-central1/models/example", want: "projects/123456789/locations/us-central1/models/example"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := endpointDeployedModelTestData(t)
			if err := d.Set("model", tt.configured); err != nil {
				t.Fatal(err)
			}
			res, err := resourceVertexAIEndpointDeployedModelDecoder(d, &transport_tpg.Config{}, map[string]interface{}{"model": tt.api})
			if err != nil {
				t.Fatalf("decode failed: %v", err)
			}
			if got := res["model"]; got != tt.want {
				t.Errorf("model = %v, want %s", got, tt.want)
			}
		})
	}
}

func TestVertexAIEndpointDeployedModelResourceModeDiff(t *testing.T) {
	r := &schema.Resource{
		Schema:        ResourceVertexAIEndpointDeployedModel().Schema,
		CustomizeDiff: resourceVertexAIEndpointDeployedModelResourceModeDiff,
	}
	config := func(mode string, replicas int) map[string]interface{} {
		raw := map[string]interface{}{
			"endpoint":          "projects/test-project/locations/us-central1/endpoints/123",
			"deployed_model_id": "456",
			"model":             "projects/test-project/locations/us-central1/models/example",
		}
		if mode == "automatic_resources" {
			raw[mode] = []interface{}{map[string]interface{}{
				"min_replica_count": replicas,
				"max_replica_count": replicas,
			}}
		} else {
			raw[mode] = []interface{}{map[string]interface{}{
				"machine_spec":      []interface{}{map[string]interface{}{"machine_type": "n1-standard-2"}},
				"min_replica_count": replicas,
			}}
		}
		return raw
	}
	for _, tt := range []struct {
		name, oldMode, newMode string
		wantReplacement        bool
	}{
		{"replica counts update in place", "automatic_resources", "automatic_resources", false},
		{"switch to dedicated resources", "automatic_resources", "dedicated_resources", true},
		{"switch to automatic resources", "dedicated_resources", "automatic_resources", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := schema.TestResourceDataRaw(t, r.Schema, config(tt.oldMode, 1))
			d.SetId("projects/test-project/locations/us-central1/endpoints/123/deployedModels/456")
			state := d.State()
			diff, err := r.Diff(context.Background(), state, terraform.NewResourceConfigRaw(config(tt.newMode, 2)), nil)
			if err != nil {
				t.Fatal(err)
			}
			if diff == nil || diff.Empty() {
				t.Fatal("expected a resource change")
			}
			if got := diff.RequiresNew(); got != tt.wantReplacement {
				t.Errorf("RequiresNew = %v, want %v", got, tt.wantReplacement)
			}
		})
	}
}

func TestVertexAIEndpointDeployedModelAutomaticResourcesUpdateEncoder(t *testing.T) {
	r := ResourceVertexAIEndpointDeployedModel()
	for _, fields := range [][]string{
		{"min_replica_count"},
		{"max_replica_count"},
		{"min_replica_count", "max_replica_count"},
	} {
		t.Run(strings.Join(fields, "_and_"), func(t *testing.T) {
			state := &terraform.InstanceState{
				ID: "projects/test-project/locations/us-central1/endpoints/123/deployedModels/456",
				Attributes: map[string]string{
					"deployed_model_id":                       "456",
					"automatic_resources.#":                   "1",
					"automatic_resources.0.min_replica_count": "1",
					"automatic_resources.0.max_replica_count": "3",
				},
			}
			diff := &terraform.InstanceDiff{Attributes: map[string]*terraform.ResourceAttrDiff{}}
			wantResources := map[string]interface{}{}
			var wantMask []string
			for _, field := range fields {
				path := "automatic_resources.0." + field
				diff.Attributes[path] = &terraform.ResourceAttrDiff{Old: state.Attributes[path], New: "2"}
				apiName := "minReplicaCount"
				if field == "max_replica_count" {
					apiName = "maxReplicaCount"
				}
				wantResources[apiName] = 2
				wantMask = append(wantMask, "automaticResources."+apiName)
			}
			d, err := schema.InternalMap(r.Schema).Data(state, diff)
			if err != nil {
				t.Fatal(err)
			}
			got, err := resourceVertexAIEndpointDeployedModelUpdateEncoder(d, &transport_tpg.Config{}, map[string]interface{}{})
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]interface{}{
				"deployedModel": map[string]interface{}{
					"id":                 "456",
					"automaticResources": wantResources,
				},
				"updateMask": strings.Join(wantMask, ","),
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("update request = %#v, want %#v", got, want)
			}
		})
	}
}
