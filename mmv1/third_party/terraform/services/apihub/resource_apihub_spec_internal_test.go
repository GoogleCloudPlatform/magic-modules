package apihub

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
)

const (
	// hcl2shim.UnknownVariableValue
	testApihubSpecUnknownValue = "74D93920-ED26-11E3-AC10-0800200C9A66"
)

func TestUnitApihubSpec_isApihubSpecSourceSwitch(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		oldURI         string
		newURI         string
		oldHasContents bool
		newHasContents bool
		sourceURIKnown bool
		contentsKnown  bool
		want           bool
	}{
		"contents to contents known": {
			oldHasContents: true,
			newHasContents: true,
			sourceURIKnown: true,
			contentsKnown:  true,
			want:           false,
		},
		"source_uri to source_uri known": {
			oldURI:         "https://example.com/v1.yaml",
			newURI:         "https://example.com/v2.yaml",
			sourceURIKnown: true,
			contentsKnown:  true,
			want:           false,
		},
		"contents to source_uri known": {
			newURI:         "https://example.com/v1.yaml",
			oldHasContents: true,
			sourceURIKnown: true,
			contentsKnown:  true,
			want:           true,
		},
		"source_uri to contents known": {
			oldURI:         "https://example.com/v1.yaml",
			newHasContents: true,
			sourceURIKnown: true,
			contentsKnown:  true,
			want:           true,
		},
		"contents to unknown source_uri": {
			oldHasContents: true,
			sourceURIKnown: false,
			contentsKnown:  true,
			want:           true,
		},
		"source_uri to unknown source_uri": {
			oldURI:         "https://example.com/v1.yaml",
			sourceURIKnown: false,
			contentsKnown:  true,
			want:           true,
		},
		"contents to unknown contents": {
			oldHasContents: true,
			sourceURIKnown: true,
			contentsKnown:  false,
			want:           true,
		},
		"source_uri to unknown contents": {
			oldURI:         "https://example.com/v1.yaml",
			sourceURIKnown: true,
			contentsKnown:  false,
			want:           true,
		},
		"both unknown": {
			oldHasContents: true,
			sourceURIKnown: false,
			contentsKnown:  false,
			want:           true,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := isApihubSpecSourceSwitch(
				tc.oldURI,
				tc.newURI,
				tc.oldHasContents,
				tc.newHasContents,
				tc.sourceURIKnown,
				tc.contentsKnown,
			)
			if got != tc.want {
				t.Errorf("isApihubSpecSourceSwitch() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestUnitApihubSpec_customizeDiff(t *testing.T) {
	t.Parallel()

	type action int
	const (
		noChange action = iota
		update
		replace
	)

	baseState := func(extra map[string]string) *terraform.InstanceState {
		attrs := map[string]string{
			"project":                               "p",
			"location":                              "us-central1",
			"api":                                   "my-api",
			"version":                               "my-ver",
			"spec_id":                               "my-spec",
			"name":                                  "projects/p/locations/us-central1/apis/my-api/versions/my-ver/specs/my-spec",
			"display_name":                          "Spec",
			"create_time":                           "2026-01-01T00:00:00Z",
			"update_time":                           "2026-01-01T00:00:00Z",
			"additional_spec_contents.#":            "0",
			"details.#":                             "0",
			"documentation.#":                       "0",
			"lint_response.#":                       "0",
			"source_metadata.#":                     "0",
			"spec_type.#":                           "1",
			"spec_type.0.enum_values.#":             "1",
			"spec_type.0.enum_values.0.values.#":    "1",
			"spec_type.0.enum_values.0.values.0.id": "openapi",
		}
		for k, v := range extra {
			attrs[k] = v
		}
		return &terraform.InstanceState{
			ID:         "projects/p/locations/us-central1/apis/my-api/versions/my-ver/specs/my-spec",
			Attributes: attrs,
		}
	}

	contentsState := func() *terraform.InstanceState {
		return baseState(map[string]string{
			"contents.#":           "1",
			"contents.0.mime_type": "application/json",
			"contents.0.contents":  "e30=",
			"source_uri":           "",
		})
	}

	sourceURIState := func() *terraform.InstanceState {
		return baseState(map[string]string{
			"contents.#": "0",
			"source_uri": "https://example.com/v1.yaml",
		})
	}

	baseConfig := func(extra map[string]interface{}) map[string]interface{} {
		cfg := map[string]interface{}{
			"project":      "p",
			"location":     "us-central1",
			"api":          "my-api",
			"version":      "my-ver",
			"spec_id":      "my-spec",
			"display_name": "Spec",
			"spec_type": []interface{}{
				map[string]interface{}{
					"enum_values": []interface{}{
						map[string]interface{}{
							"values": []interface{}{
								map[string]interface{}{"id": "openapi"},
							},
						},
					},
				},
			},
		}
		for k, v := range extra {
			cfg[k] = v
		}
		return cfg
	}

	cases := map[string]struct {
		state  *terraform.InstanceState
		config map[string]interface{}
		want   action
	}{
		"create with contents": {
			state: nil,
			config: baseConfig(map[string]interface{}{
				"contents": []interface{}{
					map[string]interface{}{
						"mime_type": "application/json",
						"contents":  "e30=",
					},
				},
			}),
			want: replace, // create diff has RequiresNew on required ForceNew fields (location, api, etc.); source fields stay non-ForceNew
		},
		"create with unknown source_uri": {
			state: nil,
			config: baseConfig(map[string]interface{}{
				"source_uri": testApihubSpecUnknownValue,
			}),
			want: replace,
		},
		"no-op contents": {
			state: contentsState(),
			config: baseConfig(map[string]interface{}{
				"contents": []interface{}{
					map[string]interface{}{
						"mime_type": "application/json",
						"contents":  "e30=",
					},
				},
			}),
			want: noChange,
		},
		"no-op source_uri": {
			state: sourceURIState(),
			config: baseConfig(map[string]interface{}{
				"source_uri": "https://example.com/v1.yaml",
			}),
			want: noChange,
		},
		"update contents in place": {
			state: contentsState(),
			config: baseConfig(map[string]interface{}{
				"contents": []interface{}{
					map[string]interface{}{
						"mime_type": "application/json",
						"contents":  "eyJ2IjoyfQ==",
					},
				},
			}),
			want: update,
		},
		"update contents inner body unknown stays in place": {
			state: contentsState(),
			config: baseConfig(map[string]interface{}{
				"contents": []interface{}{
					map[string]interface{}{
						"mime_type": "application/json",
						"contents":  testApihubSpecUnknownValue,
					},
				},
			}),
			want: update,
		},
		"update source_uri in place when known": {
			state: sourceURIState(),
			config: baseConfig(map[string]interface{}{
				"source_uri": "https://example.com/v2.yaml",
			}),
			want: update,
		},
		"switch contents to known source_uri replaces": {
			state: contentsState(),
			config: baseConfig(map[string]interface{}{
				"source_uri": "https://example.com/v1.yaml",
			}),
			want: replace,
		},
		"switch source_uri to known contents replaces": {
			state: sourceURIState(),
			config: baseConfig(map[string]interface{}{
				"contents": []interface{}{
					map[string]interface{}{
						"mime_type": "application/json",
						"contents":  "e30=",
					},
				},
			}),
			want: replace,
		},
		"switch contents to unknown source_uri replaces": {
			state: contentsState(),
			config: baseConfig(map[string]interface{}{
				"source_uri": testApihubSpecUnknownValue,
			}),
			want: replace,
		},
		"update source_uri to unknown source_uri replaces": {
			state: sourceURIState(),
			config: baseConfig(map[string]interface{}{
				"source_uri": testApihubSpecUnknownValue,
			}),
			want: replace,
		},
		"update contents to unknown contents block count replaces": {
			state: contentsState(),
			config: baseConfig(map[string]interface{}{
				"contents": testApihubSpecUnknownValue,
			}),
			want: replace,
		},
		"switch source_uri to unknown contents block count replaces": {
			state: sourceURIState(),
			config: baseConfig(map[string]interface{}{
				"contents": testApihubSpecUnknownValue,
			}),
			want: replace,
		},
	}

	for name, tc := range cases {
		tc := tc
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := ResourceApihubSpec()
			diff, err := schema.InternalMap(r.Schema).Diff(context.Background(), tc.state, terraform.NewResourceConfigRaw(tc.config), apihubSpecCustomizeDiff, nil, true)
			if err != nil {
				t.Fatalf("SimpleDiff returned unexpected error: %v", err)
			}
			got := noChange
			switch {
			case diff != nil && !diff.Empty() && diff.RequiresNew():
				got = replace
			case diff != nil && !diff.Empty():
				got = update
			}
			if got != tc.want {
				t.Errorf("got action %d, want %d (0=noChange, 1=update, 2=replace); diff: %#v", got, tc.want, diff)
			}
			if tc.state == nil && diff != nil {
				if d := diff.Attributes["source_uri"]; d != nil && d.RequiresNew {
					t.Errorf("expected source_uri not to ForceNew on create; diff: %#v", d)
				}
				if d := diff.Attributes["contents.#"]; d != nil && d.RequiresNew {
					t.Errorf("expected contents not to ForceNew on create; diff: %#v", d)
				}
			}
		})
	}
}
