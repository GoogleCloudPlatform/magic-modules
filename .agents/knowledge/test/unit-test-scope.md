---
name: unit-test-scope
description: When to write unit tests vs acceptance tests, and avoiding test bloat.
topics: [test]
task_types: [bug-fix, test-fix, field-add, new-resource]
source: docs/content/test/test.md#add-unit-tests
status: draft
last_verified: 2026-12-28
---

# Unit Test Scope

Canonical doc: [`docs/content/test/test.md#add-unit-tests`](../../../docs/content/test/test.md#add-unit-tests).

Applies across the repo (`services/*`, core `terraform/`, `tgc*`, `mmv1/`, `tools/`, `.ci/magician/`).

**Boundary principle:** Unit-test behavior owned by the package under test—custom logic, invariants, or regressions—where breaking production code would fail an assertion. Skip tests whose real subject is Go's stdlib, the Terraform SDK, MMv1 codegen, or a shared helper already tested in its own package.

## Good fits

- **Custom logic**: diff-suppress functions, `CustomizeDiff` branching, custom validators (including inline security regexes), parsers/canonicalizers, custom expanders/flatteners, and custom lifecycle/retry/404 hooks (including `httptest` mocks for custom CRUD logic).
- **Real create-plan diffing**: `schema.TestResourceDataRaw` when it exercises a custom `DiffSuppressFunc` on create (distinct from echoing an untouched input map).
- **Package-owned invariants**: canonical ID contracts, config/endpoint propagation, or test-hermeticity guards where unit tests are the sole coverage.

## Wrong boundaries to avoid

- **Declarative schema & generated boilerplate**: inspecting schema flags/metadata or mocking GCP JSON solely to exercise standard MMv1-generated `Read`/flatteners.
- **Shared helpers wired with static args**: per-resource tests of `verify.*`/`validation.*`/`tpgresource.*` helpers—test the helper once in its owning package instead.
- **Language/library wrappers & static mirrors**: thin stdlib/third-party wrappers, compile-time `var _` checks in `Test*`, or tests mirroring static constants/maps.
- **Disconnected or ephemeral tests**: copy-pasted logic that never calls production code, assertion-free/log-only tests, or temporary repro tests (remove before opening a PR).
