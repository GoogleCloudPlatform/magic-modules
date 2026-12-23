---
name: generate-provider
description: "Executes code generation from Magic Modules into downstream Terraform providers and optionally compiles the binary."
---

# `generate-provider`

> **Note to AI Agents:** You MUST read the YAML frontmatter above first. Only read the rest of this file if the `description` matches your current roadblock or required task.

## Prerequisites
* You must be in the `magic-modules` root directory (or your task's `magic-modules` worktree).
* The `$GOPATH` environment variable (or `$HOME/go`) must have the downstream provider repositories cloned.
* Prefer an isolated downstream `git worktree` (owned by your task/session) rather than mutating the shared `$GOPATH/src/github.com/hashicorp/terraform-provider-google{,-beta}` checkout, so concurrent agents do not clobber each other.
* **Worktree naming:** The final directory basename of `PROVIDER_PATH` MUST match the canonical repository name (`terraform-provider-google` for GA or `terraform-provider-google-beta` for Beta) so MMv1 copyright headers and module checks behave identically.
* Always verify there are no unsaved or uncommitted changes in `PROVIDER_PATH` that would be overwritten by code generation.

## Execution Steps

Set your variables and run the commands in sequence.

```bash
# 1. Define Variables
VERSION="beta" # or "ga"
if [ "$VERSION" = "ga" ]; then
  REPO="terraform-provider-google"; PKG_DIR="google"
else
  REPO="terraform-provider-google-beta"; PKG_DIR="google-beta"
fi
MAGIC_MODULES_PATH="$(pwd)"
BASE_REPO="${GOPATH:-$HOME/go}/src/github.com/hashicorp/$REPO"

# Use an isolated worktree whose final basename is $REPO (reuse an existing
# task-owned worktree if you already created one; remove it when the task ends).
WORKTREE_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/mm-provider.XXXXXX")"
PROVIDER_PATH="$WORKTREE_ROOT/$REPO"
git -C "$BASE_REPO" worktree add --detach "$PROVIDER_PATH" HEAD

# Verify no uncommitted changes exist in the target provider directory.
# Stop if there are uncommitted changes and alert the user.
cd "$PROVIDER_PATH"
git status --porcelain

# 2. Code Generation (Run from Magic Modules root)
cd "$MAGIC_MODULES_PATH"
make provider VERSION="$VERSION" OUTPUT_PATH="$PROVIDER_PATH"

# 3. Verify Changes (Run from Downstream Provider root)
cd "$PROVIDER_PATH"

# Verify that git status precisely matches the scope of your local Magic Modules edits.
# If you see "surprise" diffs in unrelated resources, ask the user if you should run `sync-provider` first.
git status --porcelain

# 4a. Fast Service-Scoped Compile & Vet (during iteration)
go vet "./$PKG_DIR/services/<SERVICE_NAME>/..."
go build -trimpath -o /dev/null "./$PKG_DIR/services/<SERVICE_NAME>/..."

# 4b. Full Pre-PR Compile & Lint Gate (before opening a PR or after template changes)
# Uses an isolated GOBIN so concurrent agents do not race on $GOPATH/bin.
TMP_GOBIN="$(mktemp -d "${TMPDIR:-/tmp}/mm-gobin.XXXXXX")"
GOBIN="$TMP_GOBIN" make build
rm -rf "$TMP_GOBIN"
```

When finished with a temporary worktree, clean it up:
```bash
git -C "$BASE_REPO" worktree remove --force "$PROVIDER_PATH"
rmdir "$WORKTREE_ROOT" 2>/dev/null || true
```

## Handoff & Guardrails

-   Verify successful compilation.
-   **CRITICAL SAFEGUARD:** Stop here! Do NOT automatically proceed to running tests unless the user explicitly requested you to do so in their initial prompt. If testing was not requested, ask the user for their next steps.
