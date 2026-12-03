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

Canonical doc: [`docs/content/best-practices/validation.md`](../../../docs/content/best-practices/validation.md).

**Trade-off:** `Enum` (or handwritten `validation.StringInSlice`) gives plan-time validation and generated value docs, but new API values block users until upgrade and break `import`. `String` stays forward-compatible.

- **Use `String`** (no enum validation) for output-only fields, or when neither `Enum` rule below holds.
- **Use `Enum`** for configurable fields when **either** holds:
  1. **New values require new configuration settings** (on this resource or a related one, e.g., `migration_target_type` needing new config on `MigratingVm`) — a provider upgrade is already required.
  2. **Changes less than yearly** (judged by API history or domain semantics, e.g., `severity`), **unless** it is an open-ended external version or catalog (e.g., Node.js, Ubuntu/Debian, SQL versions).

```yaml
- name: 'severity'
  type: Enum
  enum_values: ['LOW', 'MEDIUM', 'HIGH']
```

**Rules:**
- **Enum:** omit `*_UNSPECIFIED`; custom `validation` overrides the default enum check.
- **String:** list values and link API docs in `description`.
