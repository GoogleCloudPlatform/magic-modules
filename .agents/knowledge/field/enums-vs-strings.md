---
name: enums-vs-strings
description: Model an API enum as Enum or String using config-coupling, <yearly churn, and external-version rules.
topics: [field]
task_types: [field-add, new-resource]
source: docs/content/best-practices/validation.md
status: certified
last_verified: 2026-12-03
---

# Enum vs. String

Canonical contributor doc: [`docs/content/best-practices/validation.md`](../../../docs/content/best-practices/validation.md).

**Trade-off:** `Enum` (or `validation.StringInSlice` in handwritten Go) buys plan-time validation and automatic docs, but locks the allowed values in the provider — new API values block users until they upgrade and break `terraform import` / refresh. `String` stays forward-compatible.

## Decision model

1. **Output-only fields -> always `String`** (`output: true` in MMv1 is invalid on `Enum`; `Computed`-only in handwritten Go).
2. **Configurable fields -> `Enum` (or `validation.StringInSlice`) if EITHER holds:**
   - **New values require new configuration settings:** Using a new value requires new schema fields/blocks on the same resource *or* a related resource (e.g., `vmmigration` `Group.migration_target_type`, where a new target type requires new target-defaults fields on `MigratingVm`). Users already need a provider upgrade to configure the new capability, so strict validation costs zero forward-compatibility.
   - **Changes less frequently than yearly, AND is NOT an open-ended external version/catalog:** Judge by API/proto history when available, or domain semantics when not (stable protocol/mode/behavioral enums -> `Enum`; expanding feature/tier/integration lists -> `String`). Do **not** use `Enum` for open-ended external versions or externally driven catalogs (e.g., Node.js, Ubuntu/Debian, Python, Kubernetes, SQL/Postgres/MySQL versions) even if they change less than yearly — unless a new value strictly requires new schema config settings.
3. **Otherwise -> `String`** (no enum validation).

## Examples

- `Enum`: `migration_target_type` (`MIGRATION_TARGET_TYPE_GCE`, `MIGRATION_TARGET_TYPE_DISKS` — new target types require new config on `MigratingVm`); `severity` (`LOW`, `MEDIUM`, `HIGH` — stable domain, < yearly change).
- `String`: `runtime` / `database_version` / `os_version` (`nodejs20`, `POSTGRES_15`, `UBUNTU_22_04` — external version); expanding catalogs of detectors/metrics/integrations that work without new schema fields.

```yaml
- name: 'severity'
  type: Enum
  enum_values:
    - 'LOW'
    - 'MEDIUM'
    - 'HIGH'
```

## Field rules

- **For `Enum`:** omit `*_UNSPECIFIED` from `enum_values` (proto 0/unset sentinel). A custom `validation` **overrides** default enum validation, so it must re-verify `enum_values` itself.
- **For `String`:** document the allowed values (or representative values) and include a link to the API docs in `description` so users aren't forced to discover valid values mid-apply.
