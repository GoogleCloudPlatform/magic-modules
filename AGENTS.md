# Agent Instructions

Magic Modules (MMv1) defines the Google Cloud Terraform providers: resource schemas in `mmv1/products/`,
handwritten code and tests under `mmv1/third_party/terraform/`, generated into the downstream
`terraform-provider-google` and `terraform-provider-google-beta` repositories. Changes are always made
here, upstream — never in the downstream repos.

## Entry points

- **[.agents/WORKFLOWS.md](.agents/WORKFLOWS.md)** — the workflows for provider tasks (adding
  resources/fields, fixing issues, syncing) and the rules that govern them. Read it before starting a
  provider task.
- **`.agents/skills/`** — reusable skills the workflows compose (generation, testing, log parsing,
  troubleshooting). Each skill's `SKILL.md` frontmatter states when to use it.
- **[.agents/knowledge/index.md](.agents/knowledge/index.md)** — the knowledge index: a short map of
  where provider knowledge lives. Refer to this to check for relevant patterns or instructions.
- **[docs/content/code-review/review-pr.md](docs/content/code-review/review-pr.md)** — PR review
  checklist and normative requirements (schema, exhaustive tests, docs, and release notes).

## Ground rules

- **Never weaken baseline test coverage to make a test pass.** No disabling or skipping tests, and no test-dodging
  behavior flags (`ignore_read`, or non-standard `ignore_read_extra` and `ImportStateVerifyIgnore` entries) without an
  adjacent comment justifying the API behavior that requires them. Standard import-ignore entries are exempt; see
  [review-pr.md](docs/content/code-review/review-pr.md).
- **Verify before opening a PR**: generate, build, and run the tests relevant to what you changed.
- **Keep unit tests on package-owned logic**: test custom behavior, invariants, and regressions owned by the package under test—not declarative schemas, shared helpers, stdlib wrappers, or static literals (see [.agents/knowledge/test/unit-test-scope.md](.agents/knowledge/test/unit-test-scope.md)).
- **Validate provider changes**: use [.agents/skills/utils/validate-provider-changes/SKILL.md](.agents/skills/utils/validate-provider-changes/SKILL.md) with `--exhaustive` to verify `SET`/`MODIFY`/`UNSET` test coverage, docs, and schema compatibility.
- **Check added Cloud docs links**: when adding or modifying `cloud.google.com` or `docs.cloud.google.com` links, run `cd tools/template-check && go run main.go check-cloud-links --base-ref upstream/main --include-untracked` (also run by `make check` / [run-pre-gen-checks](.agents/skills/utils/run-pre-gen-checks/SKILL.md)). It queries live URLs over HTTP(S) and fails only on HTTP 404 (not run in CI).
- **Prepare PR links with the helper script**: follow [.agents/skills/operations/prepare-pr-link/SKILL.md](.agents/skills/operations/prepare-pr-link/SKILL.md) and always generate compare URLs via `.agents/scripts/build_pr_link.py` (enforces the 63-char hard title cap, target `<= 60`, and release-note syntax).
- **Prefer adding commits on PR updates**: once a branch is pushed or a PR is open, push new commits for subsequent
  updates rather than amending, rebasing, or force-pushing unless instructed otherwise.

## Parallel work

- **Work in a git worktree**: do task work in a git worktree on its own branch. Before starting, `git fetch upstream`
  and make sure the branch is based on current `upstream/main`. Don't switch branches or generate code in a shared
  primary checkout.
- **Keep the worktree until the PR is done**: push PR branches under a descriptive branch name, and keep the
  magic-modules worktree so follow-up fixes and reviews have the checkout.
- **Bazel in worktrees**: inside a worktree, `make` defaults to `USE_BAZEL=0` (set `USE_BAZEL=1` to override).
- **Helper scripts**: prefer Go over Python or complex shell scripts.
