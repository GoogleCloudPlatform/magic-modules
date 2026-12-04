package apigee

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/hashicorp/terraform-provider-google/google/tpgresource"
	transport_tpg "github.com/hashicorp/terraform-provider-google/google/transport"
)

type fakeApigeeSharedflowChangeReader struct {
	changes map[string][2]interface{}
	values  map[string]interface{}
}

func (f *fakeApigeeSharedflowChangeReader) GetChange(key string) (interface{}, interface{}) {
	if pair, ok := f.changes[key]; ok {
		return pair[0], pair[1]
	}
	if v, ok := f.values[key]; ok {
		return v, v
	}
	return "", ""
}

func (f *fakeApigeeSharedflowChangeReader) GetOkExists(key string) (interface{}, bool) {
	v, ok := f.values[key]
	return v, ok
}

func (f *fakeApigeeSharedflowChangeReader) HasChange(key string) bool {
	pair, ok := f.changes[key]
	if !ok {
		return false
	}
	return pair[0] != pair[1]
}

func TestApigeeSharedflowDetectSpaceUpdate(t *testing.T) {
	t.Parallel()

	bundlePath := filepath.Join(t.TempDir(), "bundle.zip")
	if err := os.WriteFile(bundlePath, []byte("bundle-v1"), 0o600); err != nil {
		t.Fatalf("failed to write temp bundle: %v", err)
	}
	bundleHash := tpgresource.GetFileMd5Hash(bundlePath)

	cases := []struct {
		name     string
		oldSpace string
		newSpace string
		want     bool
	}{
		{
			name:     "unchanged_empty",
			oldSpace: "",
			newSpace: "",
			want:     false,
		},
		{
			name:     "unchanged_space",
			oldSpace: "space-1",
			newSpace: "space-1",
			want:     false,
		},
		{
			name:     "set_space",
			oldSpace: "",
			newSpace: "space-1",
			want:     true,
		},
		{
			name:     "modify_space",
			oldSpace: "space-1",
			newSpace: "space-2",
			want:     true,
		},
		{
			name:     "unset_space",
			oldSpace: "space-1",
			newSpace: "",
			want:     true,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			res := ResourceApigeeSharedFlow()
			var gotDetect bool
			var gotMetaComputed bool
			var gotLatestRevComputed bool
			origCustomizeDiff := res.CustomizeDiff
			res.CustomizeDiff = func(ctx context.Context, d *schema.ResourceDiff, meta interface{}) error {
				if err := origCustomizeDiff(ctx, d, meta); err != nil {
					return err
				}
				gotDetect = apigeeSharedflowDetectSpaceUpdate(ctx, d, meta)
				gotMetaComputed = d.NewValueKnown("meta_data") == false
				gotLatestRevComputed = d.NewValueKnown("latest_revision_id") == false
				return nil
			}

			priorState := &terraform.InstanceState{
				ID: "organizations/my-org/sharedflows/my-sf",
				Attributes: map[string]string{
					"name":                         "my-sf",
					"org_id":                       "my-org",
					"config_bundle":                bundlePath,
					"md5hash":                      bundleHash,
					"detect_md5hash":               bundleHash,
					"space":                        tc.oldSpace,
					"latest_revision_id":           "1",
					"deletion_policy":              "DELETE",
					"meta_data.#":                  "1",
					"meta_data.0.created_at":       "1000",
					"meta_data.0.last_modified_at": "1000",
					"meta_data.0.sub_type":         "SharedFlow",
				},
			}

			rawCfg := map[string]cty.Value{
				"name":            cty.StringVal("my-sf"),
				"org_id":          cty.StringVal("my-org"),
				"config_bundle":   cty.StringVal(bundlePath),
				"deletion_policy": cty.StringVal("DELETE"),
			}
			if tc.newSpace != "" {
				rawCfg["space"] = cty.StringVal(tc.newSpace)
			}

			rawCfgVal := cty.ObjectVal(rawCfg)
			priorState.RawConfig = rawCfgVal
			cfg := terraform.NewResourceConfigShimmed(rawCfgVal, res.CoreConfigSchema())
			if _, err := res.SimpleDiff(context.Background(), priorState, cfg, &transport_tpg.Config{}); err != nil {
				t.Fatalf("SimpleDiff failed: %v", err)
			}

			if gotDetect != tc.want {
				t.Errorf("apigeeSharedflowDetectSpaceUpdate(%q -> %q) = %v, want %v", tc.oldSpace, tc.newSpace, gotDetect, tc.want)
			}
			if gotMetaComputed != tc.want {
				t.Errorf("meta_data computed = %v, want %v", gotMetaComputed, tc.want)
			}
			if gotLatestRevComputed {
				t.Errorf("latest_revision_id unexpectedly marked computed on space-only diff")
			}
		})
	}
}

func TestApigeeSharedflowBundleChanged(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	bundle1 := filepath.Join(dir, "bundle1.zip")
	bundle2 := filepath.Join(dir, "bundle2.zip")
	bundle1Copy := filepath.Join(dir, "bundle1_copy.zip")
	for p, content := range map[string]string{
		bundle1:     "sharedflow-bundle-v1",
		bundle2:     "sharedflow-bundle-v2",
		bundle1Copy: "sharedflow-bundle-v1",
	} {
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatalf("failed to write %s: %v", p, err)
		}
	}
	hash1 := tpgresource.GetFileMd5Hash(bundle1)
	hash2 := tpgresource.GetFileMd5Hash(bundle2)

	cases := []struct {
		name   string
		reader *fakeApigeeSharedflowChangeReader
		want   bool
	}{
		{
			name: "unchanged_bundle",
			reader: &fakeApigeeSharedflowChangeReader{
				values: map[string]interface{}{
					"config_bundle":  bundle1,
					"detect_md5hash": hash1,
					"md5hash":        hash1,
				},
			},
			want: false,
		},
		{
			name: "bundle_contents_changed_same_path",
			reader: &fakeApigeeSharedflowChangeReader{
				values: map[string]interface{}{
					"config_bundle": bundle2,
					"md5hash":       hash1,
				},
				changes: map[string][2]interface{}{
					"detect_md5hash": {hash1, hash2},
				},
			},
			want: true,
		},
		{
			name: "config_bundle_path_changed_same_contents",
			reader: &fakeApigeeSharedflowChangeReader{
				values: map[string]interface{}{
					"config_bundle":  bundle1Copy,
					"detect_md5hash": hash1,
					"md5hash":        hash1,
				},
				changes: map[string][2]interface{}{
					"config_bundle": {bundle1, bundle1Copy},
				},
			},
			want: true,
		},
		{
			name: "md5hash_changed_out_of_band",
			reader: &fakeApigeeSharedflowChangeReader{
				values: map[string]interface{}{
					"config_bundle":  bundle1,
					"detect_md5hash": hash1,
				},
				changes: map[string][2]interface{}{
					"md5hash": {"UNKNOWN", hash1},
				},
			},
			want: true,
		},
		{
			name: "missing_config_bundle_with_prior_hash",
			reader: &fakeApigeeSharedflowChangeReader{
				values: map[string]interface{}{
					"detect_md5hash": hash1,
				},
			},
			want: true,
		},
		{
			name: "missing_config_bundle_empty_prior_hash",
			reader: &fakeApigeeSharedflowChangeReader{
				values: map[string]interface{}{
					"detect_md5hash": "",
				},
			},
			want: false,
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := apigeeSharedflowBundleChanged(tc.reader); got != tc.want {
				t.Errorf("apigeeSharedflowBundleChanged() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestApigeeSharedFlowMoveSpace(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name           string
		targetSpace    string
		apiResp        map[string]interface{}
		wantSpace      string
		wantLastMod    string
		wantReqPayload string
	}{
		{
			name:        "move_to_space_updates_space_and_metadata",
			targetSpace: "space-2",
			apiResp: map[string]interface{}{
				"name":  "my-sf",
				"space": "space-2",
				"metaData": map[string]interface{}{
					"createdAt":      "1000",
					"lastModifiedAt": "2000",
					"subType":        "SharedFlow",
				},
			},
			wantSpace:      "space-2",
			wantLastMod:    "2000",
			wantReqPayload: "space-2",
		},
		{
			name:        "clear_space_moves_to_org_level",
			targetSpace: "",
			apiResp: map[string]interface{}{
				"name": "my-sf",
				"metaData": map[string]interface{}{
					"createdAt":      "1000",
					"lastModifiedAt": "3000",
					"subType":        "SharedFlow",
				},
			},
			wantSpace:      "",
			wantLastMod:    "3000",
			wantReqPayload: "",
		},
		{
			name:        "omitted_metadata_preserves_existing_metadata",
			targetSpace: "space-3",
			apiResp: map[string]interface{}{
				"name":  "my-sf",
				"space": "space-3",
			},
			wantSpace:      "space-3",
			wantLastMod:    "1000",
			wantReqPayload: "space-3",
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var gotMethod, gotPath string
			var gotBody map[string]interface{}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotPath = r.URL.Path
				if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
					t.Errorf("failed to decode request body: %v", err)
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(tc.apiResp)
			}))
			defer server.Close()

			bundlePath := filepath.Join(t.TempDir(), "bundle.zip")
			if err := os.WriteFile(bundlePath, []byte("bundle"), 0o600); err != nil {
				t.Fatalf("failed to write temp bundle: %v", err)
			}

			d := schema.TestResourceDataRaw(t, ResourceApigeeSharedFlow().Schema, map[string]interface{}{
				"name":          "my-sf",
				"org_id":        "my-org",
				"config_bundle": bundlePath,
				"space":         tc.targetSpace,
			})
			d.SetId("organizations/my-org/sharedflows/my-sf")
			if err := d.Set("meta_data", []interface{}{
				map[string]interface{}{
					"created_at":       "1000",
					"last_modified_at": "1000",
					"sub_type":         "SharedFlow",
				},
			}); err != nil {
				t.Fatalf("failed to seed meta_data: %v", err)
			}

			cfg := &transport_tpg.Config{
				Client: server.Client(),
				CustomEndpoints: map[string]string{
					Product.CustomEndpointField: server.URL + "/",
				},
			}

			if err := resourceApigeeSharedFlowMoveSpace(d, cfg, "", "test-ua", time.Minute); err != nil {
				t.Fatalf("resourceApigeeSharedFlowMoveSpace failed: %v", err)
			}

			if gotMethod != "POST" || gotPath != "/organizations/my-org/sharedflows/my-sf:move" {
				t.Errorf("request = %s %s, want POST /organizations/my-org/sharedflows/my-sf:move", gotMethod, gotPath)
			}
			if gotSpaceVal, ok := gotBody["space"]; !ok || gotSpaceVal != tc.wantReqPayload {
				t.Errorf("request body space = %#v (present=%v), want %q", gotSpaceVal, ok, tc.wantReqPayload)
			}
			if got := d.Get("space").(string); got != tc.wantSpace {
				t.Errorf("state space = %q, want %q", got, tc.wantSpace)
			}
			if got := getApigeeSharedFlowLastModifiedAt(d); got != tc.wantLastMod {
				t.Errorf("state meta_data.last_modified_at = %q, want %q", got, tc.wantLastMod)
			}
		})
	}
}
