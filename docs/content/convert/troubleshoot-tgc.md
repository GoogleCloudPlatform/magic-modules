---
title: "Troubleshoot TGC conversion"
weight: 30
---

# Troubleshoot TGC conversion

Use this guide to diagnose and fix build and integration test failures in TGC Next (`terraform-google-conversion`). Before applying any fix, review the [editing boundaries]({{< ref "/convert/add-new-resource-tgc#editing-boundaries" >}}) so changes do not alter `google` or `google-beta` provider behavior.

## Trace failures backwards

When an integration test fails, re-run it with `WRITE_FILES=true` and trace the failing field backwards through the files under `test/services/<product>/` rather than guessing from the final error message:

1. **`<test>_step<N>_roundtrip.tf`:** Confirm the field is missing or wrong in the final HCL.
1. **`<test>_step<N>_roundtrip.json`:** Inspect `resource.data`. If the field is missing here (while present in `_export.tf`), `tfplan2cai` (an encoder or expander) dropped or reshaped it.
1. **`<test>_step<N>_export.tf`:** If the field is missing or wrong here (while present in `.json`), `cai2hcl` (a decoder, flattener, or URL parameter extractor) dropped or changed it.
1. **`<test>_step<N>.json`:** Confirm whether CAI exported the field. If it is absent here, also search `test_meta/tests_metadata_*.json` at the TGC repo root to check whether other tests or runs for the same resource include it before concluding it is missing in CAI.

## TGC YAML overrides at a glance

| Property | Location in `<Resource>.yaml` | Purpose |
| :--- | :--- | :--- |
| `include_in_tgc_next` | Resource (top level) | Opts the resource into TGC Next (pair with `exclude_resource: true` for handwritten converters). |
| `cai_resource_kind` | Resource (top level) | Overrides the CAI asset type suffix (defaults to `api_resource_type_kind`, then `name`). |
| `cai_asset_name_format` | Resource (top level) | Overrides the path after `//<service>/` for asset naming (defaults to `id_format`). |
| `cai2hcl_name_format` | Resource (top level) | Overrides the path after `//<service>/` during `cai2hcl` URL parameter extraction only. |
| `tgc_tests` | Resource (top level) | Lists explicit `TestAcc...` tests (`name`, optional `skip`) or skips discovered handwritten tests. |
| `custom_code.tgc_decoder` | Resource `custom_code` | Custom template under `mmv1/templates/tgc_next/decoders/` run during `cai2hcl`. |
| `custom_code.tgc_encoder` | Resource `custom_code` | Custom template under `mmv1/templates/tgc_next/encoders/` run during `tfplan2cai`. |
| `custom_code.tgc_ignore_terraform_decoder` | Resource `custom_code` | Skips `custom_code.decoder` during `cai2hcl`. |
| `custom_code.tgc_ignore_terraform_encoder` | Resource `custom_code` | Skips `custom_code.encoder` during `tfplan2cai`. |
| `is_missing_in_cai` | Property | Excludes a field genuinely absent from CAI from integration-test comparison. |
| `tgc_ignore_terraform_custom_flatten` | Property | Skips the field's `custom_flatten` during `cai2hcl` and uses the default flattener. |
| `custom_tgc_flatten` | Property | Custom flattener template under `mmv1/templates/tgc_next/custom_flatten/`. |
| `custom_tgc_expand` | Property | Custom expander template under `mmv1/templates/tgc_next/custom_expand/`. |
| `tgc_ignore_read` | Property | Omits the field from `cai2hcl` flattening. |
| `tgc_skip_test` | Sample (`samples[]`) | Skips the generated TGC test for that sample with a reason/issue link. |

### Hook execution order and `d`

- During `cai2hcl`, `d` is an empty `schema.ResourceData` with no Terraform state. Do not call `d.Set(...)` in `custom_code.tgc_decoder`; instead, mutate and return `res, hclData, nil`. Because `tgc_decoder` runs **before** `custom_code.decoder` and property flatteners, mutate `res` for normal fields—only write to `hclData` directly for fields flatteners do not overwrite (such as `url_param_only` or `tgc_ignore_read` fields).
- During `tfplan2cai`, `custom_code.tgc_encoder` runs **after** `custom_code.encoder` (unless `tgc_ignore_terraform_encoder: true`) and returns `obj, nil`.

## Common failures

### Build failures

- **Shared template uses a package or helper unavailable in TGC:** Guard only the TGC-incompatible lines in the shared template under `mmv1/templates/terraform/` with `IsTgcCompiler` (using `$.ProductMetadata.IsTgcCompiler`, `$.ResourceMetadata.ProductMetadata.IsTgcCompiler`, or `$.IsTgcCompiler` depending on template context; see [Add custom resource code]({{< ref "/develop/custom-code" >}})):
  ```go
  {{- if not $.ProductMetadata.IsTgcCompiler }}
  // Standard provider-only code.
  {{- end }}
  ```
- **Undefined function from a shared service utility file** (for example, `mmv1/third_party/terraform/services/<product>/<product>_utils.go`): Register the file in `CopyCommonFiles` (for plain `.go` files) or `CompileCommonFiles` (for `.go.tmpl` files) in `mmv1/provider/terraform_tgc_next.go`.
- **Missing standard-library import in generated TGC code:** Add the import and a blank-identifier reference (such as `_ = json.Unmarshal`) to the corresponding template in `mmv1/templates/tgc_next/` so unused-import checks and `goimports` preserve it.

### Resource-level conversion failures

- **Conflicting fields in HCL** (`only one of ... can be specified`): CAI returned multiple mutually exclusive fields (for example, both `nextHopIlb` and `nextHopIp`). Add `custom_code.tgc_decoder` and `delete(res, ...)` the lower-priority key(s) when the higher-priority key is present.
- **Missing required field or group constraint** (`At least 1 ... blocks are required`, `one of ... must be specified`, `required field is not set`): CAI omitted a required or sensitive field (or `cai2hcl` dropped an empty block). Add `custom_code.tgc_decoder` to derive it from another field when available, or inject minimal placeholder values when CAI cannot supply it:
  - String: `"unknown"`
  - Integer: `0`
  - Boolean: `false`
  - Object/map: `map[string]interface{}{}`
  - For `required_with` groups, populate **all** interdependent fields conditionally when any member or trigger field is present.
  - For `exactly_one_of` groups, unset lower-priority keys if multiple are set, or inject the preferred placeholder if none are set.
- **Field dropped or wrapped in an API envelope during `tfplan2cai`:** When the standard provider's `custom_code.encoder` wraps the payload differently from CAI (for example, `cloudasset` feeds wrapping fields under `feed`) or strips a field, set `custom_code.tgc_ignore_terraform_encoder: true`. Add `custom_code.tgc_encoder` if custom reshaping is still needed.
- **Standard decoder fails in `cai2hcl`** (for example, `undefined: tpgresource.ParseImportId`, `client is nil` from an API call, or errors from `d.Get(...)`): Set `custom_code.tgc_ignore_terraform_decoder: true`.

### Field-level conversion failures

- **`custom_flatten` drops a field or panics in `cai2hcl`:** Because `d` has no Terraform state, `d.Get(...)` returns zero values (which can also cause `one of ... must be specified` errors on roundtrip if an empty field is dropped). Set `tgc_ignore_terraform_custom_flatten: true` on the field, or supply `custom_tgc_flatten` (or reshape in `custom_code.tgc_decoder`).
- **`custom_expand` makes live API calls during `tfplan2cai`** (404 or offline error): Integration tests run `tfplan2cai` with `Offline: true`. Override the field with `custom_tgc_expand`, or branch on `IsTgcCompiler` in the shared expander.
- **Field missing in `<test>_step<N>.json`:** Confirm the field is absent from the recorded JSON and across `test_meta/tests_metadata_*.json` (never set `is_missing_in_cai: true` as a shortcut when CAI actually returns the field). When genuinely absent from CAI, add `is_missing_in_cai: true` on the property with a comment explaining the omission. If a field is absent only for a specific subtype or test case, note in the comment that `is_missing_in_cai: true` is a temporary workaround.

### Asset name and routing failures

- **Missing required `url_param_only` field in `_export.tf`:** `id_format` (for example, `{{name}}`) does not contain the parameter. Set `cai_asset_name_format` **without** the `//<service>/` prefix (or `cai2hcl_name_format` if only `cai2hcl` parsing differs).
- **`resource X is supported in either tfplan2cai or cai2hcl within tgc, but not in both`:** The resource's computed `CaiAssetType()` (`<service>/<cai_resource_kind>`) does not match the `type` on the recorded CAI asset. Set `cai_resource_kind` to the exact kind emitted by CAI.
- **Wrong converter selected or `panic: runtime error: slice bounds out of range` in `ParseUrlParamValuesFromAssetName`:** When multiple Terraform resources share one CAI asset type (for example, zonal and regional variants), give them the same effective `cai_resource_kind` so `FindIdentityParams` routes them by distinct URL path segments (falling back to `import_format` on collision). If they share both the asset type and URL shape and differ only by payload data (for example, `compute.googleapis.com/SslCertificate` checking `asset.Resource.Data["type"] == "MANAGED"`), add an explicit branch in `mmv1/templates/tgc_next/cai2hcl/convert_resource.go.tmpl`.

### Handwritten resource failures

- **`unsupported attribute` when unmarshaling JSON to `cty.Value`:** The field is missing from the TGC schema in `<resource>.go`, or `make tgc` ran with a relative `OUTPUT_PATH` (writing generated files elsewhere).
- **`Value for unconfigurable attribute`:** Remove the `Computed`-only (read-only) field from `hclData` in `<resource>_cai2hcl.go`.
- **`Missing required argument` inside a nested block (dropped by `omitempty`):** In `<resource>_cai2hcl.go`, default missing required fields (such as `enabled = false` or `security_group = ""`) when the block is present as `{}`. In `<resource>_tfplan2cai.go`, add `ForceSendFields` when zero values must survive JSON marshaling, or return an empty struct pointer (`&pkg.Block{}`) instead of `nil` when CAI represents the disabled/absent state as `{}`.
- **Rejected `*_UNSPECIFIED` enum in HCL or missing default enum in CAI:** Return `nil` in `<resource>_cai2hcl.go` when CAI holds an unspecified enum rejected by the Terraform schema; emit the expected default enum (or empty struct pointer) in `<resource>_tfplan2cai.go` when CAI expects it instead of `nil`.
- **Missing field caused by `nil` map comparison:** Replace `m["k"] != ""` with `if v, ok := m["k"].(string); ok && v != ""` in `<resource>_cai2hcl.go`.

### Test discovery failures

- **`No TGC tests generated for resource <Name>`:** All samples have `exclude_test: true` and no handwritten `TestAcc*` test matched. Check whether the handwritten test file is named `resource_<product>_<resource>_test.go` (or `.tmpl`), or whether tests are lowercase `testAcc...` helpers—if so, add explicit `tgc_tests` entries (or add a testable sample).
- **`test steps are unavailable`:** The entry in `tgc_tests` refers to a parent test (or mismatched name) rather than its `t.Run` subtest. Use `ParentTest/<subtest>` and confirm the exact key exists in `test_meta/tests_metadata_*.json`.
