---
title: "Validation"
weight: 50
---

# Validation

There are a number of ways to add client-side validation to resources. The benefit of client-side validation is that errors can be surfaced at plan time, instead of partway through a (potentially very long) apply process, allowing for faster iteration. However, the tradeoff is that client-side validation can get out of sync with server-side validation, creating additional maintenance burden for the provider and preventing users from accessing the latest features without upgrading.

Client-side validation is generally discouraged due to the low positive impact of an individual validation rule and outsized negative impact when client-side validation and API capabilities drift, requiring both provider changes and users to update. Client-side validation may be added in cases where it is extremely unlikely to change, covered below.

The following sections cover best practices for specific types of client-side validation.

## URL segments

If a resource URL looks like:

```
projects/{project}/folders/{folder}/resource/{resource_id}
```

Adding validation for the last part of the path (`resource_id`) may be safe if there are specific restrictions that aren't going to change, such as following an external RFC or other spec/standard. However, if the API was ever less restrictive (or becomes less restrictive later), resources created with other tools and then imported into Terraform may be impossible to actually manage with Terraform (without deleting & recreating them) because the ID which was valid in the API violates the more restrictive validation in the provider.

## Enum

API enums can be modeled either with strict enum validation (`type: Enum` in MMv1, or `TypeString` with `validation.StringInSlice` in handwritten resources) or as an unvalidated `String`. Strict validation surfaces invalid values at plan time and generates explicit value lists in documentation, whereas an unvalidated `String` stays forward-compatible when the API adds new values (avoiding a forced provider upgrade or broken imports).

Always use an unvalidated `String` for output-only fields (`output: true` in MMv1, or `Computed: true` without `Optional: true` in handwritten resources) — MMv1 rejects output-only `Enum` fields.

For configurable fields, use `Enum` (or `validation.StringInSlice`) when **either** condition holds:

1. **New values require new configuration settings:** Using a new enum value requires adding new schema fields or blocks — either on the same resource (e.g., a type discriminator paired with `oneof` config blocks) or on a related resource (e.g., a migration group's `migration_target_type` where a new target type requires new target-defaults fields on migrating VMs). Because users must upgrade the provider to configure the new capability anyway, strict validation adds plan-time safety without extra upgrade friction.
2. **The enum changes less frequently than yearly — unless it is an open-ended external version or catalog:** The value set represents a stable domain (e.g., `severity`: `LOW`, `MEDIUM`, `HIGH`, or fixed protocol/behavioral modes) where additions occur less than once a year, judged from API/proto history or domain semantics. **Exception:** even if updates occur less than yearly, use `String` for open-ended external versions or externally driven catalogs (such as Node.js, Ubuntu/Debian, Python, Kubernetes, or SQL/Postgres/MySQL versions) that inevitably grow on an external release cadence, unless a new value strictly requires new schema configuration settings.

Otherwise, use `String` without enum validation and document the possible values with a link to the API documentation in the field description so users do not only discover valid values mid-apply.

When using `Enum`:
- Omit `*_UNSPECIFIED` sentinel values from `enum_values`.
- Adding a custom `validation` block on an `Enum` overrides the default enum check, so any custom validator must re-check `enum_values` if needed.

## Inter-field relationships

[`conflicts`]({{< ref "/reference/field#conflicts" >}}), [`required_with`]({{< ref "/reference/field#required_with" >}}), [`exactly_one_of`]({{< ref "/reference/field#exactly_one_of" >}}), and [`at_least_one_of`]({{< ref "/reference/field#at_least_one_of" >}}) are often safe to add. However, if there is a chance that the API validation will relax in the future (such as two fields no longer being required together, or two fields no longer conflicting) it's better to not add the restriction in the first place.

## Immutable facts

It is safe to validate things that will definitely always be true about an API. For example, a `node_count` field will most likely always need to be non-negative. That is safe to validate. However, validating a max value for `node_count` may not be safe, because the API might increase the allowed values in the future.
