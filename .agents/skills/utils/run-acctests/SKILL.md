---
name: run-acctests
description: "Executes acceptance tests (testacc) for a specific resource or suite in the GA or beta provider and outputs verbose debug logs."
---

# `run-acctests`

> **Note to AI Agents:** You MUST read the YAML frontmatter above first. Only read the rest of this file if the `description` matches your current roadblock or required task.

## Prerequisites
* Know the provider (`beta` or `ga`), service (e.g. `compute`), and test name (e.g. `TestAccComputeInstance_basic`).
* The provider must be generated from your current changes (`generate-provider` with the same `VERSION`).
* PR CI only runs beta acceptance tests, so run GA locally whenever GA behavior matters.

## Execution Steps

### 1. Select the provider

Use your task's isolated downstream worktree (`PROVIDER_PATH` from `generate-provider`) so concurrent runs do not share working trees or log files. Fall back to the shared `$GOPATH` checkout only when running solo.

```bash
VERSION="beta" # or "ga"
if [ "$VERSION" = "ga" ]; then
  REPO=terraform-provider-google; PKG_DIR=google
else
  REPO=terraform-provider-google-beta; PKG_DIR=google-beta
fi
PROVIDER_PATH="${PROVIDER_PATH:-${GOPATH:-$HOME/go}/src/github.com/hashicorp/$REPO}"
cd "$PROVIDER_PATH" && pwd
```

### 2. Run the test
List all `func TestAcc` functions in the target test file (`grep '^func TestAcc' <test_file>`) and explicitly run each relevant test. Run service-scoped `go vet` first, then invoke `go test` directly with the provider `GNUmakefile` acceptance-test environment and `-ldflags` (avoiding `make testacc`'s full-repo `go vet ./...` on every iteration). Stream `TF_LOG=DEBUG` output to an isolated log file so failures can be parsed without colliding across concurrent runs.

```bash
go vet "./$PKG_DIR/services/<SERVICE_NAME>/..."

LOG_FILE="$(mktemp "${TMPDIR:-/tmp}/acctest-${VERSION}-log.XXXXXX")"
TF_ACC_REFRESH_AFTER_APPLY=1 TF_ACC=1 TF_SCHEMA_PANIC_ON_ERROR=1 TF_LOG=DEBUG \
  go test -trimpath -vet=off "./$PKG_DIR/services/<SERVICE_NAME>" -v \
  -run='<TEST_NAME>$' -timeout 240m \
  -ldflags="-X=github.com/hashicorp/$REPO/version.ProviderVersion=acc" \
  > "$LOG_FILE" 2>&1
```

Run the full-repo `make lint` / `GOBIN=... make build` gate from `generate-provider` once before opening a PR.

`no tests to run` on GA usually means the test isn't generated for GA (still guarded or `min_version: beta`). That is a finding, not a pass.

### 3. Verification & Handoff
* If the test succeeds, return to your primary workflow.
* If the test fails, do **NOT** attempt a blind fix immediately. You MUST invoke the `parse-debug-logs` skill on the log file to understand the API failure before proposing a fix.
