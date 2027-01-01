# Workflows Menu

This document lists the available high-level workflows in this repository and the rules governing them.
Match the workflow to the task; the Default Workflow is the fallback for tasks that don't fit a more
specific one.

## Rules of Engagement

1.  **Source of Truth:** `magic-modules` contains YAML schema definitions in `mmv1/` and templates. Code is generated into downstream providers.
2.  **Use Skills:** Discover and leverage `.agents/skills/` to perform complex tasks.
3.  **Verify before a PR:** generate, build, and run the tests relevant to the change. A task is not done because it compiles.
4.  **Never weaken baseline test coverage:** no disabling or skipping tests, and no test-dodging behavior flags (`ignore_read`, or non-standard `ignore_read_extra` and `ImportStateVerifyIgnore` entries) without an adjacent comment justifying the API behavior that requires them. Standard import-ignore entries are exempt; see [review-pr.md](../docs/content/code-review/review-pr.md).
5.  **PR titles and descriptions:** follow [.agents/skills/operations/prepare-pr-link/SKILL.md](skills/operations/prepare-pr-link/SKILL.md) (succinct, reviewer-focused prose; title `<= 60` chars, hard cap `63`) and always generate PR links with `.agents/scripts/build_pr_link.py`.
6.  **Prefer adding commits on PR updates:** once a branch is pushed or a PR is open, add new commits for subsequent updates rather than amending, rebasing, or force-pushing unless instructed otherwise.
7.  **GitHub Issue Label Routing:** When triaging a GitHub issue URL, inspect the GitHub labels (`gh issue view --json labels` or issue payload). Match against the **Issue Label Routing Matrix** below. If no matching label is present, inspect the issue title/body content; if still unmatched, fall back to the **Default Workflow**.

## Issue Label Routing Matrix:

| GitHub Label Pattern | Issue Category | Target Workflow Skill |
| :--- | :--- | :--- |
| `test-failure`, `test-failure-*` (e.g. `test-failure-0`, `test-failure-10`, `test-failure-50`, `test-failure-100`) | Acceptance Test Failure | `.agents/skills/workflows/test_fix/SKILL.md` |
| `promote-to-ga` (takes precedence over `new-resource` / `enhancement`) | Beta → GA Promotion | `.agents/skills/workflows/promote_to_ga/SKILL.md` |
| `new-resource` | New Resource Creation | `.agents/skills/workflows/new_resource/SKILL.md` |
| `list-resource` | List Resource Addition | `.agents/skills/workflows/add_list_resource/SKILL.md` |
| `enhancement` (field additions) | New Field / Property Addition | `.agents/skills/workflows/add_fields/SKILL.md` |
| `deprecation` | Deprecation Notice Addition | `.agents/skills/workflows/deprecate_resource_or_field/SKILL.md` |
| `breaking-change` | Major Release Removal / Breaking Change | `.agents/skills/workflows/major_release_removal/SKILL.md` |
| *No matching label / un-labeled* | General Modification / Bug Fix | Fallback to `.agents/skills/workflows/default/SKILL.md` (or inspect issue body) |

## Available Workflows:

*   **Default Workflow** (`.agents/skills/workflows/default/SKILL.md`): For tasks that do not involve creating a new resource (fallback for general tasks).
*   **New Resource Workflow** (`.agents/skills/workflows/new_resource/SKILL.md`): Specifically for creating a new resource, supporting both autogen and manual generation.
*   **Add Fields Workflow** (`.agents/skills/workflows/add_fields/SKILL.md`): Specifically for adding new fields to existing MMv1 or handwritten resources.
*   **Test Fix Workflow** (`.agents/skills/workflows/test_fix/SKILL.md`): Specifically for resolving failing acceptance tests from GitHub issues, direct prompts, or debug logs.
*   **Add List Resource Workflow** (`.agents/skills/workflows/add_list_resource/SKILL.md`): Opts one product's eligible MMv1 resources into list-resource generation by setting `generate_list_resource: true`, and validates locally.
*   **Prepare Release Workflow** (`.agents/skills/workflows/prepare_release/SKILL.md`): Prepares and cuts weekly releases for both `terraform-provider-google` (TPG) and `terraform-provider-google-beta` (TPGB) providers.
*   **Test Monitor Workflow** (`.agents/skills/workflows/test_monitor/SKILL.md`): For fetching, triaging, analyzing, and reporting on nightly acceptance test results across Beta and GA providers.
*   **Add IAM Support Workflow** (`.agents/skills/workflows/add_iam_resources/SKILL.md`): Adds IAM support to an existing MMv1 resource.
*   **Bug Fix Workflow** (`.agents/skills/workflows/bug_fix/SKILL.md`): For triaging, planning, fixing, and verifying reported provider bugs.
*   **Deprecate Resource or Field Workflow** (`.agents/skills/workflows/deprecate_resource_or_field/SKILL.md`): Specifically for deprecating existing resources or fields on `main` prior to a major release.
*   **Major Release Removal Workflow** (`.agents/skills/workflows/major_release_removal/SKILL.md`): Specifically for executing resource and field removals on a major release feature branch.
*   **Promote to GA Workflow** (`.agents/skills/workflows/promote_to_ga/SKILL.md`): For promoting beta-only resources, fields, data sources, or products to the GA provider, including verification CI doesn't perform.
*   **Code Review** (`.agents/skills/utils/code-review/SKILL.md`): Default single-pass review of a pull request, branch, or diff against `review-pr.md` and `.agents/knowledge/`.
*   **Orchestrated Review Workflow (Opt-In)** (`.agents/skills/workflows/orchestrated_review/SKILL.md`): Opt-in two-wave multi-agent code review for large changes using parallel read-only `code-reviewer` slices.
*   *(Future workflows can be added here)*

## Subagents:

*   **`autogen`** (`.agents/agents/autogen/`): Generates new Terraform resources and acceptance tests from OpenAPI specifications using the autogen tool.
*   **`code-reviewer`** (`.agents/agents/code-reviewer.md`): Read-only subagent that audits an assigned change or domain slice against `review-pr.md` and `.agents/knowledge/`.
*   **`qa-test-runner`** (`.agents/agents/qa-test-runner/`): Reproduces acceptance test failures and parses debug logs into structured API traces without modifying code.
*   **`removal-auditor`** (`.agents/agents/removal-auditor/`): Audits deprecation status on `main`, sync status on the major release branch, and scans repository dependencies for resource and field removals.
*   **`repo-sync`** (`.agents/agents/repo-sync/`): Initializes and synchronizes downstream provider repositories with Magic Modules to establish a clean verification baseline.
*   **`test-fixer`** (`.agents/agents/test-fixer/`): Automates diagnosis, remediation in Magic Modules, provider generation, and re-testing for failing acceptance tests.
*   **`test-monitor`** (`.agents/agents/test-monitor/`): Monitors nightly acceptance test runs, aggregates failures across a 7-day window, correlates GitHub issues, and produces test health reports.
