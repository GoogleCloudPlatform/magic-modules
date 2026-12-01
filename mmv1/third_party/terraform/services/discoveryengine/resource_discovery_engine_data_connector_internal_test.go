package discoveryengine

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

func TestResourceDiscoveryEngineDataConnectorDecoder(t *testing.T) {
	resourceSchema := ResourceDiscoveryEngineDataConnector().Schema

	t.Run("outlook root placeholder stripped even when present in prior state", func(t *testing.T) {
		// Simulate an existing state written before this fix that already recorded "root".
		d := schema.TestResourceDataRaw(t, resourceSchema, map[string]interface{}{
			"entities": []interface{}{
				map[string]interface{}{"entity_name": "mail"},
				map[string]interface{}{"entity_name": "calendar"},
				map[string]interface{}{"entity_name": "root"},
			},
		})

		apiRes := map[string]interface{}{
			"dataSource": "outlook",
			"entities": []interface{}{
				map[string]interface{}{
					"entityName": "mail",
					"dataStore":  "projects/p/locations/global/collections/default_collection/dataStores/ds_mail",
				},
				map[string]interface{}{
					"entityName": "calendar",
					"dataStore":  "projects/p/locations/global/collections/default_collection/dataStores/ds_calendar",
				},
				map[string]interface{}{
					"entityName": "root",
					"params":     map[string]interface{}{},
				},
			},
		}

		got, err := resourceDiscoveryEngineDataConnectorDecoder(d, nil, apiRes)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expected := []interface{}{
			map[string]interface{}{
				"entityName": "mail",
				"dataStore":  "projects/p/locations/global/collections/default_collection/dataStores/ds_mail",
			},
			map[string]interface{}{
				"entityName": "calendar",
				"dataStore":  "projects/p/locations/global/collections/default_collection/dataStores/ds_calendar",
			},
		}
		if !reflect.DeepEqual(got["entities"], expected) {
			t.Errorf("expected %#v, got %#v", expected, got["entities"])
		}
	})

	t.Run("sharepoint site placeholder stripped even when present in prior state", func(t *testing.T) {
		d := schema.TestResourceDataRaw(t, resourceSchema, map[string]interface{}{
			"entities": []interface{}{
				map[string]interface{}{"entity_name": "file"},
				map[string]interface{}{"entity_name": "page"},
				map[string]interface{}{"entity_name": "site"},
			},
		})

		apiRes := map[string]interface{}{
			"dataSource": "sharepoint",
			"entities": []interface{}{
				map[string]interface{}{
					"entityName": "file",
					"dataStore":  "projects/p/locations/global/collections/default_collection/dataStores/ds_file",
				},
				map[string]interface{}{
					"entityName": "page",
					"dataStore":  "projects/p/locations/global/collections/default_collection/dataStores/ds_page",
				},
				map[string]interface{}{
					"entityName": "site",
					"params":     map[string]interface{}{},
				},
			},
		}

		got, err := resourceDiscoveryEngineDataConnectorDecoder(d, nil, apiRes)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expected := []interface{}{
			map[string]interface{}{
				"entityName": "file",
				"dataStore":  "projects/p/locations/global/collections/default_collection/dataStores/ds_file",
			},
			map[string]interface{}{
				"entityName": "page",
				"dataStore":  "projects/p/locations/global/collections/default_collection/dataStores/ds_page",
			},
		}
		if !reflect.DeepEqual(got["entities"], expected) {
			t.Errorf("expected %#v, got %#v", expected, got["entities"])
		}
	})

	t.Run("import filters empty placeholder but preserves placeholder with parent params", func(t *testing.T) {
		dEmpty := schema.TestResourceDataRaw(t, resourceSchema, map[string]interface{}{})

		outlookRes := map[string]interface{}{
			"dataSource": "outlook",
			"entities": []interface{}{
				map[string]interface{}{
					"entityName": "mail",
					"dataStore":  "projects/p/locations/global/collections/default_collection/dataStores/ds_mail",
				},
				map[string]interface{}{
					"entityName": "root",
					"params":     map[string]interface{}{},
				},
			},
		}
		gotOutlook, err := resourceDiscoveryEngineDataConnectorDecoder(dEmpty, nil, outlookRes)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(gotOutlook["entities"].([]interface{})) != 1 {
			t.Errorf("expected 1 entity on outlook import, got %#v", gotOutlook["entities"])
		}

		servicenowRes := map[string]interface{}{
			"dataSource": "servicenow",
			"entities": []interface{}{
				map[string]interface{}{
					"entityName": "catalog",
					"dataStore":  "projects/p/locations/global/collections/default_collection/dataStores/ds_catalog",
				},
				map[string]interface{}{
					"entityName": "knowledge_base",
					"params": map[string]interface{}{
						"inclusion_filters": map[string]interface{}{
							"knowledgeBaseSysId": []interface{}{"123"},
						},
					},
				},
			},
		}
		gotServicenow, err := resourceDiscoveryEngineDataConnectorDecoder(dEmpty, nil, servicenowRes)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(gotServicenow["entities"].([]interface{})) != 2 {
			t.Errorf("expected 2 entities on servicenow import with parent params, got %#v", gotServicenow["entities"])
		}
	})

	t.Run("mirrors params and actionParams onto json siblings even when entities is absent", func(t *testing.T) {
		dEmpty := schema.TestResourceDataRaw(t, resourceSchema, map[string]interface{}{})

		apiRes := map[string]interface{}{
			"dataSource": "custom_connector",
			"params": map[string]interface{}{
				"instance_uri": "https://mcp.example.com",
				"max_qps":      float64(100),
			},
			"actionConfig": map[string]interface{}{
				"actionParams": map[string]interface{}{
					"pkce_support_enabled": true,
				},
			},
		}

		got, err := resourceDiscoveryEngineDataConnectorDecoder(dEmpty, nil, apiRes)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !reflect.DeepEqual(got["jsonParams"], apiRes["params"]) {
			t.Errorf("jsonParams = %#v, want %#v", got["jsonParams"], apiRes["params"])
		}
		ac := got["actionConfig"].(map[string]interface{})
		if !reflect.DeepEqual(ac["jsonActionParams"], ac["actionParams"]) {
			t.Errorf("actionConfig.jsonActionParams = %#v, want %#v", ac["jsonActionParams"], ac["actionParams"])
		}
	})

	t.Run("nil response returns nil without error", func(t *testing.T) {
		dEmpty := schema.TestResourceDataRaw(t, resourceSchema, map[string]interface{}{})
		got, err := resourceDiscoveryEngineDataConnectorDecoder(dEmpty, nil, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != nil {
			t.Errorf("expected nil, got %#v", got)
		}
	})
}

func TestDataConnectorEntitiesDiffSuppressFunc(t *testing.T) {
	cases := map[string]struct {
		before   map[string]interface{}
		after    map[string]interface{}
		keys     []string
		suppress bool
	}{
		"outlook trailing empty root in config only is suppressed": {
			before: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail", "data_store": "projects/p/locations/global/collections/c/dataStores/mail", "params": "{}"},
					map[string]interface{}{"entity_name": "calendar", "data_store": "projects/p/locations/global/collections/c/dataStores/cal"},
				},
			},
			after: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail"},
					map[string]interface{}{"entity_name": "calendar"},
					map[string]interface{}{"entity_name": "root"},
				},
			},
			keys:     []string{"entities.#", "entities.2.entity_name", "entities.2.params"},
			suppress: true,
		},
		"sharepoint leading empty site in config only is suppressed": {
			before: map[string]interface{}{
				"data_source": "sharepoint",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "file", "data_store": "ds_file"},
					map[string]interface{}{"entity_name": "page", "data_store": "ds_page"},
				},
			},
			after: map[string]interface{}{
				"data_source": "sharepoint",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "site", "params": "{}"},
					map[string]interface{}{"entity_name": "file"},
					map[string]interface{}{"entity_name": "page"},
				},
			},
			keys:     []string{"entities.#", "entities.0.entity_name", "entities.1.entity_name", "entities.2.entity_name"},
			suppress: true,
		},
		"create resource is not suppressed": {
			before: map[string]interface{}{},
			after: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail"},
					map[string]interface{}{"entity_name": "root"},
				},
			},
			keys:     []string{"entities.#", "entities.1.entity_name"},
			suppress: false,
		},
		"real new entity in config is not suppressed": {
			before: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail"},
					map[string]interface{}{"entity_name": "calendar"},
				},
			},
			after: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail"},
					map[string]interface{}{"entity_name": "calendar"},
					map[string]interface{}{"entity_name": "contact"},
				},
			},
			keys:     []string{"entities.#", "entities.2.entity_name"},
			suppress: false,
		},
		"placeholder with params in config is not suppressed": {
			before: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail"},
				},
			},
			after: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail"},
					map[string]interface{}{"entity_name": "root", "params": `{"inclusion_filters":{"userIds":["a@b.com"]}}`},
				},
			},
			keys:     []string{"entities.#", "entities.1.entity_name"},
			suppress: false,
		},
		"in-place params update with trailing placeholder suppresses only count and placeholder": {
			before: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail", "params": `{"custom":"1"}`},
				},
			},
			after: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail", "params": `{"custom":"2"}`},
					map[string]interface{}{"entity_name": "root"},
				},
			},
			keys:     []string{"entities.#", "entities.1.entity_name"},
			suppress: true,
		},
		"in-place params update with trailing placeholder does not suppress real entity params": {
			before: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail", "params": `{"custom":"1"}`},
				},
			},
			after: map[string]interface{}{
				"data_source": "outlook",
				"entities": []interface{}{
					map[string]interface{}{"entity_name": "mail", "params": `{"custom":"2"}`},
					map[string]interface{}{"entity_name": "root"},
				},
			},
			keys:     []string{"entities.0.params"},
			suppress: false,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			d := &tpgresource.ResourceDiffMock{
				Before: tc.before,
				After:  tc.after,
			}
			for _, k := range tc.keys {
				if got := DataConnectorEntitiesDiffSuppressFunc(k, "", "", d); got != tc.suppress {
					t.Errorf("key %q: got suppress=%v, want %v", k, got, tc.suppress)
				}
			}
		})
	}
}

func TestDataConnectorEntitiesDiffSuppressRawConfig(t *testing.T) {
	res := ResourceDiscoveryEngineDataConnector()
	meta := &transport_tpg.Config{Project: "p"}

	makeEntityVal := func(name string, params cty.Value, kpm cty.Value) cty.Value {
		return cty.ObjectVal(map[string]cty.Value{
			"entity_name":           cty.StringVal(name),
			"params":                params,
			"data_store":            cty.NullVal(cty.String),
			"key_property_mappings": kpm,
		})
	}

	makeRawCfg := func(entities ...cty.Value) cty.Value {
		return cty.ObjectVal(map[string]cty.Value{
			"deletion_policy": cty.NullVal(cty.String),
			"entities":        cty.ListVal(entities),
		})
	}

	basePriorAttrs := func() map[string]string {
		return map[string]string{
			"id":                                   "projects/p/locations/global/collections/c/dataConnector",
			"project":                              "p",
			"deletion_policy":                      "DELETE",
			"location":                             "global",
			"collection_id":                        "c",
			"collection_display_name":              "c",
			"data_source":                          "outlook",
			"refresh_interval":                     "86400s",
			"bap_config.#":                         "0",
			"blocking_reasons.#":                   "0",
			"errors.#":                             "0",
			"metadata.#":                           "0",
			"static_ip_addresses.#":                "0",
			"entities.#":                           "2",
			"entities.0.entity_name":               "mail",
			"entities.0.data_store":                "projects/p/locations/global/collections/default_collection/dataStores/mail",
			"entities.0.key_property_mappings.%":   "1",
			"entities.0.key_property_mappings.sub": "title",
			"entities.1.entity_name":               "calendar",
			"entities.1.data_store":                "projects/p/locations/global/collections/default_collection/dataStores/calendar",
			"entities.1.key_property_mappings.%":   "0",
		}
	}

	t.Run("leading placeholder with computed key_property_mappings copied by index is suppressed", func(t *testing.T) {
		rawCfg := makeRawCfg(
			makeEntityVal("root", cty.NullVal(cty.String), cty.NullVal(cty.Map(cty.String))),
			makeEntityVal("mail", cty.NullVal(cty.String), cty.MapVal(map[string]cty.Value{"sub": cty.StringVal("title")})),
			makeEntityVal("calendar", cty.NullVal(cty.String), cty.NullVal(cty.Map(cty.String))),
		)

		priorState := &terraform.InstanceState{
			ID:         "projects/p/locations/global/collections/c/dataConnector",
			Attributes: basePriorAttrs(),
			RawConfig:  rawCfg,
		}

		// Simulate Terraform Core copying prior state index 0's computed key_property_mappings
		// onto proposed config index 0 ("root") before invoking Diff.
		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"location":                "global",
			"collection_id":           "c",
			"collection_display_name": "c",
			"data_source":             "outlook",
			"refresh_interval":        "86400s",
			"entities": []interface{}{
				map[string]interface{}{
					"entity_name":           "root",
					"key_property_mappings": map[string]interface{}{"sub": "title"},
				},
				map[string]interface{}{
					"entity_name":           "mail",
					"key_property_mappings": map[string]interface{}{"sub": "title"},
				},
				map[string]interface{}{
					"entity_name": "calendar",
				},
			},
		})

		diff, err := res.SimpleDiff(context.Background(), priorState, cfg, meta)
		if err != nil {
			t.Fatalf("unexpected diff error: %v", err)
		}
		if diff != nil && !diff.Empty() {
			t.Errorf("expected empty diff, got %#v", diff.Attributes)
		}
	})

	t.Run("explicitly clearing key_property_mappings to empty map is not suppressed", func(t *testing.T) {
		rawCfg := makeRawCfg(
			makeEntityVal("mail", cty.NullVal(cty.String), cty.MapValEmpty(cty.String)),
			makeEntityVal("calendar", cty.NullVal(cty.String), cty.NullVal(cty.Map(cty.String))),
			makeEntityVal("root", cty.NullVal(cty.String), cty.NullVal(cty.Map(cty.String))),
		)

		priorState := &terraform.InstanceState{
			ID:         "projects/p/locations/global/collections/c/dataConnector",
			Attributes: basePriorAttrs(),
			RawConfig:  rawCfg,
		}

		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"location":                "global",
			"collection_id":           "c",
			"collection_display_name": "c",
			"data_source":             "outlook",
			"refresh_interval":        "86400s",
			"entities": []interface{}{
				map[string]interface{}{
					"entity_name":           "mail",
					"key_property_mappings": map[string]interface{}{},
				},
				map[string]interface{}{
					"entity_name": "calendar",
				},
				map[string]interface{}{
					"entity_name": "root",
				},
			},
		})

		diff, err := res.SimpleDiff(context.Background(), priorState, cfg, meta)
		if err != nil {
			t.Fatalf("unexpected diff error: %v", err)
		}
		if diff == nil || diff.Empty() {
			t.Fatalf("expected non-empty diff when clearing key_property_mappings = {}, got empty diff")
		}
		if diff.RequiresNew() {
			t.Errorf("expected in-place update without RequiresNew, got %#v", diff.Attributes)
		}
		if _, ok := diff.Attributes["entities.0.key_property_mappings.sub"]; !ok {
			t.Errorf("expected diff on entities.0.key_property_mappings.sub, got %#v", diff.Attributes)
		}
	})

	t.Run("omitted key_property_mappings in HCL preserves server-side map when placeholder is present", func(t *testing.T) {
		rawCfg := makeRawCfg(
			makeEntityVal("mail", cty.NullVal(cty.String), cty.NullVal(cty.Map(cty.String))),
			makeEntityVal("calendar", cty.NullVal(cty.String), cty.NullVal(cty.Map(cty.String))),
			makeEntityVal("root", cty.NullVal(cty.String), cty.NullVal(cty.Map(cty.String))),
		)

		priorState := &terraform.InstanceState{
			ID:         "projects/p/locations/global/collections/c/dataConnector",
			Attributes: basePriorAttrs(),
			RawConfig:  rawCfg,
		}

		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"location":                "global",
			"collection_id":           "c",
			"collection_display_name": "c",
			"data_source":             "outlook",
			"refresh_interval":        "86400s",
			"entities": []interface{}{
				map[string]interface{}{"entity_name": "mail"},
				map[string]interface{}{"entity_name": "calendar"},
				map[string]interface{}{"entity_name": "root"},
			},
		})

		diff, err := res.SimpleDiff(context.Background(), priorState, cfg, meta)
		if err != nil {
			t.Fatalf("unexpected diff error: %v", err)
		}
		if diff != nil && !diff.Empty() {
			t.Errorf("expected empty diff when key_property_mappings is omitted, got %#v", diff.Attributes)
		}
	})

	t.Run("explicit empty key_property_mappings matching empty state with leading placeholder is suppressed", func(t *testing.T) {
		rawCfg := makeRawCfg(
			makeEntityVal("root", cty.NullVal(cty.String), cty.NullVal(cty.Map(cty.String))),
			makeEntityVal("mail", cty.NullVal(cty.String), cty.MapVal(map[string]cty.Value{"sub": cty.StringVal("title")})),
			makeEntityVal("calendar", cty.NullVal(cty.String), cty.MapValEmpty(cty.String)),
		)

		priorState := &terraform.InstanceState{
			ID:         "projects/p/locations/global/collections/c/dataConnector",
			Attributes: basePriorAttrs(),
			RawConfig:  rawCfg,
		}

		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"location":                "global",
			"collection_id":           "c",
			"collection_display_name": "c",
			"data_source":             "outlook",
			"refresh_interval":        "86400s",
			"entities": []interface{}{
				map[string]interface{}{"entity_name": "root"},
				map[string]interface{}{
					"entity_name":           "mail",
					"key_property_mappings": map[string]interface{}{"sub": "title"},
				},
				map[string]interface{}{
					"entity_name":           "calendar",
					"key_property_mappings": map[string]interface{}{},
				},
			},
		})

		diff, err := res.SimpleDiff(context.Background(), priorState, cfg, meta)
		if err != nil {
			t.Fatalf("unexpected diff error: %v", err)
		}
		if diff != nil && !diff.Empty() {
			t.Errorf("expected empty diff when key_property_mappings = {} matches empty state, got %#v", diff.Attributes)
		}
	})

	t.Run("unknown params on placeholder is not suppressed", func(t *testing.T) {
		rawCfg := makeRawCfg(
			makeEntityVal("mail", cty.NullVal(cty.String), cty.NullVal(cty.Map(cty.String))),
			makeEntityVal("calendar", cty.NullVal(cty.String), cty.NullVal(cty.Map(cty.String))),
			makeEntityVal("root", cty.UnknownVal(cty.String), cty.NullVal(cty.Map(cty.String))),
		)

		priorState := &terraform.InstanceState{
			ID:         "projects/p/locations/global/collections/c/dataConnector",
			Attributes: basePriorAttrs(),
			RawConfig:  rawCfg,
		}

		cfg := terraform.NewResourceConfigRaw(map[string]interface{}{
			"location":                "global",
			"collection_id":           "c",
			"collection_display_name": "c",
			"data_source":             "outlook",
			"refresh_interval":        "86400s",
			"entities": []interface{}{
				map[string]interface{}{"entity_name": "mail"},
				map[string]interface{}{"entity_name": "calendar"},
				map[string]interface{}{"entity_name": "root"},
			},
		})

		diff, err := res.SimpleDiff(context.Background(), priorState, cfg, meta)
		if err != nil {
			t.Fatalf("unexpected diff error: %v", err)
		}
		if diff == nil || diff.Empty() {
			t.Fatalf("expected non-empty diff when placeholder params is unknown")
		}
		if _, ok := diff.Attributes["entities.#"]; !ok {
			t.Errorf("expected entities.# diff when placeholder params is unknown, got %#v", diff.Attributes)
		}
	})
}

func runMockDataConnectorRead(t *testing.T, d *schema.ResourceData, apiResponse map[string]interface{}) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(apiResponse); err != nil {
			t.Errorf("failed to encode mock API response: %v", err)
		}
	}))
	defer server.Close()

	cfg := &transport_tpg.Config{
		Client:  server.Client(),
		Project: "test-project",
		CustomEndpoints: map[string]string{
			Product.CustomEndpointField: server.URL + "/",
		},
	}

	res := ResourceDiscoveryEngineDataConnector()
	if err := res.Read(d, cfg); err != nil {
		t.Fatalf("ResourceDiscoveryEngineDataConnector().Read failed: %v", err)
	}
}

func newImportedDataConnectorResourceData(t *testing.T) *schema.ResourceData {
	t.Helper()
	d := ResourceDiscoveryEngineDataConnector().Data(nil)
	d.SetId("projects/test-project/locations/global/collections/tf-test-coll/dataConnector")
	if err := d.Set("project", "test-project"); err != nil {
		t.Fatalf("failed to set project: %v", err)
	}
	if err := d.Set("location", "global"); err != nil {
		t.Fatalf("failed to set location: %v", err)
	}
	if err := d.Set("collection_id", "tf-test-coll"); err != nil {
		t.Fatalf("failed to set collection_id: %v", err)
	}
	return d
}

func TestResourceDiscoveryEngineDataConnector_readImportAndDrift(t *testing.T) {
	t.Run("import populates string params, action_params, and create_bap_connection", func(t *testing.T) {
		d := newImportedDataConnectorResourceData(t)

		runMockDataConnectorRead(t, d, map[string]interface{}{
			"name":            "projects/test-project/locations/global/collections/tf-test-coll/dataConnector",
			"dataSource":      "sharepoint",
			"refreshInterval": "86400s",
			"params": map[string]interface{}{
				"instance_uri": "https://example.sharepoint.com/sites/intranet",
				"tenant_id":    "tenant-123",
				"auth_type":    "OAUTH",
			},
			"actionConfig": map[string]interface{}{
				"isActionConfigured":  true,
				"createBapConnection": true,
				"actionParams": map[string]interface{}{
					"instance_uri": "https://example.sharepoint.com/sites/intranet",
					"tenant_id":    "tenant-123",
					"scopes":       "Sites.Read.All",
				},
			},
		})

		wantParams := map[string]interface{}{
			"instance_uri": "https://example.sharepoint.com/sites/intranet",
			"tenant_id":    "tenant-123",
			"auth_type":    "OAUTH",
		}
		if got := d.Get("params"); !reflect.DeepEqual(got, wantParams) {
			t.Errorf("params = %#v, want %#v", got, wantParams)
		}
		if got := d.Get("json_params"); got != "" {
			t.Errorf("json_params = %q, want empty", got)
		}

		wantActionParams := map[string]interface{}{
			"instance_uri": "https://example.sharepoint.com/sites/intranet",
			"tenant_id":    "tenant-123",
			"scopes":       "Sites.Read.All",
		}
		if got := d.Get("action_config.0.action_params"); !reflect.DeepEqual(got, wantActionParams) {
			t.Errorf("action_config.0.action_params = %#v, want %#v", got, wantActionParams)
		}
		if got := d.Get("action_config.0.json_action_params"); got != "" {
			t.Errorf("action_config.0.json_action_params = %q, want empty", got)
		}
		if got := d.Get("action_config.0.create_bap_connection"); got != true {
			t.Errorf("action_config.0.create_bap_connection = %v, want true", got)
		}
		if got := d.Get("action_config.0.is_action_configured"); got != true {
			t.Errorf("action_config.0.is_action_configured = %v, want true", got)
		}
	})

	t.Run("import populates json_params and json_action_params when API returns non-string values", func(t *testing.T) {
		d := newImportedDataConnectorResourceData(t)

		runMockDataConnectorRead(t, d, map[string]interface{}{
			"name":            "projects/test-project/locations/global/collections/tf-test-coll/dataConnector",
			"dataSource":      "custom_connector",
			"refreshInterval": "86400s",
			"params": map[string]interface{}{
				"instance_uri": "https://mcp.example.com",
				"max_qps":      float64(100),
				"filters":      []interface{}{"a", "b"},
			},
			"actionConfig": map[string]interface{}{
				"isActionConfigured": true,
				"actionParams": map[string]interface{}{
					"instance_uri":             "https://mcp.example.com",
					"pkce_support_enabled":     true,
					"use_agent_gateway_egress": true,
					"citation_mappings":        map[string]interface{}{"url": "link"},
				},
			},
		})

		if got := d.Get("params").(map[string]interface{}); len(got) != 0 {
			t.Errorf("expected empty params map, got %#v", got)
		}
		var gotJSONParams map[string]interface{}
		if err := json.Unmarshal([]byte(d.Get("json_params").(string)), &gotJSONParams); err != nil {
			t.Fatalf("failed to unmarshal json_params %q: %v", d.Get("json_params"), err)
		}
		wantJSONParams := map[string]interface{}{
			"instance_uri": "https://mcp.example.com",
			"max_qps":      float64(100),
			"filters":      []interface{}{"a", "b"},
		}
		if !reflect.DeepEqual(gotJSONParams, wantJSONParams) {
			t.Errorf("json_params object = %#v, want %#v", gotJSONParams, wantJSONParams)
		}

		if got := d.Get("action_config.0.action_params").(map[string]interface{}); len(got) != 0 {
			t.Errorf("expected empty action_params map, got %#v", got)
		}
		var gotJSONActionParams map[string]interface{}
		if err := json.Unmarshal([]byte(d.Get("action_config.0.json_action_params").(string)), &gotJSONActionParams); err != nil {
			t.Fatalf("failed to unmarshal json_action_params %q: %v", d.Get("action_config.0.json_action_params"), err)
		}
		wantJSONActionParams := map[string]interface{}{
			"instance_uri":             "https://mcp.example.com",
			"pkce_support_enabled":     true,
			"use_agent_gateway_egress": true,
			"citation_mappings":        map[string]interface{}{"url": "link"},
		}
		if !reflect.DeepEqual(gotJSONActionParams, wantJSONActionParams) {
			t.Errorf("json_action_params object = %#v, want %#v", gotJSONActionParams, wantJSONActionParams)
		}
		if got := d.Get("action_config.0.create_bap_connection"); got != false {
			t.Errorf("action_config.0.create_bap_connection = %v, want false", got)
		}
	})

	t.Run("read detects drift on map params and create_bap_connection while preserving secrets and ignoring server defaults", func(t *testing.T) {
		d := newImportedDataConnectorResourceData(t)
		if err := d.Set("collection_display_name", "tf-test-coll"); err != nil {
			t.Fatalf("failed to seed collection_display_name: %v", err)
		}
		if err := d.Set("params", map[string]interface{}{
			"instance_uri":          "https://old.sharepoint.com/sites/intranet",
			"tenant_id":             "old-tenant",
			"auth_type":             "OAUTH",
			"client_id":             "secret-client-id",
			"client_secret":         "secret-client-secret",
			"managed_paths_enabled": "true",
		}); err != nil {
			t.Fatalf("failed to seed params: %v", err)
		}
		if err := d.Set("action_config", []interface{}{
			map[string]interface{}{
				"create_bap_connection": false,
				"action_params": map[string]interface{}{
					"instance_uri":  "https://old.sharepoint.com/sites/intranet",
					"tenant_id":     "old-tenant",
					"client_id":     "secret-action-client-id",
					"client_secret": "secret-action-client-secret",
				},
			},
		}); err != nil {
			t.Fatalf("failed to seed action_config: %v", err)
		}

		runMockDataConnectorRead(t, d, map[string]interface{}{
			"name":            "projects/test-project/locations/global/collections/tf-test-coll/dataConnector",
			"dataSource":      "sharepoint",
			"refreshInterval": "86400s",
			"params": map[string]interface{}{
				"instance_uri":          "https://drifted.sharepoint.com/sites/intranet",
				"tenant_id":             "drifted-tenant",
				"managed_paths_enabled": false,    // bool value updated on existing map key
				"azure_environment":     "GLOBAL", // server-defaulted key not configured in state
				"eeeu_enabled":          true,     // server-defaulted bool key not configured in state
			},
			"actionConfig": map[string]interface{}{
				"isActionConfigured":  true,
				"createBapConnection": true,
				"actionParams": map[string]interface{}{
					"instance_uri":          "https://drifted.sharepoint.com/sites/intranet",
					"tenant_id":             "drifted-tenant",
					"include_custom_fields": false,     // server-defaulted bool key not configured in state
					"mcp_server_source":     "BYO_MCP", // server-synthesized key not configured in state
				},
			},
		})

		wantParams := map[string]interface{}{
			"instance_uri":          "https://drifted.sharepoint.com/sites/intranet",
			"tenant_id":             "drifted-tenant",
			"auth_type":             "OAUTH",
			"client_id":             "secret-client-id",
			"client_secret":         "secret-client-secret",
			"managed_paths_enabled": "false",
		}
		if got := d.Get("params"); !reflect.DeepEqual(got, wantParams) {
			t.Errorf("params = %#v, want %#v", got, wantParams)
		}
		if got := d.Get("json_params"); got != "" {
			t.Errorf("json_params = %q, want empty", got)
		}

		wantActionParams := map[string]interface{}{
			"instance_uri":  "https://drifted.sharepoint.com/sites/intranet",
			"tenant_id":     "drifted-tenant",
			"client_id":     "secret-action-client-id",
			"client_secret": "secret-action-client-secret",
		}
		if got := d.Get("action_config.0.action_params"); !reflect.DeepEqual(got, wantActionParams) {
			t.Errorf("action_config.0.action_params = %#v, want %#v", got, wantActionParams)
		}
		if got := d.Get("action_config.0.json_action_params"); got != "" {
			t.Errorf("action_config.0.json_action_params = %q, want empty", got)
		}
		if got := d.Get("action_config.0.create_bap_connection"); got != true {
			t.Errorf("action_config.0.create_bap_connection = %v, want true", got)
		}

		// Also verify create_bap_connection drift from true -> false (omitted in proto3 JSON).
		runMockDataConnectorRead(t, d, map[string]interface{}{
			"name":            "projects/test-project/locations/global/collections/tf-test-coll/dataConnector",
			"dataSource":      "sharepoint",
			"refreshInterval": "86400s",
			"params": map[string]interface{}{
				"instance_uri": "https://drifted.sharepoint.com/sites/intranet",
				"tenant_id":    "drifted-tenant",
			},
			"actionConfig": map[string]interface{}{
				"isActionConfigured": true,
				"actionParams": map[string]interface{}{
					"instance_uri": "https://drifted.sharepoint.com/sites/intranet",
					"tenant_id":    "drifted-tenant",
				},
			},
		})
		if got := d.Get("action_config.0.create_bap_connection"); got != false {
			t.Errorf("action_config.0.create_bap_connection after false drift = %v, want false", got)
		}
	})

	t.Run("read preserves formatting when json_params and json_action_params match API and detects drift when changed", func(t *testing.T) {
		d := newImportedDataConnectorResourceData(t)
		if err := d.Set("collection_display_name", "tf-test-coll"); err != nil {
			t.Fatalf("failed to seed collection_display_name: %v", err)
		}
		prettyParams := "{\n  \"tenant_id\": \"tenant-1\",\n  \"auth_type\": \"OAUTH\",\n  \"client_id\": \"cid\",\n  \"client_secret\": \"csec\"\n}"
		prettyActionParams := "{\n  \"instance_uri\": \"https://mcp.example.com\",\n  \"pkce_support_enabled\": true,\n  \"client_secret\": \"act-sec\"\n}"

		if err := d.Set("json_params", prettyParams); err != nil {
			t.Fatalf("failed to seed json_params: %v", err)
		}
		if err := d.Set("action_config", []interface{}{
			map[string]interface{}{
				"create_bap_connection": true,
				"json_action_params":    prettyActionParams,
			},
		}); err != nil {
			t.Fatalf("failed to seed action_config: %v", err)
		}

		// 1. No drift: custom whitespace and key ordering remain untouched.
		runMockDataConnectorRead(t, d, map[string]interface{}{
			"name":            "projects/test-project/locations/global/collections/tf-test-coll/dataConnector",
			"dataSource":      "custom_connector",
			"refreshInterval": "86400s",
			"params": map[string]interface{}{
				"tenant_id": "tenant-1",
			},
			"actionConfig": map[string]interface{}{
				"isActionConfigured":  true,
				"createBapConnection": true,
				"actionParams": map[string]interface{}{
					"instance_uri":         "https://mcp.example.com",
					"pkce_support_enabled": true,
					"mcp_server_source":    "BYO_MCP",
				},
			},
		})

		if got := d.Get("json_params").(string); got != prettyParams {
			t.Errorf("expected unchanged json_params formatting %q, got %q", prettyParams, got)
		}
		if got := d.Get("params").(map[string]interface{}); len(got) != 0 {
			t.Errorf("expected empty params map, got %#v", got)
		}
		if got := d.Get("action_config.0.json_action_params").(string); got != prettyActionParams {
			t.Errorf("expected unchanged json_action_params formatting %q, got %q", prettyActionParams, got)
		}
		if got := d.Get("action_config.0.action_params").(map[string]interface{}); len(got) != 0 {
			t.Errorf("expected empty action_params map, got %#v", got)
		}

		// 2. Drift in API: updates drifted keys while preserving omitted secrets.
		runMockDataConnectorRead(t, d, map[string]interface{}{
			"name":            "projects/test-project/locations/global/collections/tf-test-coll/dataConnector",
			"dataSource":      "custom_connector",
			"refreshInterval": "86400s",
			"params": map[string]interface{}{
				"tenant_id": "tenant-drifted",
			},
			"actionConfig": map[string]interface{}{
				"isActionConfigured":  true,
				"createBapConnection": true,
				"actionParams": map[string]interface{}{
					"instance_uri":         "https://mcp.example.com",
					"pkce_support_enabled": false,
				},
			},
		})

		var gotJSONParams map[string]interface{}
		if err := json.Unmarshal([]byte(d.Get("json_params").(string)), &gotJSONParams); err != nil {
			t.Fatalf("failed to unmarshal json_params: %v", err)
		}
		wantJSONParams := map[string]interface{}{
			"tenant_id":     "tenant-drifted",
			"auth_type":     "OAUTH",
			"client_id":     "cid",
			"client_secret": "csec",
		}
		if !reflect.DeepEqual(gotJSONParams, wantJSONParams) {
			t.Errorf("json_params = %#v, want %#v", gotJSONParams, wantJSONParams)
		}

		var gotJSONActionParams map[string]interface{}
		if err := json.Unmarshal([]byte(d.Get("action_config.0.json_action_params").(string)), &gotJSONActionParams); err != nil {
			t.Fatalf("failed to unmarshal json_action_params: %v", err)
		}
		wantJSONActionParams := map[string]interface{}{
			"instance_uri":         "https://mcp.example.com",
			"pkce_support_enabled": false,
			"client_secret":        "act-sec",
		}
		if !reflect.DeepEqual(gotJSONActionParams, wantJSONActionParams) {
			t.Errorf("json_action_params = %#v, want %#v", gotJSONActionParams, wantJSONActionParams)
		}
	})

	t.Run("read does not inject mirrored instance_uri into action_params when action_config omits params", func(t *testing.T) {
		for _, displayName := range []string{"", "tf-test-coll"} {
			d := newImportedDataConnectorResourceData(t)
			if displayName != "" {
				if err := d.Set("collection_display_name", displayName); err != nil {
					t.Fatalf("failed to seed collection_display_name: %v", err)
				}
			}
			if err := d.Set("params", map[string]interface{}{
				"instance_uri":  "https://example.atlassian.net",
				"client_id":     "cid",
				"client_secret": "csec",
			}); err != nil {
				t.Fatalf("failed to seed params: %v", err)
			}
			if err := d.Set("action_config", []interface{}{
				map[string]interface{}{
					"create_bap_connection": true,
				},
			}); err != nil {
				t.Fatalf("failed to seed action_config: %v", err)
			}

			runMockDataConnectorRead(t, d, map[string]interface{}{
				"name":            "projects/test-project/locations/global/collections/tf-test-coll/dataConnector",
				"dataSource":      "jira",
				"refreshInterval": "86400s",
				"params": map[string]interface{}{
					"instance_uri": "https://example.atlassian.net",
				},
				"actionConfig": map[string]interface{}{
					"isActionConfigured":  false,
					"createBapConnection": true,
					"actionParams": map[string]interface{}{
						"instance_uri":          "https://example.atlassian.net",
						"include_custom_fields": false,
					},
				},
			})

			if got := d.Get("action_config.0.action_params").(map[string]interface{}); len(got) != 0 {
				t.Errorf("displayName=%q: expected action_params to stay empty, got %#v", displayName, got)
			}
			if got := d.Get("action_config.0.json_action_params").(string); got != "" {
				t.Errorf("displayName=%q: expected json_action_params to stay empty, got %q", displayName, got)
			}
			if got := d.Get("action_config.0.create_bap_connection"); got != true {
				t.Errorf("displayName=%q: action_config.0.create_bap_connection = %v, want true", displayName, got)
			}
		}
	})

	t.Run("read does not inject server defaults into empty params on managed resource", func(t *testing.T) {
		d := newImportedDataConnectorResourceData(t)
		if err := d.Set("collection_display_name", "tf-test-coll"); err != nil {
			t.Fatalf("failed to seed collection_display_name: %v", err)
		}
		if err := d.Set("params", map[string]interface{}{}); err != nil {
			t.Fatalf("failed to seed empty params: %v", err)
		}

		runMockDataConnectorRead(t, d, map[string]interface{}{
			"name":            "projects/test-project/locations/global/collections/tf-test-coll/dataConnector",
			"dataSource":      "google_drive",
			"refreshInterval": "86400s",
			"params": map[string]interface{}{
				"auth_type":    "NO_AUTH",
				"eeeu_enabled": true,
			},
		})

		if got := d.Get("params").(map[string]interface{}); len(got) != 0 {
			t.Errorf("expected empty params map on managed resource, got %#v", got)
		}
		if got := d.Get("json_params").(string); got != "" {
			t.Errorf("expected empty json_params on managed resource, got %q", got)
		}
	})

	t.Run("refresh heals previously imported state with empty params", func(t *testing.T) {
		d := newImportedDataConnectorResourceData(t)
		if err := d.Set("refresh_interval", "86400s"); err != nil {
			t.Fatalf("failed to seed refresh_interval: %v", err)
		}
		if err := d.Set("data_source", "onedrive_federated_search"); err != nil {
			t.Fatalf("failed to seed data_source: %v", err)
		}

		runMockDataConnectorRead(t, d, map[string]interface{}{
			"name":            "projects/test-project/locations/global/collections/tf-test-coll/dataConnector",
			"dataSource":      "onedrive_federated_search",
			"refreshInterval": "86400s",
			"params": map[string]interface{}{
				"tenant_id": "tenant-123",
			},
		})

		wantParams := map[string]interface{}{
			"tenant_id": "tenant-123",
		}
		if got := d.Get("params"); !reflect.DeepEqual(got, wantParams) {
			t.Errorf("params = %#v, want %#v", got, wantParams)
		}
		if got := d.Get("json_params").(string); got != "" {
			t.Errorf("expected empty json_params, got %q", got)
		}
	})
}
