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
- **`.agents/archive/`** — parked tracks (currently TGC). Not maintained; do not use as reference.

## Ground rules

- **Never weaken baseline test coverage to make a test pass.** No disabling or skipping tests, and no test-dodging
  behavior flags (`ignore_read`, `ImportStateVerifyIgnore`) without an adjacent
  comment justifying the API behavior that requires them.
- **Verify before opening a PR**: generate, build, and run the tests relevant to what you changed.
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
- **Use `-trimpath` for downstream provider worktrees**: pass `-trimpath` (or set `GOFLAGS="${GOFLAGS:+$GOFLAGS }-trimpath"` on downstream `terraform-provider-*` `go build` / `go test` runs) so worktrees share `GOCACHE` entries. Do **not** set `-trimpath` globally via `GOFLAGS` or on `mmv1` `go test` runs, as `mmv1` tests rely on `runtime.Caller(0)` returning on-disk paths.
- **Helper scripts**: prefer Go over Python or complex shell scripts.
