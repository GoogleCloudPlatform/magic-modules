---
title: "Add TGC conversion"
weight: 20
---

# Add TGC conversion

{{< hint warning >}}
This method of adding TGC support is currently experimental and not officially supported. We recommend this path only for core contributors.
{{< /hint >}}

`terraform-google-conversion` (TGC) converts between Terraform plans and Cloud Asset Inventory (CAI) assets (`tfplan2cai` and `cai2hcl`) locally in memory. TGC supports only GCP resources available in both the Terraform provider and Cloud Asset Inventory.

## Before you begin

1. **Find the Terraform resource name** in the [Terraform `google` provider documentation](https://registry.terraform.io/providers/hashicorp/google/latest/docs).
1. **Verify the CAI asset type** in CAI's list of [supported asset types](https://cloud.google.com/asset-inventory/docs/asset-types).

## Editing boundaries

- **Edit only in `magic-modules` (`mmv1/`).** Never commit manual edits in the generated downstream `terraform-google-conversion` repository.
- **Target TGC Next only.** Place handwritten code and templates under `mmv1/third_party/tgc_next/` and `mmv1/templates/tgc_next/`. Do not edit legacy TGC paths (`mmv1/third_party/tgc/` or `mmv1/third_party/cai2hcl/`).
- **Do not alter `google` or `google-beta` provider behavior to fix TGC:**
  - Do not change a resource's Terraform schema (for example, changing `Required` to `Optional`, or `List` to `Set`) solely to satisfy a conversion test.
  - Do not remove existing `custom_code` (including constants), and do not add `ignore_read_extra` to a sample solely for TGC—`ignore_read_extra` also weakens `ImportStateVerify` in provider acceptance tests.
  - Do not add or remove `exclude_test` on a sample, or rename a handwritten test to skip it, just for TGC. Use `tgc_skip_test` on a sample or `tgc_tests` (`name` and `skip`) at the resource level instead.
  - Do not edit `mmv1/api/resource.go` to hardcode ignored test fields, and avoid adding new fields to `mmv1/api/resource/custom_code.go` unless needed for a general generator hook. Use `api_name` when a field path differs, or `is_missing_in_cai: true` when CAI genuinely omits the field.
  - Prefer TGC-specific hooks under `mmv1/templates/tgc_next/` over editing shared files under `mmv1/templates/terraform/` or `mmv1/third_party/terraform/`. If a shared template imports or calls something unavailable in TGC, guard only that block with `IsTgcCompiler` (see [Troubleshoot TGC conversion]({{< ref "/convert/troubleshoot-tgc" >}})) so provider output stays unchanged.
- **Keep YAML key order consistent.** Place new top-level TGC keys in the order declared in `Resource` (including the inlined `TGCResource` struct) in `mmv1/api/resource.go`: `exclude_tgc`, `include_in_tgc_next`, `cai_resource_kind`, `cai_identity`, `tgc_tests`, `cai_asset_name_format`, `cai2hcl_name_format`.
- **Comment every override or skip.** Add an adjacent comment explaining the root cause whenever adding a TGC override, custom decoder/encoder, or test skip.

## Adding support

Adding or updating support has four steps:

1. Update [Magic Modules](https://github.com/GoogleCloudPlatform/magic-modules) (`mmv1/`).
1. Generate and build `terraform-google-conversion`.
1. Run unit and integration tests locally.
1. Open a pull request in Magic Modules.

### 1. Add or extend a resource in TGC

A resource is **handwritten** in TGC Next if it has custom `*_cai2hcl.go` and `*_tfplan2cai.go` files under `mmv1/third_party/tgc_next/pkg/services/<product>/` (even if a YAML file exists in `mmv1/products/<product>/`). Otherwise, if its YAML file sets `include_in_tgc_next: true` without `exclude_resource: true`, it is **MMv1-generated**. Auto-generating converters from YAML is strongly preferred.

{{% tabs "resource" %}}
{{< tab "MMv1" >}}

1. Locate `mmv1/products/<product>/<Resource>.yaml` (see [`mmv1/products`](https://github.com/GoogleCloudPlatform/magic-modules/tree/main/mmv1/products)) and set `include_in_tgc_next: true` at the top level.
1. **Check required `url_param_only` fields.** During `cai2hcl`, URL parameters are extracted from `asset.Name` using `//<service>/<cai_asset_name_format>` (defaulting to `id_format`, which itself defaults from `self_link` / `base_url`). If `id_format` omits a required URL parameter or is just `{{name}}`, set `cai_asset_name_format` **without** the `//<service>/` prefix:
   ```yaml
   cai_asset_name_format: 'folders/{{folder}}/feeds/{{feed_id}}'
   ```
   Do not set `cai_asset_name_format` when it matches `id_format`. If only `cai2hcl` parameter extraction needs a different pattern, set `cai2hcl_name_format` instead.
1. **Check `cai_resource_kind`.** TGC computes the CAI asset type as `<service>/<cai_resource_kind>`, falling back to `api_resource_type_kind` and then `name`. Set `cai_resource_kind` when CAI emits a different kind (for example, `compute/RegionBackendService.yaml` sets `cai_resource_kind: 'RegionBackendService'` because its API kind is `BackendService` while CAI emits `compute.googleapis.com/RegionBackendService`). When multiple Terraform resources share one CAI asset type (for example, `InstantSnapshot` and `RegionInstantSnapshot`), give them the same effective kind so `cai2hcl` groups and routes them automatically by distinct URL path segments.
1. **Check `custom_flatten` hooks.** During `cai2hcl`, `d` is an empty `schema.ResourceData` with no Terraform state. Any `custom_flatten` that reads `d.Get(...)` instead of `v` returns zero values or panics; set `tgc_ignore_terraform_custom_flatten: true` on the field to use the default flattener, or supply `custom_tgc_flatten` / a `tgc_decoder`.

{{< /tab >}}
{{< tab "Handwritten" >}}

#### Add a handwritten resource

If auto-generated converters are not possible, create a minimal YAML file in `mmv1/products/<product>/<Resource>.yaml` with `exclude_resource: true` and `include_in_tgc_next: true` (this skips converter generation while still generating the test runner and reading `tgc_tests` and `is_missing_in_cai` metadata—see `mmv1/products/container/Cluster.yaml`), then add three files under `mmv1/third_party/tgc_next/pkg/services/<product>/` (see [`resourcemanager/project*.go`](https://github.com/GoogleCloudPlatform/magic-modules/tree/main/mmv1/third_party/tgc_next/pkg/services/resourcemanager) for a complete working example):

1. **`<resource>.go` (schema and constants):** Define the CAI asset type, Terraform schema name, schema (copied from `terraform-provider-google`), and `init()` registration via `pkg/registry`:

   ```go
   package product

   import (
   	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/registry"
   	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
   )

   // From https://cloud.google.com/asset-inventory/docs/asset-types
   const ProductResourceAssetType string = "product.googleapis.com/Resource"
   const ProductResourceSchemaName string = "google_product_resource"

   func init() {
   	registry.Schema{
   		Name:        ProductResourceSchemaName,
   		ProductName: "product",
   		Type:        registry.SchemaTypeResource,
   		Schema:      ResourceProductResource(),
   	}.Register()
   }

   func ResourceProductResource() *schema.Resource {
   	return &schema.Resource{
   		SchemaVersion: 1,
   		Schema: map[string]*schema.Schema{
   			// Copy schema from terraform-provider-google.
   		},
   	}
   }
   ```

1. **`<resource>_tfplan2cai.go` (HCL/plan to CAI):** Implement `cai.Tfplan2caiConverter`:

   ```go
   package product

   import (
   	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/caiasset"
   	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/tfplan2cai/converters/cai"
   	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/tpgresource"
   	transport_tpg "github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/transport"
   )

   func ProductResourceTfplan2caiConverter() cai.Tfplan2caiConverter {
   	return cai.Tfplan2caiConverter{
   		Convert: GetProductResourceCaiObject,
   	}
   }

   func GetProductResourceCaiObject(d tpgresource.TerraformResourceData, config *transport_tpg.Config) ([]caiasset.Asset, error) {
   	name, err := cai.AssetName(d, config, "//product.googleapis.com/projects/{{project}}/resources/{{name}}")
   	if err != nil {
   		return []caiasset.Asset{}, err
   	}
   	obj, err := GetProductResourceApiObject(d, config)
   	if err != nil {
   		return []caiasset.Asset{}, err
   	}
   	return []caiasset.Asset{{
   		Name: name,
   		Type: ProductResourceAssetType,
   		Resource: &caiasset.AssetResource{
   			Version:              "v1",
   			DiscoveryDocumentURI: "https://product.googleapis.com/$discovery/rest?version=v1",
   			DiscoveryName:        "Resource",
   			Data:                 obj,
   		},
   	}}, nil
   }

   func GetProductResourceApiObject(d tpgresource.TerraformResourceData, config *transport_tpg.Config) (map[string]interface{}, error) {
   	obj := make(map[string]interface{})
   	if v, ok := d.GetOk("field_name"); ok {
   		obj["fieldName"] = v
   	}
   	return obj, nil
   }
   ```

1. **`<resource>_cai2hcl.go` (CAI to HCL):** Implement `models.Cai2hclConverter` using `utils.MapToCtyValWithSchema`:

   ```go
   package product

   import (
   	"fmt"

   	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/cai2hcl/converters/utils"
   	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/cai2hcl/models"
   	"github.com/GoogleCloudPlatform/terraform-google-conversion/v7/pkg/caiasset"
   	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
   )

   type ProductResourceCai2hclConverter struct {
   	name   string
   	schema map[string]*schema.Schema
   }

   func NewProductResourceCai2hclConverter(provider *schema.Provider) models.Cai2hclConverter {
   	return &ProductResourceCai2hclConverter{
   		name:   ProductResourceSchemaName,
   		schema: provider.ResourcesMap[ProductResourceSchemaName].Schema,
   	}
   }

   func (c *ProductResourceCai2hclConverter) Convert(assets []caiasset.Asset, options *models.ResourceConverterOptions) ([]*models.TerraformResourceBlock, error) {
   	if len(assets) > 1 {
   		return nil, fmt.Errorf("multiple assets are not supported")
   	}
   	block, err := c.convertResourceData(assets[0], options)
   	if err != nil {
   		return nil, err
   	}
   	return []*models.TerraformResourceBlock{block}, nil
   }

   func (c *ProductResourceCai2hclConverter) convertResourceData(asset caiasset.Asset, options *models.ResourceConverterOptions) (*models.TerraformResourceBlock, error) {
   	if asset.Resource == nil || asset.Resource.Data == nil {
   		return nil, fmt.Errorf("asset resource data is nil")
   	}
   	hclData := make(map[string]interface{})
   	if v, ok := asset.Resource.Data["fieldName"]; ok {
   		hclData["field_name"] = v
   	}
   	ctyVal, err := utils.MapToCtyValWithSchema(hclData, c.schema)
   	if err != nil {
   		return nil, err
   	}
   	hclBlockName := "default"
   	if options != nil && options.ResourceName != "" {
   		hclBlockName = options.ResourceName
   	}
   	return &models.TerraformResourceBlock{
   		Labels: []string{c.name, hclBlockName},
   		Value:  ctyVal,
   	}, nil
   }
   ```

1. **Register both converters** under `// ####### START handwritten resources ###########`:
   - In [`mmv1/templates/tgc_next/tfplan2cai/resource_converters.go.tmpl`](https://github.com/GoogleCloudPlatform/magic-modules/blob/main/mmv1/templates/tgc_next/tfplan2cai/resource_converters.go.tmpl):
     ```go
     "google_product_resource": product.ProductResourceTfplan2caiConverter(),
     ```
   - In [`mmv1/templates/tgc_next/cai2hcl/resource_converters.go.tmpl`](https://github.com/GoogleCloudPlatform/magic-modules/blob/main/mmv1/templates/tgc_next/cai2hcl/resource_converters.go.tmpl):
     ```go
     "product.googleapis.com/Resource": {
     	"Default": product.NewProductResourceCai2hclConverter(provider),
     },
     ```

#### Add a field to a handwritten resource

1. **Check the provider's read behavior first.** Only implement `cai2hcl` flattening for fields unconditionally populated from the API response. If the standard Terraform provider only sets the field when it is already present in state/config (for example, gated on `d.GetOk(...)`), do not convert it in `cai2hcl`.
1. **Update the schema** in `<resource>.go` (matching the Terraform provider's type, flags, and nested block structure).
1. **Update the flattener** in `<resource>_cai2hcl.go`:
   - Write helper flatteners to accept `v interface{}` rather than concrete API client structs—`asset.Resource.Data` is decoded as raw JSON `map[string]interface{}`.
   - Omit values equal to their schema default/zero value to keep exported HCL clean.
   - Never write `Computed`-only (read-only) attributes into `hclData`; doing so fails `terraform plan` with `Value for unconfigurable attribute`.
   - Use typed assertions before checking strings (`if s, ok := m["k"].(string); ok && s != ""`), because in Go `interface{}(nil) != ""` evaluates to `true` for missing keys.
   - Return `nil` for `*_UNSPECIFIED` enum values that the Terraform schema rejects, and supply explicit defaults (such as `false` or `""`) for required fields dropped by JSON `omitempty` inside an empty `{}` block.
1. **Update the expander** in `<resource>_tfplan2cai.go`:
   - Map `snake_case` HCL attributes to `camelCase` API keys or client structs.
   - When expanding into Go API structs with `omitempty`, set `ForceSendFields` if a zero value (such as `enabled = false`) must be preserved in the serialized CAI JSON.
   - Return an empty struct pointer (for example, `&container.CostManagementConfig{}`) rather than `nil` when CAI represents the absent/disabled state as `{}`, and emit explicit default enums when CAI expects them instead of `nil`.
1. **Implement Go conversion before adding `is_missing_in_cai`.** Rebuild and test first; only add `is_missing_in_cai: true` to the YAML stub after verifying the field is absent from the recorded CAI asset JSON for that exact asset type (parent and child assets—such as `container.googleapis.com/Cluster` and `container.googleapis.com/NodePool`—do not always export the same fields).

{{< /tab >}}
{{% /tabs %}}

### 2. Generate and build `terraform-google-conversion`

To avoid unrelated diffs, align your local `terraform-google-conversion` checkout to the commit matching your `magic-modules` base (search downstream history for `[upstream:<mm-commit-hash>]`, walking parent commits if a `magic-modules` commit produced no TGC diff) and clear stale edits with `git reset --hard && git clean -fd`.

From the root of `magic-modules`, pass an **absolute** `OUTPUT_PATH` (the `tgc` target runs `cd mmv1` first, so relative paths write to the wrong location):

```bash
make clean-tgc OUTPUT_PATH="/abs/path/to/terraform-google-conversion" # optional, clears generated dirs
make tgc OUTPUT_PATH="/abs/path/to/terraform-google-conversion"
```

Then tidy modules and compile the binaries from the root of `terraform-google-conversion`:

```bash
make mod-clean && make build
```

`make mod-clean` runs `git restore go.mod go.sum && go mod tidy`.

### 3. Run tests locally

#### Prerequisites

1. Ensure you have the required Go version installed. See [Before you begin]({{< ref "/develop/generate-providers#before-you-begin" >}}) and [Set up your development environment]({{< ref "/develop/set-up-dev-environment" >}}).
1. Request read access to the `cai_assets_metadata` GCS bucket, which stores the nightly test metadata required by integration tests.
1. Enable intermediate artifact output when debugging integration tests:
   ```bash
   export WRITE_FILES=true
   ```

Prefer `make test-local` and `make test-integration-local` over invoking `go test` directly—those targets run `mod-clean` and configure `TF_CLI_CONFIG_FILE` (`tf-dev-override.tfrc`).

#### Run unit tests

From the root of `terraform-google-conversion`:

```bash
make test-local
```

`make test-local` skips `test/services/...`. To scope unit tests to changed packages:

```bash
make test-local TEST='./pkg/services/alloydb/...'
make test-local TEST='./test' # non-recursive; avoids test/services
```

#### Run integration tests

Always include the `./` prefix on `TESTPATH`. For a newly added resource, run the top-level `TestAcc<Resource>` to execute all of its subtests:

```bash
make test-integration-local TESTPATH=./test/services/alloydb TESTARGS='-run=TestAccAlloydbBackup'
```

To run a single subtest, pass `ParentTest/SubTest`:

```bash
make test-integration-local TESTPATH=./test/services/alloydb TESTARGS='-run=TestAccAlloydbBackup/TestAccAlloydbBackup_alloydbBackupBasicTestExample'
```

#### Test discovery and skipping

TGC populates each resource's generated test runner (`test/services/<product>/<resource>_generated_test.go`) from three sources:

1. Explicit entries in `tgc_tests` at the top level of `<Resource>.yaml` (not duplicated when also discovered below).
1. Resource `samples` without `exclude_test: true` (using `tgc_skip_test` if set; see [Samples reference]({{< ref "/reference/sample" >}})).
1. Handwritten tests matching `func (TestAcc[^(]+)` in `mmv1/third_party/terraform/services/<product>/resource_<product>_<resource>_test.go` (or `.tmpl`), plus prefix-matched `TestAcc<Product><Resource>` functions in other `*_test.go(.tmpl)` files in that directory.

Keep these rules in mind:

- Lowercase `testAcc...` helper functions invoked via `t.Run(...)` are not matched automatically. List their `ParentTest/<subtest>` names explicitly under `tgc_tests`.
- When a handwritten test defines `t.Run(...)` subtests, `tgc_tests` must specify `ParentTest/<subtest>` (for example, `TestAccMonitoringAlertPolicy/basic`); omit any `/` suffix when there are no subtests. Every name must start with `TestAcc` and match a key in `test_meta/tests_metadata_*.json`.
- **Skip a sample test for TGC only:** set `tgc_skip_test: 'reason'` on the sample.
- **Skip a handwritten test for TGC only:** add an entry to `tgc_tests` with `name` and `skip`:
  ```yaml
  tgc_tests:
    - name: TestAccExampleResource_someCase
      skip: 'Brief reason or GitHub issue link'
  ```
- Generation fails with `No TGC tests generated for resource <Name>` if no tests are discovered.

#### Round-trip validation and `WRITE_FILES` outputs

Each integration test pairs the original Terraform configuration (`raw_config`) from a provider acceptance test step with the CAI assets exported during the nightly run (`export_assets`), then verifies three checks:

1. **Step 1 (`cai2hcl`):** Every field in `raw_config` (excluding ignored fields such as `url_param_only`, `is_missing_in_cai`, `ignore_read`, `client_side`, virtual fields, `ignore_read_extra`, and Terraform meta-arguments) appears in `export_config`.
1. **Step 2 (`tfplan2cai` -> `cai2hcl`):** Runs an offline `terraform plan` on `export_config`, converts it to `roundtrip_assets`, converts those back to `roundtrip_config`, and confirms `roundtrip_config` matches `export_config` (if the HCL text differs, it re-exports `roundtrip_config` and compares the resulting CAI assets against `roundtrip_assets`).
1. **Step 3 (asset metadata):** Compares non-`data` fields between `export_assets` and `roundtrip_assets`.

When `WRITE_FILES` is set to any non-empty value, running a test writes step artifacts under `test/services/<product>/` (with `/` in test names replaced by `_`) and caches downloaded nightly metadata under `test_meta/` at the TGC repository root:

| File | Content | Stage |
| :--- | :--- | :--- |
| `<test>_step<N>.tf` | Original Terraform configuration (`raw_config`) | Input |
| `<test>_step<N>.json` | Exported CAI assets (`export_assets`) | Input to `cai2hcl` |
| `<test>_step<N>_export.tf` | Converted Terraform configuration (`export_config`) | `cai2hcl` |
| `<test>_step<N>_roundtrip.json` | CAI assets (`roundtrip_assets`) converted from `export_config` | `tfplan2cai` |
| `<test>_step<N>_roundtrip.tf` | Final Terraform configuration (`roundtrip_config`) | `cai2hcl` |
| `<test>_step<N>_reexport.json` | Re-exported CAI assets (written only when `roundtrip_config` differs from `export_config`) | `tfplan2cai` |
| `test_meta/tests_metadata_YYYY-MM-DD.json` | Cached nightly metadata from GCS (at repo root) | Test lookup / audit |

To diagnose and fix failures, see [Troubleshoot TGC conversion]({{< ref "/convert/troubleshoot-tgc" >}}).

### 4. Open a pull request

Follow [Create a pull request]({{< ref "/code-review/create-pr" >}}) (using the `tgc:` title prefix for TGC-only changes, for example `tgc: add <resource> conversion`). Use an empty `release-note:none` block when your PR does not change `google` or `google-beta` provider behavior (see [Write release notes]({{< ref "/code-review/release-notes" >}})).

Verify the TGC presubmit checks on your PR:

- **`terraform-google-conversion`** (GitHub Actions, `.github/workflows/unit-test-tgc.yml`): generates TGC and runs `make test` (skipped on `merge_group`). If it fails, reproduce locally with `make test-local`.
- **`terraform-google-conversion-test-integration`** (Cloud Build status): runs `make test-integration` when relevant Go files change. If it fails, reproduce locally with `make test-integration-local`.
