package fwtransport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestCompileUserAgentString(t *testing.T) {
	cases := map[string]struct {
		Name              string // Name of the provider
		TerraformVersion  string
		ProviderVersion   string
		EnvValue          string
		ExpectedUserAgent string
	}{
		"the expected user agent is returned for given inputs": {
			Name:              "terraform-provider-foobar",
			TerraformVersion:  "1.2.3",
			ProviderVersion:   "9.9.9",
			ExpectedUserAgent: "Terraform/1.2.3 (+https://www.terraform.io) Terraform-Plugin-SDK/terraform-plugin-framework terraform-provider-foobar/9.9.9",
		},
		"the user agent can have values appended via an environment variable": {
			Name:              "terraform-provider-foobar",
			TerraformVersion:  "1.2.3",
			ProviderVersion:   "9.9.9",
			EnvValue:          "I'm appended at the end!",
			ExpectedUserAgent: "Terraform/1.2.3 (+https://www.terraform.io) Terraform-Plugin-SDK/terraform-plugin-framework terraform-provider-foobar/9.9.9 I'm appended at the end!",
		},
		"values appended via an environment variable have whitespace trimmed": {
			Name:              "terraform-provider-foobar",
			TerraformVersion:  "1.2.3",
			ProviderVersion:   "9.9.9",
			EnvValue:          "              my surrounding white space is removed              ",
			ExpectedUserAgent: "Terraform/1.2.3 (+https://www.terraform.io) Terraform-Plugin-SDK/terraform-plugin-framework terraform-provider-foobar/9.9.9 my surrounding white space is removed",
		},
	}

	for tn, tc := range cases {
		t.Run(tn, func(t *testing.T) {
			// Arrange
			ctx := context.Background()

			t.Setenv(uaEnvVar, tc.EnvValue) // Use same global const as the CompileUserAgentString function

			// Act

			ua := CompileUserAgentString(ctx, tc.Name, tc.TerraformVersion, tc.ProviderVersion)

			// Assert
			if ua != tc.ExpectedUserAgent {
				t.Fatalf("Incorrect user agent output: got %s, want %s", ua, tc.ExpectedUserAgent)
			}
		})
	}
}

func TestGetOrCreate(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		getStatus []int
		wantCalls []string
		wantValue string
		wantError bool
	}{
		{name: "existing", getStatus: []int{http.StatusOK}, wantCalls: []string{"GET"}, wantValue: "existing"},
		{name: "create missing", getStatus: []int{http.StatusNotFound, http.StatusOK}, wantCalls: []string{"GET", "POST", "GET"}, wantValue: "created"},
		{name: "non-404 read error", getStatus: []int{http.StatusForbidden}, wantCalls: []string{"GET"}, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls []string
			getCall := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls = append(calls, r.Method)
				if r.Method == http.MethodPost {
					w.Header().Set("Content-Type", "application/json")
					json.NewEncoder(w).Encode(map[string]string{"status": "partial"})
					return
				}
				status := tc.getStatus[getCall]
				getCall++
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				if status == http.StatusOK {
					value := "existing"
					if len(tc.getStatus) > 1 {
						value = "created"
					}
					json.NewEncoder(w).Encode(map[string]string{"value": value})
				} else {
					json.NewEncoder(w).Encode(map[string]string{"error": http.StatusText(status)})
				}
			}))
			defer server.Close()

			config := &transport_tpg.Config{Client: server.Client()}
			readOpt := transport_tpg.SendRequestOptions{Config: config, Method: http.MethodGet, RawURL: server.URL}
			createOpt := transport_tpg.SendRequestOptions{Config: config, Method: http.MethodPost, RawURL: server.URL}
			got, err := GetOrCreate(readOpt, createOpt)
			if (err != nil) != tc.wantError {
				t.Fatalf("GetOrCreate() error = %v, wantError %t", err, tc.wantError)
			}
			if len(calls) != len(tc.wantCalls) {
				t.Fatalf("calls = %v, want %v", calls, tc.wantCalls)
			}
			for i := range calls {
				if calls[i] != tc.wantCalls[i] {
					t.Fatalf("calls = %v, want %v", calls, tc.wantCalls)
				}
			}
			if !tc.wantError && got["value"] != tc.wantValue {
				t.Fatalf("result = %v, want value %q", got, tc.wantValue)
			}
		})
	}
}

func TestReplaceVarsEphemeralOpenRequest(t *testing.T) {
	t.Parallel()

	testSchema := schema.Schema{
		Attributes: map[string]schema.Attribute{
			"name": schema.StringAttribute{Required: true},
			"project": schema.StringAttribute{
				Optional: true,
				Computed: true,
			},
		},
	}
	req := ephemeral.OpenRequest{
		Config: tfsdk.Config{
			Raw: tftypes.NewValue(tftypes.Object{
				AttributeTypes: map[string]tftypes.Type{
					"name":    tftypes.String,
					"project": tftypes.String,
				},
			}, map[string]tftypes.Value{
				"name":    tftypes.NewValue(tftypes.String, "example"),
				"project": tftypes.NewValue(tftypes.String, nil),
			}),
			Schema: testSchema,
		},
	}
	config := &transport_tpg.Config{Project: "provider-project"}
	defaults := DefaultVars{Project: types.StringNull()}
	var diags diag.Diagnostics

	got := ReplaceVars(context.Background(), req, &diags, defaults, config, "projects/{{project}}/things/{{name}}")

	if diags.HasError() {
		t.Fatalf("ReplaceVars returned diagnostics: %v", diags)
	}
	if want := "projects/provider-project/things/example"; got != want {
		t.Fatalf("ReplaceVars() = %q, want %q", got, want)
	}
}
