---
title: "Review a pull request"
weight: 20
aliases:
  - /contribute/review-pr
---

# Review a pull request

This page provides guidelines for reviewing a Magic Modules pull request (PR).

Google-driven changes must have a service team engineer review changes prior
to review by repository maintainers. For community members, this is not required.

## Review

1. Read the PR description to understand the context and ensure the PR either
   * is linked to a GitHub issue or an internal bug
      * if not, check the [issue tracker](https://github.com/hashicorp/terraform-provider-google/issues) to see whether the feature has already been requested and add the issues in the description, if any.
      * "Fixes {github_issue_link}" is preferred if an external issue is available because it will [auto-close the issue](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/linking-a-pull-request-to-an-issue) when the PR is merged. However, there's no need to create an external issue solely for this purpose.
   * establishes clear context itself via title or description.
2. If the PR adds any new resource, ensure that the resource does not already exist in the [GA provider](https://github.com/hashicorp/terraform-provider-google) or [beta provider](https://github.com/hashicorp/terraform-provider-google-beta)
1. Read through all the changes in the PR, generated code in the downstreams and the API documentation to ensure that:
   1. the resource schema added in the PR matches the API structure.
   1. the features are added in the correct version
      * features only available in beta are not included in the GA google provider.
      * features added to the GA provider are also included in the beta provider -- beta should be a strict superset of GA.
   1. no [breaking changes]({{< ref "/breaking-changes/make-a-breaking-change" >}}) are introduced without a valid justification. Add the `override-breaking-change` label if there is a valid justification.
      * remember to check for changes in default behaviour like changing the flags on delete! 
   1. verify the change **fully** resolves the linked issues, if any. If it does not, change the "Fixes" message to "Part of".
   1. API enum fields follow the [Enum vs. String guidance]({{< ref "/best-practices/validation#enum" >}}) (use `Enum` for configurable fields when values gate sibling config or change less than yearly, omitting `*_UNSPECIFIED`; otherwise—and always for output-only fields—use `String` and link to the API documentation in `description`).
   1. MMv1 field descriptions omit redundant leading `Optional.`, `Required.`, and `Output only.` prefixes (see [field reference]({{< ref "/reference/field#description" >}})).
1. Check the tests added/modified to ensure that:
   1. all configurable fields added or updated in the PR satisfy [exhaustive acceptance testing]({{< ref "/test/exhaustive-testing" >}}) (`SET`, in-place `MODIFY` with `ConfigPlanChecks` verifying `plancheck.ResourceActionUpdate`, and `UNSET`—including both `true` and `false` for mutable booleans—while respecting the documented exemptions for `Required`, `Optional+Computed` / `default_from_api`, `ForceNew`, and non-updatable resources).
      * Computed-only (`output: true`) fields generally do not need new acceptance tests; see [write tests]({{< ref "/test/test#add-an-acceptance-test" >}}) for exceptions.
   1. for MMv1 resources, multi-step [samples]({{< ref "/reference/sample" >}}) are preferred over unnecessary net-new handwritten `*_test.go` tests (exempt when dynamic logic or custom Go `Check` functions are required), and handwritten test config helpers accept only `context map[string]interface{}` (see [exhaustive acceptance testing]({{< ref "/test/exhaustive-testing" >}})).
   1. all resources in the acceptance tests have a `tf-test` or `tf_test` prefix in their primary id field, and MMv1 `resource_id_vars` values do not repeat a `tf-test-` or `tf_test_` prefix (MMv1 prepends it automatically).
   1. all handwritten test Config steps include import steps following them
   1. handwritten Go tests use `acctest.Sleep` (or `acctest.SleepTestCheckFunc`) rather than `time.Sleep` so sleeps remain VCR-safe.
   1. all related tests pass in GA for features promoted from beta to GA.
      > [!NOTE]
      > Note:
      > Presubmit VCR tests do not run in GA. Manual testing is required for promoted GA features.
   1. newly added or modified diff suppress functions are tested in at least one unit test.
   1. the linked issue (if any) is covered by at least one test that reproduces the issue
      * for example - a bugfix should test the bug (or explain why it's not feasible to do so in the description, including manual results when possible) and an enhancement should test the new behaviour(s).
   1. all related PR presubmit tests have been completed successfully, including:
      * terraform-provider-breaking-change-test
      * terraform-provider-google-build-and-unit-tests
      * terraform-provider-google-beta-build-and-unit-tests
      * VCR-test
      > [!NOTE]
      > Note:
      > Some acceptance tests may be skipped in VCR and manual testing is required.
   1. no tests are disabled or weakened without justification, and every added or modified `ignore_read`, `ignore_read_extra`, or `ImportStateVerifyIgnore` entry has an adjacent comment explaining the real API behavior that requires it (updating existing comments whenever new ignored fields are added).
   1. unrelated preexisting tests or samples are not modified (for example, to work around preexisting flakes), and a significant number of preexisting tests have not been modified (changing old tests often indicates a change is backwards incompatible).
1. Check documentation to ensure
   1. resource-level and field-level documentation are generated correctly for MMv1-based resource
   1. documentation is added manually for handwritten resources.   
1. Check if release notes capture all changes in the PR, and are correctly formatted following the guidance in [write release notes]({{< ref "release-notes" >}}) before merging the PR.

If any of these steps are impossible, clearly explain that in a comment on the PR or in a summary before handing off to a maintainer for final review.

## Special cases

The following types of PRs may require additional scrutiny and/or multiple reviewers.

- DCL to MMv1 migrations
- Adding multi-actor fields (fields whose values can be altered as a side effect of changes made to a different resource)