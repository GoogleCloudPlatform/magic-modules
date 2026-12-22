---
name: add-fields-workflow
description: "Workflow for adding new fields to existing MMv1 or handwritten resources."
---

# `add-fields-workflow`

> **Note to AI Agents:** You MUST read the YAML frontmatter above first. Only read the rest of this file if the `description` matches your required task.

## Prerequisites

- You must be operating in the `magic-modules` root directory.
- You must know the target resource (e.g., `google_compute_instance`) and the API field(s) to add.

---

## Execution Steps

### 1. Context & Schema Investigation

Before you begin implementation, read the following documents:

- `docs/content/develop/add-fields.md` — Complete procedural guide for adding fields to MMv1 and handwritten resources.
- `docs/content/reference/field.md` — Comprehensive MMv1 field configuration reference.
- `docs/content/test/test.md` - Complete procedural guide for adding tests.
- `docs/content/test/exhaustive-testing.md` - Exhaustive `SET`/`MODIFY`/`UNSET` acceptance testing patterns and `--exhaustive` validation.
- `docs/content/reference/sample.md` - Comprehensive MMv1 sample configuration reference.
- `.agents/knowledge/index.md` for general information.

**Resource Definition Locations**:

- MMv1 generated resources: `mmv1/products/<product>/<resource>.yaml`
- Handwritten resources: `mmv1/third_party/terraform/services/<product>/resource_<product>_<resource>.go`

Implement logic according to the API behavior and terraform best practices. Your code should match the style of the resource and product.

### 2. Add fields

Add the requested field(s) to the requested resource(s).

### 3. Add tests for the fields

Field tests should exist according to the following rules:

- Every configurable field must be present in at least one test step.
- Every mutable field must have its value altered in an update step.
- It's preferable for optional fields to be missing in at least one step to ensure that they're truly optional.
- Computed-only (`output: true`) fields generally do **not** need new or separate acceptance tests—existing tests with `ImportStateVerify` already exercise read, flatten, and import. Add or update tests for an `output: true` field only when:
  - the resource has no active acceptance test,
  - the field is only populated when an optional parent block or feature is configured (extend an existing test to enable it rather than adding a new one), or
  - the field has non-trivial `custom_flatten` or decoder logic (prefer a focused unit test per [`.agents/knowledge/test/unit-test-scope.md`](../../../knowledge/test/unit-test-scope.md), alongside running an existing acceptance test).

Because you're adding fields to an existing resource, extend existing `samples` (using multi-step `vars:` with `null` for scalar unsets, or per-step `.tf.tmpl` files for nested blocks) or an existing handwritten update test rather than adding new tests.

- For MMv1 resources, do not add a handwritten `*_test.go` when multi-step `samples` cover it. Reserve handwritten `*_test.go` strictly for tests requiring custom Go `Check` functions or dynamic logic that `samples` cannot express.
- Omit `config_path` on a sample or step when it matches the MMv1 default (`templates/terraform/samples/services/<product>/<name>.tf.tmpl`) or repeats the parent sample's `config_path` (unnamed steps inherit `sample.name` automatically).
- When extending or authoring a handwritten update test, consider collapsing step functions into a single `context`/`Nprintf` template helper, using `nil` in `context` and `plancheck.ResourceActionUpdate` between `Config` steps (unless testing other actions explicitly). This modernizes the test and avoids new full HCL functions per step.
- When tests need PEM certificates, public keys, or private keys (or other common fixtures), reuse committed shared fixtures in `mmv1/third_party/terraform/test-fixtures/` (e.g., `cert.pem`, `private-key.pem`) or service-local fixtures under `mmv1/third_party/terraform/services/<product>/test-fixtures/` rather than inventing fake placeholders or split `"-----BEGIN " + "PRIVATE KEY-----"` strings. Reference shared fixtures via `../../test-fixtures/...` and service-local fixtures via `test-fixtures/...` (e.g., `file("../../test-fixtures/cert.pem")` or `filebase64("../../test-fixtures/openapi.yaml")`)—MMv1 automatically renders all fixture paths as `/path/to/<file>` in generated docs. Only add a service-local fixture when the shared ones do not fit.

**Test Locations**:

- MMv1 samples (preferred): `mmv1/templates/terraform/samples/services/<PRODUCT>/`
- Handwritten resources (or MMv1 fallback): `mmv1/third_party/terraform/services/<PRODUCT>/resource_<product>_<resource>_test.go`

### 4. Run Pre-Gen Checks

- Use [run-pre-gen-checks](.agents/skills/utils/run-pre-gen-checks/SKILL.md). If issues are found, analyze and fix them.

### 5. Generate Provider

- Use [generate-provider](.agents/skills/operations/generate-provider/SKILL.md).
- Confirm that the provider was generated successfully.

### 6. Test and Debug

- Use [`repo-sync`](.agents/skills/operations/repo-sync/SKILL.md) to ensure the downstream repositories are in sync with magic-modules.
- Use [`generate-provider`](.agents/skills/operations/generate-provider/SKILL.md) to generate the provider code into the downstream repositories.
- Invoke [`qa-test-runner`](.agents/skills/operations/qa-test-runner/SKILL.md) (or delegate to the `qa-test-runner` subagent) to run all acceptance tests for the modified resource.
- Invoke [`test-fixer`](.agents/skills/workflows/test_fix/SKILL.md) (or delegate to the `test-fixer` subagent) to fix any issues found by the `qa-test-runner` skill. Return to step 4 after any changes.

---

## The Loop

Repeat steps 4-6 as needed until the primary task is complete.
