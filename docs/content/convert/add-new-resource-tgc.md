---
title: "Add TGC conversion"
weight: 20
---

# Add TGC conversion

{{< hint warning >}}
This method of adding TGC support is currently experimental and not officially supported. We recommend this path only for core contributors.
{{< /hint >}}

`terraform-google-conversion` (TGC) converts locally in memory between Terraform plans and Cloud Asset Inventory (CAI) assets (`tfplan2cai` and `cai2hcl`). It supports only GCP resources available in both the [Terraform `google` provider](https://registry.terraform.io/providers/hashicorp/google/latest/docs) and CAI's [supported asset types](https://cloud.google.com/asset-inventory/docs/asset-types).

## Scope and invariants

- **Target TGC Next only:** Put handwritten converters and templates under `mmv1/third_party/tgc_next/` and `mmv1/templates/tgc_next/`, not the legacy `mmv1/third_party/tgc/` or `mmv1/third_party/cai2hcl/` directories.
- **Do not weaken `google` or `google-beta` to fix TGC:** Do not alter a resource's Terraform schema, add `ignore_read_extra` to a sample, or toggle `exclude_test` on a sample solely for TGC. Use `tgc_skip_test` on a sample, `tgc_tests` (`name` and `skip`) for handwritten tests, or `{{- if not $.ProductMetadata.IsTgcCompiler }}` (or `$.IsTgcCompiler` / `$.ResourceMetadata.ProductMetadata.IsTgcCompiler`) when a shared template pulls in provider-only code.
- **Verify CAI omissions before ignoring fields:** Only set `is_missing_in_cai: true` after confirming the field is absent from the recorded CAI JSON and `test_meta/tests_metadata_*.json` (parent and child assets—such as `container.googleapis.com/Cluster` and `container.googleapis.com/NodePool`—do not always export the same fields). Note subtype-only omissions in an adjacent comment as temporary.
- **Skip state-gated fields in handwritten `cai2hcl`:** Only flatten fields the standard provider unconditionally populates from the API response—not fields gated on `d.GetOk(...)` in state/config.

## Add or extend a resource

TGC YAML options are documented on `TGCResource` (`mmv1/api/resource.go`), `CustomCode` (`mmv1/api/resource/custom_code.go`), `Type` (`mmv1/api/type.go`), and `Sample` (`mmv1/api/resource/sample.go`); converter templates live under `mmv1/templates/tgc_next/`.

- **MMv1-generated (preferred):** Set `include_in_tgc_next: true` at the top level of `mmv1/products/<product>/<Resource>.yaml`.
  - `cai_asset_name_format` (and `cai2hcl_name_format` when only `cai2hcl` URL parsing differs) must omit the `//<service>/` prefix and should not be set when matching `id_format`.
  - `cai_resource_kind` overrides `<service>/<kind>` when CAI differs from `api_resource_type_kind`/`name`. Give resources sharing one CAI asset type the same effective kind so `FindIdentityParams` routes by URL path (or add a branch in `mmv1/templates/tgc_next/cai2hcl/convert_resource.go.tmpl` when only payload data differs, as with `compute.googleapis.com/SslCertificate`).
  - During `cai2hcl`, `d` is an empty `schema.ResourceData` with no Terraform state. `custom_code.tgc_decoder` runs **before** `custom_code.decoder` and property flatteners: mutate `res` rather than calling `d.Set(...)` (only write `hclData` directly for fields flatteners do not overwrite, such as `url_param_only` or `tgc_ignore_read`). When CAI omits a required string that cannot be derived from another field, `"unknown"` is the convention.
  - Because `tfplan2cai` runs with `Offline: true` and `cai2hcl` has no state, use `custom_code.tgc_ignore_terraform_decoder` / `custom_code.tgc_ignore_terraform_encoder` (resource-level) or `tgc_ignore_terraform_custom_flatten` / `custom_tgc_expand` / `custom_tgc_flatten` (property-level) when shared provider hooks make API calls, call `d.Get(...)`, or wrap payloads differently from CAI.
- **Handwritten:** Keep a YAML stub with `exclude_resource: true` and `include_in_tgc_next: true` for test generation and `is_missing_in_cai` (see `mmv1/products/container/Cluster.yaml`), add `<resource>.go`, `<resource>_tfplan2cai.go`, and `<resource>_cai2hcl.go` under `mmv1/third_party/tgc_next/pkg/services/<product>/` following [`resourcemanager/`](https://github.com/GoogleCloudPlatform/magic-modules/tree/main/mmv1/third_party/tgc_next/pkg/services/resourcemanager), and register both converters under `START handwritten resources` in `mmv1/templates/tgc_next/tfplan2cai/resource_converters.go.tmpl` and `mmv1/templates/tgc_next/cai2hcl/resource_converters.go.tmpl`. In `*_tfplan2cai.go`, use `ForceSendFields` or empty struct pointers (for example, `&container.CostManagementConfig{}`) rather than `nil` when CAI expects explicit zero values, `{}`, or default enums on roundtrip.

## Generate, build, and test

1. **Generate and build:** Pass an **absolute** `OUTPUT_PATH` (the `tgc` target runs `cd mmv1` first):
   ```bash
   # From magic-modules root
   make clean-tgc OUTPUT_PATH="/abs/path/to/terraform-google-conversion" # optional
   make tgc OUTPUT_PATH="/abs/path/to/terraform-google-conversion"

   # From terraform-google-conversion root
   make mod-clean && make build
   ```
1. **Prerequisites for tests:** Ensure your Go setup matches [Before you begin]({{< ref "/develop/generate-providers#before-you-begin" >}}) and [Set up your development environment]({{< ref "/develop/set-up-dev-environment" >}}), request read access to the `cai_assets_metadata` GCS bucket, and set `export WRITE_FILES=true` when debugging integration tests.
1. **Run tests:** Prefer `make test-local` and `make test-integration-local` over raw `go test`—they run `mod-clean` and configure `TF_CLI_CONFIG_FILE` (`tf-dev-override.tfrc`). Always include the `./` prefix on `TESTPATH`; run top-level `TestAcc<Resource>` for new resources, or `ParentTest/SubTest` for a single subtest:
   ```bash
   make test-local
   make test-integration-local TESTPATH=./test/services/alloydb TESTARGS='-run=TestAccAlloydbBackup'
   ```

### Test discovery and skipping

TGC populates `test/services/<product>/<resource>_generated_test.go` from explicit `tgc_tests` entries, non-`exclude_test` `samples` (honoring `tgc_skip_test`; see [Samples reference]({{< ref "/reference/sample" >}})), and `func (TestAcc[^(]+)` functions in `mmv1/third_party/terraform/services/<product>/resource_<product>_<resource>_test.go(.tmpl)` (plus prefix-matched `TestAcc<Product><Resource>` functions in that directory).

- Handwritten `t.Run(...)` subtests and lowercase `testAcc...` helpers are not matched automatically; list their `ParentTest/<subtest>` names explicitly under `tgc_tests` (confirming exact keys in `test_meta/tests_metadata_*.json`).
- Skip a handwritten test for TGC only by adding an entry with `name` and `skip` under `tgc_tests` (it will not be duplicated).

### Round-trip validation and `WRITE_FILES` outputs

Each integration test verifies: (1) every non-ignored field in `raw_config` appears in `export_config` (`cai2hcl`), (2) an offline `terraform plan` on `export_config` round-trips through `tfplan2cai` → `cai2hcl` to match `export_config` (falling back to comparing re-exported CAI assets), and (3) non-`data` fields match between `export_assets` and `roundtrip_assets`.

With `WRITE_FILES=true`, step artifacts are written under `test/services/<product>/` (`/` replaced by `_`) and cached GCS metadata is written at the repo root:

| File | Content | Stage |
| :--- | :--- | :--- |
| `<test>_step<N>.tf` | Original Terraform config (`raw_config`) | Input |
| `<test>_step<N>.json` | Exported CAI assets (`export_assets`) | Input to `cai2hcl` |
| `<test>_step<N>_export.tf` | Converted Terraform config (`export_config`) | `cai2hcl` |
| `<test>_step<N>_roundtrip.json` | CAI assets (`roundtrip_assets`) converted from `export_config` | `tfplan2cai` |
| `<test>_step<N>_roundtrip.tf` | Final Terraform config (`roundtrip_config`) | `cai2hcl` |
| `<test>_step<N>_reexport.json` | Re-exported CAI assets (only when `roundtrip_config` differs from `export_config`) | `tfplan2cai` |
| `test_meta/tests_metadata_YYYY-MM-DD.json` | Cached nightly metadata from GCS (at repo root) | Test lookup / audit |

## CI checks

Follow [Create a pull request]({{< ref "/code-review/create-pr" >}}) (using the `tgc:` title prefix for TGC-only changes) and check:

- **`terraform-google-conversion`** (`.github/workflows/unit-test-tgc.yml`): runs `make test` (skipped on `merge_group`).
- **`terraform-google-conversion-test-integration`** (Cloud Build status): runs `make test-integration` when relevant Go files change.
