---
name: enums-vs-strings
description: Model an API enum as Enum (strict, plan-time) or String (forward-compatible) - the deliberate trade-off.
topics: [field]
task_types: [field-add, new-resource]
source: docs/content/best-practices/validation.md + the schema-review skill's original trade-off note
status: draft
last_verified: 2026-12-03
---

# Enum vs. String

Canonical doc: [`docs/content/best-practices/validation.md`](../../../docs/content/best-practices/validation.md).

Trade-off: `Enum` (or handwritten `validation.StringInSlice`) gives plan-time validation and generated value docs, but new API values block users until they upgrade the provider. `String` stays forward-compatible.

- Use `String` (no enum validation) for output-only fields, or when neither `Enum` rule below holds.
- Use `Enum` for configurable fields when either holds:
  1. New values require new configuration settings (on this resource or a related one, e.g., `migration_target_type` needing new config on `MigratingVm`) — a provider upgrade is already required.
  2. Values change less frequently than once a year (judged by API history or domain semantics, e.g., `severity`), unless it is an open-ended external version or catalog (e.g., Node.js, Ubuntu/Debian, SQL versions).

```yaml
- name: 'severity'
  type: Enum
  enum_values: ['LOW', 'MEDIUM', 'HIGH']
```

Rules:
- For `Enum`: omit `*_UNSPECIFIED` (likewise on handwritten `Optional: true, Computed: true` `TypeString` fields using `validation.StringInSlice` without diff suppression, unless the API persists it as a distinct user-settable value); custom `validation` overrides the default enum check.
- For `Enum` (or `Array` of `Enum`): do not manually write `Possible values:` in `description:` — Magic Modules appends `enum_values` automatically to schema and website docs.
- For `String`: list values and link API docs in `description`.
