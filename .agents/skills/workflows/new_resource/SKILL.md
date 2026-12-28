---
name: new-resource-workflow
description: "Workflow specifically for creating a new resource, supporting both autogen and manual generation."
---

# `new-resource-workflow`

This document guides the agent through the task of creating a new Terraform resource in Magic Modules.

## Generation Options

There are two ways to generate the initial YAML definition for the resource:
1.  **Autogen Subagent (Default):** Use this method if an OpenAPI specification is available for the resource.
2.  **Manual Generation:** Create the YAML definition directly if no spec is available or if it requires custom crafting.

---

## Execution Steps

### 1. Prompt for OpenAPI Specification (Default Path)
*   Ask the user to provide the OpenAPI specification file (or its path) for the new resource.
*   **Note:** If no OpenAPI specification is available, state that you will fall back to the **Manual Path (Step 2B)** to draft the YAML directly, and ask for the user's confirmation to proceed.
*   If the user provides the spec, proceed to **Step 2A (Autogen Path)**.

### 2A. Autogen Path
*   **Action:** Invoke the `autogen` subagent to handle the generation and initial testing.
*   **Prompt:** "Use the OpenAPI spec to generate the new resource. Run tests and report back."
*   Wait for the subagent to return its report.
*   **Handoff:**
    - If the subagent reports that tests passed successfully, present the results to the user.
    - If the subagent reports test failures, enter the **Default Workflow** ([default/SKILL.md](../default/SKILL.md)) at **Step 5 (Fix)** to plan remediation.

### 2B. Manual Path
*   Consult `.agents/knowledge/index.md` for the topics the resource touches and open the relevant sources.
*   Follow the standard process to draft the YAML definition in `mmv1/products/...` based on API documentation and repository patterns.
*   **Handoff:** Once the YAML is drafted, enter the **Default Workflow** ([default/SKILL.md](../default/SKILL.md)) at **Step 3 (Generate)** to compile the provider and continue with testing.

---

## Test Hygiene Rules

*   Follow `docs/content/test/exhaustive-testing.md` and `docs/content/reference/sample.md`.
*   For MMv1 resources, do not add a handwritten `*_test.go` when multi-step `samples` cover it (`vars:` with `null` for scalar unsets; separate `.tf.tmpl` steps for nested blocks; separate minimal sample for `ForceNew` omission). Reserve handwritten `*_test.go` strictly for tests requiring custom Go `Check` functions or dynamic logic that `samples` cannot express.
*   Omit `config_path` on a sample or step when it matches the MMv1 default (`templates/terraform/samples/services/<product>/<name>.tf.tmpl`) or repeats the parent sample's `config_path` (unnamed steps inherit `sample.name` automatically).
*   When extending or authoring a handwritten update test, consider collapsing step functions into a single `context`/`Nprintf` template helper, using `nil` in `context` and `plancheck.ResourceActionUpdate` between `Config` steps (unless testing other actions explicitly). This modernizes the test and avoids new full HCL functions per step.
*   When tests need PEM certificates, public keys, or private keys (or other common fixtures), reuse committed shared fixtures in `mmv1/third_party/terraform/test-fixtures/` (e.g., `cert.pem`, `private-key.pem`) or service-local fixtures under `mmv1/third_party/terraform/services/<product>/test-fixtures/` rather than inventing fake placeholders or split `"-----BEGIN " + "PRIVATE KEY-----"` strings. Reference shared fixtures via `../../test-fixtures/...` and service-local fixtures via `test-fixtures/...` (e.g., `file("../../test-fixtures/cert.pem")` or `filebase64("../../test-fixtures/openapi.yaml")`)—MMv1 automatically renders all fixture paths as `/path/to/<file>` in generated docs. Only add a service-local fixture when the shared ones do not fit.

---

## New GCP Service Enablement (When Needed)

*   If this resource belongs to a GCP service not yet listed in `.ci/infra/terraform/main.tf` (`module "project-services".activate_apis`), follow `.ci/infra/terraform/README.md#enabling-a-new-gcp-service`: manually enable the API on the appropriate live CI projects first (if you have access; otherwise ask a reviewer or maintainer) so PRs aren't blocked, and open a **separate** `.ci` PR adding it to `.ci/infra/terraform/main.tf`—do not bundle `.ci/` edits into the resource PR.
