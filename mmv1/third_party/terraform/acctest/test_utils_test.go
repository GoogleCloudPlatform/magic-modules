package acctest

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-provider-google/google/envvar"
)

func TestNprintf(t *testing.T) {
	var nilStringPtr *string
	var nilIntSlice []int
	var nilMap map[string]string

	cases := []struct {
		name   string
		format string
		params map[string]interface{}
		want   string
	}{
		{
			name:   "string value in quoted placeholder",
			format: `field = "%{val}"`,
			params: map[string]interface{}{"val": "hello"},
			want:   `field = "hello"`,
		},
		{
			name:   "empty string value in quoted placeholder",
			format: `field = "%{val}"`,
			params: map[string]interface{}{"val": ""},
			want:   `field = ""`,
		},
		{
			name:   "int and bool values in unquoted placeholders",
			format: "count = %{count}\nenabled = %{enabled}",
			params: map[string]interface{}{
				"count":   42,
				"enabled": true,
			},
			want: "count = 42\nenabled = true",
		},
		{
			name:   "untyped nil with quoted placeholder",
			format: `field = "%{val}"`,
			params: map[string]interface{}{"val": nil},
			want:   `field = null`,
		},
		{
			name:   "untyped nil with unquoted placeholder",
			format: `field = %{val}`,
			params: map[string]interface{}{"val": nil},
			want:   `field = null`,
		},
		{
			name:   "untyped nil with both quoted and unquoted placeholders for same key",
			format: "first = \"%{val}\"\nsecond = %{val}",
			params: map[string]interface{}{"val": nil},
			want:   "first = null\nsecond = null",
		},
		{
			name:   "typed nil pointer, slice, and map",
			format: "str = \"%{str}\"\nslice = %{slice}\nmap = %{map}",
			params: map[string]interface{}{
				"str":   nilStringPtr,
				"slice": nilIntSlice,
				"map":   nilMap,
			},
			want: "str = null\nslice = null\nmap = null",
		},
		{
			name:   "nil placeholder embedded inside larger string literal",
			format: `name = "tf-test-%{suffix}"`,
			params: map[string]interface{}{"suffix": nil},
			want:   `name = "tf-test-null"`,
		},
		{
			name: "multiple parameters mixing nil, string, int, bool, and empty string",
			format: `resource "google_example" "test" {
  name        = "tf-test-%{random_suffix}"
  description = "%{description}"
  empty_str   = "%{empty_str}"
  timeout     = %{timeout}
  unset_str   = "%{unset_str}"
  unset_num   = %{unset_num}
  enabled     = %{enabled}
}`,
			params: map[string]interface{}{
				"random_suffix": "abc123",
				"description":   "my resource",
				"empty_str":     "",
				"timeout":       30,
				"unset_str":     nil,
				"unset_num":     nil,
				"enabled":       false,
			},
			want: `resource "google_example" "test" {
  name        = "tf-test-abc123"
  description = "my resource"
  empty_str   = ""
  timeout     = 30
  unset_str   = null
  unset_num   = null
  enabled     = false
}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Nprintf(tc.format, tc.params)
			if got != tc.want {
				t.Errorf("Nprintf(%q, %v) =\n%s\nwant:\n%s", tc.format, tc.params, got, tc.want)
			}
		})
	}
}

func TestGetAccessTokenFromTestCredsFromEnv_accessToken(t *testing.T) {
	for _, env := range envvar.CredsEnvVars {
		t.Setenv(env, "")
	}
	t.Setenv("GOOGLE_IMPERSONATE_SERVICE_ACCOUNT", "")
	t.Setenv("GOOGLE_OAUTH_ACCESS_TOKEN", "test-access-token")

	got := GetAccessTokenFromTestCredsFromEnv(t)
	if got != "test-access-token" {
		t.Fatalf("GetAccessTokenFromTestCredsFromEnv() = %q, want %q", got, "test-access-token")
	}
}

func TestCheckDataSourceStateMatchesResourceStateWithIgnores(t *testing.T) {
	buildState := func(rsAttrs, dsAttrs map[string]string) *terraform.State {
		s := terraform.NewState()
		s.RootModule().Resources = map[string]*terraform.ResourceState{
			"google_example.default": {
				Primary: &terraform.InstanceState{
					ID:         "example-id",
					Attributes: rsAttrs,
				},
			},
			"data.google_example.default": {
				Primary: &terraform.InstanceState{
					ID:         "example-id",
					Attributes: dsAttrs,
				},
			},
		}
		return s
	}

	cases := []struct {
		name           string
		rsAttrs        map[string]string
		dsAttrs        map[string]string
		fieldsToIgnore []string
		wantErrContain []string
	}{
		{
			name: "ignores exact scalars and dot-prefixed container children",
			rsAttrs: map[string]string{
				"name":                         "my-res",
				"etag":                         "etag-1",
				"status.0.state":               "RUNNING",
				"status.0.error_result.#":      "1",
				"status.0.error_result.0.code": "INTERNAL",
				"conditions.#":                 "2",
				"conditions.0.type":            "Ready",
				"conditions.1.type":            "Synced",
				"effective_metadata.%":         "1",
				"effective_metadata.k1":        "v1",
			},
			dsAttrs: map[string]string{
				"name":                    "my-res",
				"etag":                    "etag-2",
				"status.0.state":          "DONE",
				"status.0.error_result.#": "0",
				"conditions.#":            "1",
				"conditions.0.type":       "Failed",
				"effective_metadata.%":    "1",
				"effective_metadata.k1":   "v2",
			},
			fieldsToIgnore: []string{
				"etag",
				"status.0.state",
				"status.0.error_result",
				"conditions",
				"effective_metadata",
			},
		},
		{
			name: "supports explicit trailing-dot prefix without double-dot",
			rsAttrs: map[string]string{
				"status.#":       "1",
				"status.0.state": "RUNNING",
			},
			dsAttrs: map[string]string{
				"status.#":       "1",
				"status.0.state": "DONE",
			},
			fieldsToIgnore: []string{"status."},
		},
		{
			name: "does not ignore sibling sharing bare string prefix",
			rsAttrs: map[string]string{
				"status.#":       "1",
				"status.0.state": "RUNNING",
				"status_detail":  "before",
				"etag":           "etag-1",
				"etag_extra":     "extra-1",
			},
			dsAttrs: map[string]string{
				"status.#":       "1",
				"status.0.state": "DONE",
				"status_detail":  "after",
				"etag":           "etag-2",
				"etag_extra":     "extra-2",
			},
			fieldsToIgnore: []string{"status", "etag"},
			wantErrContain: []string{"status_detail", "etag_extra"},
		},
		{
			name: "empty ignore entry does not suppress mismatches",
			rsAttrs: map[string]string{
				"name": "a",
			},
			dsAttrs: map[string]string{
				"name": "b",
			},
			fieldsToIgnore: []string{""},
			wantErrContain: []string{"name is b; want a"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			check := CheckDataSourceStateMatchesResourceStateWithIgnores(
				"data.google_example.default",
				"google_example.default",
				tc.fieldsToIgnore,
			)
			err := check(buildState(tc.rsAttrs, tc.dsAttrs))
			if len(tc.wantErrContain) == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %v, got nil", tc.wantErrContain)
			}
			for _, want := range tc.wantErrContain {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q missing expected substring %q", err.Error(), want)
				}
			}
		})
	}
}
