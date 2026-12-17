---
name: raw-config-access
description: Distinguish unset from explicit zero (`false`/`0`/`""`) via `GetRawConfigAt` and pointers when `send_empty_value` would override API defaults.
topics: [field]
task_types: [field-add, bug-fix]
source: mmv1/templates/terraform/custom_expand/modelarmor_template_data_residency_compliant.go.tmpl
status: draft
last_verified: 2026-12-17
---

# Raw config access (`GetRawConfigAt`) for explicit zero values

In Terraform Plugin SDKv2, `d.Get` and `d.GetOk` collapse "unset in config" and "explicitly set to the type's zero value" (`false`, `0`, `""`). Usually `send_empty_value: true` is enough, **except** when sending a zero value on every unset resource would override a non-zero or conditional API default (for instance an `Optional + Computed` field whose API default depends on resource age or tier).

## When `send_empty_value: true` is the wrong tool

- **Use `send_empty_value: true`** when an unset field should behave identically to `false`/`0` or when `default_from_api: true` / `Schema` guarantees unset doesn't emit a bogus zero.
- **Use `GetRawConfigAt` in a `custom_expand` template** when the API needs:
  - explicit `false` / `0` / `""` sent when the user wrote it in HCL, **and**
  - the field **omitted** from the JSON payload when the user left it out.

## Pattern

1. **Type-assert to `*schema.ResourceData` inside a non-TGC template guard**, because `TerraformResourceData` in `terraform-google-conversion` does not expose `GetRawConfigAt` (and keep `custom_expand` compiling for TGC):

```go
{{- if not (contains $.ResourceMetadata.ProductMetadata.Compiler "terraformgoogleconversion") }}
if rd, ok := d.(*schema.ResourceData); ok {
	path := cty.GetAttrPath("{{ underscore $.Name }}")
	// For a nested block field, chain attributes and block index:
	// path := cty.GetAttrPath("parent_block").IndexInt(0).GetAttr("{{ underscore $.Name }}")
	if val, _ := rd.GetRawConfigAt(path); !val.IsNull() && val.IsKnown() {
		f := false // or explicit zero value pointer
		return &f, nil
	}
}
{{- end }}
return nil, nil
```

2. **Return a pointer (`*bool`, `*int`, etc.) for explicit zero values**: MMv1's `isEmptyValue` treats a non-nil pointer as non-empty, so `&f` (`*false`) is serialized while `nil` omits the field from the request body.
3. **Skip custom code when `default_from_api` + `send_empty_value` suffices** — raw config inspection adds complexity (and diverges from TGC) and should only be used when the API genuinely distinguishes "omitted" from "explicit zero" and `send_empty_value` alone would send unwanted zeros.

## Precedents

- `mmv1/templates/terraform/custom_expand/modelarmor_template_data_residency_compliant.go.tmpl`
- `mmv1/templates/terraform/custom_expand/compute_backend_service_cdn_policy_ttl.go.tmpl`
- `tpgresource.GetRawConfigAttributeAsString` in `mmv1/third_party/terraform/tpgresource/utils.go`
