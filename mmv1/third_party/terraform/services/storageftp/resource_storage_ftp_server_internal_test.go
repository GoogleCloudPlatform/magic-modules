package storageftp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestStorageFtpServer_desiredStateLifecycle(t *testing.T) {
	t.Parallel()

	const (
		serverPath = "/v1/projects/my-project/locations/us-west1/servers/my-server"
		opName     = "projects/my-project/locations/us-west1/operations/op"
	)

	cases := map[string]struct {
		// actualState is the state of an existing server. Leave empty to create one.
		actualState  string
		desiredState string
		displayName  string
		wantCalls    []string
		wantState    string
	}{
		"create without desired_state":         {"", "", "old", []string{"create"}, "ACTIVE"},
		"create active":                        {"", "ACTIVE", "old", []string{"create"}, "ACTIVE"},
		"create stopped":                       {"", "STOPPED", "old", []string{"create", "stop"}, "STOPPED"},
		"unmanaged stopped server is left":     {"STOPPED", "", "old", nil, "STOPPED"},
		"unmanaged stopped server is patched":  {"STOPPED", "", "new", []string{"patch"}, "STOPPED"},
		"matching state has no diff":           {"STOPPED", "STOPPED", "old", nil, "STOPPED"},
		"stopping server has no diff":          {"STOPPING", "STOPPED", "old", nil, "STOPPING"},
		"drift to stopped is started":          {"STOPPED", "ACTIVE", "old", []string{"start"}, "ACTIVE"},
		"drift to active is stopped":           {"ACTIVE", "STOPPED", "old", []string{"stop"}, "STOPPED"},
		"start happens before other updates":   {"STOPPED", "ACTIVE", "new", []string{"start", "patch"}, "ACTIVE"},
		"stop happens after other updates":     {"ACTIVE", "STOPPED", "new", []string{"patch", "stop"}, "STOPPED"},
		"stopped server is patched as stopped": {"STOPPED", "STOPPED", "new", []string{"patch"}, "STOPPED"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			state, displayName := tc.actualState, "old"
			var calls []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodGet && r.URL.Path == serverPath {
					_ = json.NewEncoder(w).Encode(map[string]interface{}{
						"displayName":    displayName,
						"accessType":     "EXTERNAL",
						"externalConfig": map[string]interface{}{"allowedCidrBlocks": []string{"192.168.1.0/24"}},
						"state":          state,
					})
					return
				}
				switch {
				case r.Method == http.MethodPost && r.URL.Path == strings.TrimSuffix(serverPath, "/my-server"):
					calls, state = append(calls, "create"), "ACTIVE"
				case r.Method == http.MethodPost && r.URL.Path == serverPath+":start":
					calls, state = append(calls, "start"), "ACTIVE"
				case r.Method == http.MethodPost && r.URL.Path == serverPath+":stop":
					calls, state = append(calls, "stop"), "STOPPED"
				case r.Method == http.MethodPatch && r.URL.Path == serverPath:
					if got := r.URL.Query().Get("updateMask"); got != "displayName" {
						t.Errorf("updateMask = %q, want displayName", got)
					}
					calls, displayName = append(calls, "patch"), tc.displayName
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusNotFound)
				}
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"name": opName, "done": true, "response": map[string]interface{}{}})
			}))
			defer srv.Close()

			ctx := context.Background()
			config := &transport_tpg.Config{
				Context:         ctx,
				Client:          srv.Client(),
				Project:         "my-project",
				PollInterval:    time.Millisecond,
				CustomEndpoints: map[string]string{Product.CustomEndpointField: srv.URL + "/v1/"},
			}

			rawConfig := func(displayName, desiredState string) *terraform.ResourceConfig {
				raw := map[string]interface{}{
					"location":     "us-west1",
					"server_id":    "my-server",
					"display_name": displayName,
					"access_type":  "EXTERNAL",
					"external_config": []interface{}{
						map[string]interface{}{"allowed_cidr_blocks": []interface{}{"192.168.1.0/24"}},
					},
				}
				if desiredState != "" {
					raw["desired_state"] = desiredState
				}
				return terraform.NewResourceConfigRaw(raw)
			}

			res := ResourceStorageFtpServer()
			instance := &terraform.InstanceState{}
			if tc.actualState != "" {
				// Record the server in state with desired_state already applied, so that any
				// start or stop below is caused by the server's actual state.
				d := res.Data(&terraform.InstanceState{ID: strings.TrimPrefix(serverPath, "/v1/")})
				for k, v := range map[string]interface{}{
					"project": "my-project", "location": "us-west1", "server_id": "my-server", "desired_state": tc.desiredState,
				} {
					if err := d.Set(k, v); err != nil {
						t.Fatal(err)
					}
				}
				if err := res.Read(d, config); err != nil {
					t.Fatalf("Read failed: %v", err)
				}
				instance = d.State()
			}

			// The provider's default labels, project and deletion_policy diffs read the raw config
			// and plan, which Terraform core normally provides.
			rawValues := map[string]cty.Value{}
			for name, ty := range res.CoreConfigSchema().ImpliedType().AttributeTypes() {
				rawValues[name] = cty.NullVal(ty)
			}
			instance.RawConfig = cty.ObjectVal(rawValues)
			instance.RawPlan = instance.RawConfig

			diff, err := res.SimpleDiff(ctx, instance, rawConfig(tc.displayName, tc.desiredState), config)
			if err != nil {
				t.Fatalf("Diff failed: %v", err)
			}
			if gotDiff := len(diff.Attributes) > 0; gotDiff != (len(tc.wantCalls) > 0) {
				t.Fatalf("diff = %v, want calls %v", diff.Attributes, tc.wantCalls)
			}
			if len(tc.wantCalls) == 0 {
				return
			}

			got, diags := res.Apply(ctx, instance, diff, config)
			if diags.HasError() {
				t.Fatalf("Apply failed: %v", diags)
			}
			if !reflect.DeepEqual(calls, tc.wantCalls) {
				t.Errorf("calls = %v, want %v", calls, tc.wantCalls)
			}
			if got.Attributes["state"] != tc.wantState {
				t.Errorf("state = %q, want %q", got.Attributes["state"], tc.wantState)
			}
		})
	}
}
