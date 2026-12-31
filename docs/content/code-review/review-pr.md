---
title: "Review a pull request"
weight: 20
aliases:
  - /contribute/review-pr
---

# Review a pull request

This page provides guidelines for reviewing a Magic Modules pull request (PR).

> The key words **MUST**, **MUST NOT**, **SHOULD**, **SHOULD NOT**, and **MAY** in this document are to be interpreted as described in [RFC 2119](https://www.ietf.org/rfc/rfc2119.txt): **MUST** and **MUST NOT** are blocking requirements unless an explicit exemption applies; **SHOULD** and **SHOULD NOT** are defaults that require a documented justification to deviate from; **MAY** indicates optional, non-blocking guidance.

Google-driven changes MUST have a service team engineer review changes prior
to review by repository maintainers. For community members, this is not required.

Apply these criteria—and current `main` standards—to newly added or modified
lines, even when untouched lines follow older conventions. For user-facing
schema surface (naming, block shape, reference formats), changes SHOULD follow
local precedent in the same resource or product for consistency.

## Review

1. Read the PR description to understand the context. The PR MUST either:
   * link to a GitHub issue or an internal bug:
      * if none is linked, reviewers SHOULD check the [issue tracker](https://github.com/hashicorp/terraform-provider-google/issues) to see whether the feature has already been requested and add any matching issues to the description.
      * the PR SHOULD use `"Fixes {github_issue_link}"` when an external issue is available so it will [auto-close the issue](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/linking-a-pull-request-to-an-issue) when merged; contributors MAY skip creating a new external issue solely for this purpose.
   * establish clear context itself via title or description.
2. If the PR adds a new resource, that resource MUST NOT already exist in the [GA provider](https://github.com/hashicorp/terraform-provider-google) or [beta provider](https://github.com/hashicorp/terraform-provider-google-beta).
1. Read through all the changes in the PR, generated code in the downstreams, and the API documentation:
   1. the resource schema added in the PR MUST match the API structure (unless matching local precedent in the resource or product).
   1. features MUST be added in the correct version:
      * features only available in beta MUST NOT be included in the GA `google` provider.
      * features added to the GA provider MUST also be included in the beta provider — beta MUST remain a strict superset of GA.
   1. the PR MUST NOT introduce [breaking changes]({{< ref "/breaking-changes/make-a-breaking-change" >}}) without a valid justification (maintainers MUST add the `override-breaking-change` label when a valid justification applies).
      * remember to check for changes in default behaviour like changing the flags on delete!
   1. if the PR uses `"Fixes"` for a linked issue, the change MUST **fully** resolve that issue; otherwise, it MUST use `"Part of"` instead.
   1. API enum fields MUST follow the [Enum vs. String guidance]({{< ref "/best-practices/validation#enum" >}}) (use `Enum` for configurable fields when values gate sibling config or change less than yearly, omitting `*_UNSPECIFIED`; otherwise—and always for output-only fields—use `String` and link to the API documentation in `description`).
   1. MMv1 field descriptions MUST NOT include redundant leading `Optional.`, `Required.`, or `Output only.` prefixes (see [field reference]({{< ref "/reference/field#description" >}})).
1. Check the tests added/modified:
   1. all configurable fields added or updated in the PR MUST satisfy [exhaustive acceptance testing]({{< ref "/test/exhaustive-testing" >}}) (`SET`, in-place `MODIFY` with `ConfigPlanChecks` verifying `plancheck.ResourceActionUpdate`, and `UNSET`—including both `true` and `false` for mutable booleans—while respecting the documented exemptions for `Required`, `Optional+Computed` / `default_from_api`, `ForceNew`, and non-updatable resources).
      * Computed-only (`output: true`) fields SHOULD NOT add new acceptance tests unless an exception in [write tests]({{< ref "/test/test#add-an-acceptance-test" >}}) applies.
   1. for MMv1 resources, new tests SHOULD use multi-step [samples]({{< ref "/reference/sample" >}}) rather than unnecessary net-new handwritten `*_test.go` tests (exempt when dynamic logic or custom Go `Check` functions are required), and handwritten test config helpers MUST accept only `context map[string]interface{}` (see [exhaustive acceptance testing]({{< ref "/test/exhaustive-testing" >}})).
   1. all resources in acceptance tests MUST use a `tf-test` or `tf_test` prefix in their primary ID field, and MMv1 `resource_id_vars` values MUST NOT repeat a `tf-test-` or `tf_test_` prefix (MMv1 prepends it automatically).
   1. all handwritten test `Config` steps MUST include `ImportState` steps following them (unless the resource does not support import).
   1. handwritten Go tests MUST use `acctest.Sleep` (or `acctest.SleepTestCheckFunc`) rather than `time.Sleep` so sleeps remain VCR-safe.
   1. all related tests MUST pass against the GA (`google`) provider for resources and fields promoted from beta to GA, and SHOULD be run locally against `google` for new GA resources and fields when `google` and `google-beta` use different API endpoints or different provider code for the change (exempt when test dependencies are beta-only and the generated `google` schema still targets GA).
      > [!NOTE]
      > Note:
      > Presubmit VCR tests run only against `google-beta`. Local acceptance testing against `google` is required for promoted GA features and recommended for new GA features when GA and beta endpoints or provider code differ. For new GA features where both share the same API endpoint and provider code for the change, `google-beta` VCR already exercises that path.
   1. newly added or modified diff suppress functions MUST be covered by at least one unit test.
   1. newly added unit tests SHOULD exercise behavior owned by the package under test, rather than declarative schema metadata, shared helpers with static arguments, thin stdlib/library wrappers, or static mirrors (see [Add unit tests]({{< ref "/test/test#add-unit-tests" >}})).
   1. the linked issue (if any) SHOULD be covered by at least one test that reproduces the issue:
      * for example, a bugfix SHOULD test the bug—via an acceptance test, or a unit test when fixing custom Go logic (or explain why testing is not feasible in the description, including manual results when possible), rather than adding schema or mock-CRUD unit tests for YAML-only fixes—and an enhancement SHOULD test the new behaviour(s).
   1. all related PR presubmit tests MUST pass before merge, including:
      * terraform-provider-breaking-change-test
      * terraform-provider-google-build-and-unit-tests
      * terraform-provider-google-beta-build-and-unit-tests
      * VCR-test
      > [!NOTE]
      > Note:
      > Some acceptance tests may be skipped in VCR and manual testing is required.
   1. tests MUST NOT be disabled or weakened without justification, and every added or modified `ignore_read` entry, as well as every non-standard `ignore_read_extra` or `ImportStateVerifyIgnore` entry, MUST have an adjacent comment explaining the real API behavior that requires it (updating existing comments whenever new non-standard ignored fields are added).
      * Standard import-ignore entries (and their handwritten equivalents) are exempt from this comment requirement: non-authoritative `labels`, `terraform_labels`, and `annotations`; `url_param_only` parameters; `ResourceRef` fields; client-side and `virtual_fields` entries such as Terraform-only `deletion_protection` or `deletion_policy`; and fields already marked `ignore_read: true` with a justifying comment on the schema.
      * For `output: true` fields whose values genuinely change server-side without user changes to this resource's configuration, PRs SHOULD use [`volatile: true`]({{< ref "/reference/field#volatile" >}}) (no comment required) rather than `ignore_read_extra`, and overlapping `ignore_read_extra` entries fail validation and MUST be removed. `volatile: true` MUST NOT be used for read/flattener bugs or deterministic outputs (having `output: true` or a name like `etag`/`update_time` alone is not proof of volatility).
   1. PRs MUST NOT modify unrelated preexisting tests or samples (for example, to work around preexisting flakes), and SHOULD NOT modify a significant number of preexisting tests (changing old tests often indicates a backwards-incompatible change).
1. Check documentation:
   1. resource-level and field-level documentation MUST be generated cleanly for MMv1-based resources.
   1. documentation MUST be added or updated manually for handwritten resources.
1. Release notes MUST capture all user-visible changes in the PR and follow the guidance in [write release notes]({{< ref "release-notes" >}}) before merging the PR.

If any of these steps are impossible, reviewers MUST clearly explain that in a comment on the PR or in a summary before handing off to a maintainer for final review.

## Non-blocking feedback

Reviewers MUST NOT block a PR on subjective preferences or untouched legacy
code. Reviewers MAY leave non-blocking notes for:

- Subjective naming, wording, or minor documentation and release-note polish.
- Preexisting issues on untouched lines (for example, legacy field description
  prefixes on fields the PR did not add or modify).
- Optional refactoring of existing valid handwritten test helpers (for example,
  consolidating helpers that already accept only `context map[string]interface{}`
  into a single `acctest.Nprintf` template).
- Open design trade-offs where valid active precedents exist on `main`.

## Special cases

Reviewers MAY request additional scrutiny and/or multiple reviewers for the following types of PRs:

- DCL to MMv1 migrations
- Adding multi-actor fields (fields whose values can be altered as a side effect of changes made to a different resource)