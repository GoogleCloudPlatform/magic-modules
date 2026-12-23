#!/usr/bin/env bash
#
# pre-gen-checks.sh
#
# Runs Phase 1 pre-generation and static checks against magic-modules in parallel.
# Checks:
# 1. Submodule check (disallows git submodules)
# 2. gofmt formatting check
# 3. tools/template-check (version-guard, unused-tmpl, disallow-legacy-apiary, mmv1-lint, and check-cloud-links)
# 4. YAML formatting check on changed product YAML files (yamlfmt)
# 5. mmv1 unit tests
# 6. internal tools, magician & agent script unit tests (scoped to touched tools/, .ci/, or .agents/scripts/ files, or all with --all)
#

set -e

# Color codes
RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
NC='\033[0m'

RUN_ALL=0
for arg in "$@"; do
  if [ "$arg" == "--all" ]; then
    RUN_ALL=1
  fi
done

echo -e "${BLUE}=== Pre-Generation & Static Checks ===${NC}"

# 1. Validate environment & determine repo root reliably
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(git -C "$SCRIPT_DIR" rev-parse --show-toplevel 2>/dev/null || true)"
if [ -z "$REPO_ROOT" ] || [ ! -d "${REPO_ROOT}/mmv1" ]; then
  if [ -d "mmv1" ]; then
    REPO_ROOT="$(pwd)"
  else
    echo -e "${RED}Error: This script must be run within the magic-modules repository.${NC}"
    exit 1
  fi
fi

cd "$REPO_ROOT"

# Determine base ref for diff checks (prefer upstream/main for fork workflows, then origin/main, main, HEAD)
BASE_REF=""
for candidate in upstream/main origin/main main; do
  if git rev-parse --verify "$candidate" >/dev/null 2>&1; then
    BASE_REF="$candidate"
    break
  fi
done
if [ -z "$BASE_REF" ]; then
  BASE_REF="HEAD"
fi
DIFF_BASE="$(git merge-base HEAD "$BASE_REF" 2>/dev/null || echo "$BASE_REF")"

# Detect all changed files (committed relative to DIFF_BASE, staged, unstaged, or untracked)
CHANGED_FILES="$(
  {
    git diff --name-only "$DIFF_BASE" 2>/dev/null || git diff --name-only HEAD 2>/dev/null || true
    git ls-files --others --exclude-standard 2>/dev/null || true
  } | sort -u
)"

TMP_BASE="${TMPDIR:-/tmp}"
LOGS_DIR="$(mktemp -d "${TMP_BASE%/}/mm-pre-gen-checks.XXXXXX")"
PIDS_ACTIVE=1
cleanup() {
  if [ "${PIDS_ACTIVE:-0}" -eq 1 ]; then
    for pid in "${SUBMODULE_PID:-}" "${GOFMT_PID:-}" "${TEMPLATE_PID:-}" "${YAMLLINT_PID:-}" "${MMV1_PID:-}" "${TOOLS_PID:-}"; do
      if [ -n "$pid" ]; then
        kill "$pid" 2>/dev/null || true
      fi
    done
  fi
  rm -rf "$LOGS_DIR"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

echo -e "${BLUE}Running pre-generation checks in parallel (base: ${BASE_REF})...${NC}"

# Check 1: Submodule Check
(
  output=$(git submodule status --recursive 2>&1)
  if [ -n "$output" ]; then
    echo "$output" >&2
    echo "Submodules are not allowed" >&2
    exit 1
  else
    echo "No submodules found. Submodule check passed."
  fi
) > "${LOGS_DIR}/submodule.log" 2>&1 &
SUBMODULE_PID=$!

# Check 2: Go Formatting Check (gofmt)
(
  GOFMT_OUTPUT=""
  if git ls-files --cached --others --exclude-standard -- '*.go' | grep -q .; then
    GOFMT_OUTPUT="$(
      git ls-files -z --cached --others --exclude-standard -- '*.go' \
        | while IFS= read -r -d '' f; do
            if [ -f "$f" ]; then
              printf '%s\0' "$f"
            fi
          done \
        | xargs -0 gofmt -l
    )"
  fi
  if [ -n "$GOFMT_OUTPUT" ]; then
    echo "The following files are not formatted properly:" >&2
    echo "$GOFMT_OUTPUT" >&2
    exit 1
  fi
  echo "gofmt check passed."
) > "${LOGS_DIR}/gofmt.log" 2>&1 &
GOFMT_PID=$!

# Check 3: Template Validation Checks (tools/template-check)
(
  template_failed=0

  # 3a. version-guard on modified/added (committed, staged, unstaged, untracked) non-deleted .tmpl files
  tmpls_csv=""
  while IFS= read -r f; do
    if [ -n "$f" ] && [ -f "$REPO_ROOT/$f" ]; then
      tmpls_csv="${tmpls_csv:+${tmpls_csv},}../../${f}"
    fi
  done < <(
    {
      git -C "$REPO_ROOT" diff --name-only --diff-filter=d "$DIFF_BASE" -- '*.tmpl' 2>/dev/null || true
      git -C "$REPO_ROOT" ls-files --others --exclude-standard -- '*.tmpl' 2>/dev/null || true
    } | sort -u
  )

  cd "$REPO_ROOT/tools/template-check"

  TEMPLATE_CHECK_BIN="${LOGS_DIR}/template-check"
  if ! go build -trimpath -o "$TEMPLATE_CHECK_BIN" .; then
    echo "Failed to build tools/template-check." >&2
    exit 1
  fi

  if [ -n "$tmpls_csv" ]; then
    echo "--- version-guard ---"
    if ! "$TEMPLATE_CHECK_BIN" version-guard --file-list "$tmpls_csv"; then
      template_failed=1
    fi
  else
    echo "No modified .tmpl files to check; skipping version-guard."
  fi

  # 3b. unused-tmpl on newly added (committed, staged, or untracked) .tmpl files under mmv1/
  newtmplfiles_csv=""
  while IFS= read -r f; do
    if [ -n "$f" ] && [ -f "$REPO_ROOT/$f" ]; then
      newtmplfiles_csv="${newtmplfiles_csv:+${newtmplfiles_csv},}../../${f}"
    fi
  done < <(
    {
      git -C "$REPO_ROOT" diff --name-only --diff-filter=A "$DIFF_BASE" -- 'mmv1/*.tmpl' 2>/dev/null || true
      git -C "$REPO_ROOT" ls-files --others --exclude-standard -- 'mmv1/*.tmpl' 2>/dev/null || true
    } | sort -u
  )

  if [ -n "$newtmplfiles_csv" ]; then
    echo "--- unused-tmpl ---"
    if ! "$TEMPLATE_CHECK_BIN" unused-tmpl --file-list "$newtmplfiles_csv"; then
      template_failed=1
    fi
  else
    echo "No newly added mmv1 .tmpl files to check; skipping unused-tmpl."
  fi

  # 3c. disallow-legacy-apiary on tracked diffs (mirroring CI) + untracked files in checked pathspecs
  echo "--- disallow-legacy-apiary ---"
  if git -C "$REPO_ROOT" rev-parse --verify "$DIFF_BASE" >/dev/null 2>&1; then
    if ! "$TEMPLATE_CHECK_BIN" disallow-legacy-apiary --base-ref "$DIFF_BASE" --include-untracked; then
      template_failed=1
    fi
  else
    echo "Base ref '${DIFF_BASE}' could not be verified; skipping disallow-legacy-apiary diff check."
  fi

  # 3d. mmv1-lint on tracked changes + untracked files
  echo "--- mmv1-lint ---"
  if git -C "$REPO_ROOT" rev-parse --verify "$DIFF_BASE" >/dev/null 2>&1; then
    if ! "$TEMPLATE_CHECK_BIN" mmv1-lint --base-ref "$DIFF_BASE" --include-untracked; then
      template_failed=1
    fi
  else
    echo "Base ref '${DIFF_BASE}' could not be verified; skipping mmv1-lint check."
  fi

  # 3e. check-cloud-links on tracked diffs + untracked files (live HTTP(S); no-op when no links added, fails only on 404)
  echo "--- check-cloud-links ---"
  if git -C "$REPO_ROOT" rev-parse --verify "$DIFF_BASE" >/dev/null 2>&1; then
    if ! "$TEMPLATE_CHECK_BIN" check-cloud-links --base-ref "$DIFF_BASE" --include-untracked; then
      template_failed=1
    fi
  else
    echo "Base ref '${DIFF_BASE}' could not be verified; skipping check-cloud-links check."
  fi

  if [ "$template_failed" -ne 0 ]; then
    exit 1
  fi
  echo "Template validation checks passed."
) > "${LOGS_DIR}/template.log" 2>&1 &
TEMPLATE_PID=$!

# Check 4: YAML Formatting Check (yamlfmt)
(
  yamlfiles=()
  while IFS= read -r f; do
    if [ -n "$f" ] && [ -f "$f" ]; then
      yamlfiles+=("../${f}")
    fi
  done < <(
    {
      git diff --name-only --diff-filter=d "$DIFF_BASE" -- 'mmv1/products/*.yaml' 'mmv1/products/*.yml' 2>/dev/null || true
      git ls-files --others --exclude-standard -- 'mmv1/products/*.yaml' 'mmv1/products/*.yml' 2>/dev/null || true
    } | sort -u
  )
  if [ "${#yamlfiles[@]}" -gt 0 ]; then
    if ! go -C "${REPO_ROOT}/gotools" tool yamlfmt -conf ../.yamlfmt -lint "${yamlfiles[@]}"; then
      echo "Run 'make format-yaml' to fix YAML formatting." >&2
      exit 1
    fi
    echo "YAML formatting check passed for modified product YAML files."
  else
    echo "No modified product YAML files to format-check. YAML formatting check passed."
  fi
) > "${LOGS_DIR}/yamlfmt.log" 2>&1 &
YAMLFMT_PID=$!

# Check 5: MMv1 Core Unit Tests
(
  cd mmv1 && go test ./...
) > "${LOGS_DIR}/mmv1_unit.log" 2>&1 &
MMV1_PID=$!

# Check 6: Tool & CI Unit Tests (diff-scoped unless --all or RUN_ALL=1)
(
  ran_any=0
  if [ "$RUN_ALL" -eq 1 ] || echo "$CHANGED_FILES" | grep -q '^tools/go-changelog/'; then
    echo "Testing tools/go-changelog..."
    (cd tools/go-changelog && go test ./...)
    ran_any=1
  fi
  if [ "$RUN_ALL" -eq 1 ] || echo "$CHANGED_FILES" | grep -q '^tools/issue-labeler/'; then
    echo "Testing tools/issue-labeler..."
    (cd tools/issue-labeler && go test ./...)
    ran_any=1
  fi
  if [ "$RUN_ALL" -eq 1 ] || echo "$CHANGED_FILES" | grep -q '^tools/template-check/'; then
    echo "Testing tools/template-check..."
    (cd tools/template-check && go test ./...)
    ran_any=1
  fi
  if [ "$RUN_ALL" -eq 1 ] || echo "$CHANGED_FILES" | grep -q '^tools/test-reader/'; then
    echo "Testing tools/test-reader..."
    (cd tools/test-reader && go test ./...)
    ran_any=1
  fi
  if [ "$RUN_ALL" -eq 1 ] || echo "$CHANGED_FILES" | grep -q '^\.ci/'; then
    echo "Testing .ci/magician..."
    (cd .ci/magician && go test ./...)
    ran_any=1
  fi
  if [ "$RUN_ALL" -eq 1 ] || echo "$CHANGED_FILES" | grep -q '^\.agents/scripts/'; then
    echo "Testing .agents/scripts..."
    python3 -m unittest discover -s .agents/scripts -p "test_*.py"
    ran_any=1
  fi
  if [ "$ran_any" -eq 0 ]; then
    echo "No changes detected in tools/, .ci/, or .agents/scripts/; skipping tool unit tests (use --all to run)."
  fi
) > "${LOGS_DIR}/tools_unit.log" 2>&1 &
TOOLS_PID=$!

set +e
wait $SUBMODULE_PID
SUBMODULE_STATUS=$?

wait $GOFMT_PID
GOFMT_STATUS=$?

wait $TEMPLATE_PID
TEMPLATE_STATUS=$?

wait $YAMLFMT_PID
YAMLFMT_STATUS=$?

wait $MMV1_PID
MMV1_STATUS=$?

wait $TOOLS_PID
TOOLS_STATUS=$?
PIDS_ACTIVE=0
set -e

# Quiet on success: only output failure logs when something fails
if [ $SUBMODULE_STATUS -eq 0 ] && [ $GOFMT_STATUS -eq 0 ] && [ $TEMPLATE_STATUS -eq 0 ] && [ $YAMLFMT_STATUS -eq 0 ] && [ $MMV1_STATUS -eq 0 ] && [ $TOOLS_STATUS -eq 0 ]; then
  echo -e "\n${GREEN}=== All pre-generation & static checks passed successfully! ===${NC}"
  echo "  ✓ Submodule check passed"
  echo "  ✓ Go formatting check passed (gofmt)"
  echo "  ✓ Template validation checks passed (version-guard, unused-tmpl, disallow-legacy-apiary, mmv1-lint, check-cloud-links)"
  echo "  ✓ YAML formatting check passed (yamlfmt)"
  echo "  ✓ MMv1 core unit tests passed"
  echo "  ✓ Tool & CI unit tests passed"
  exit 0
else
  echo -e "\n${RED}=== Pre-generation & static checks failed! ===${NC}"

  if [ $SUBMODULE_STATUS -ne 0 ]; then
    echo -e "\n${RED}=== Submodule Check Logs ===${NC}"
    cat "${LOGS_DIR}/submodule.log"
  fi

  if [ $GOFMT_STATUS -ne 0 ]; then
    echo -e "\n${RED}=== Go Formatting Check Logs (gofmt) ===${NC}"
    cat "${LOGS_DIR}/gofmt.log"
  fi

  if [ $TEMPLATE_STATUS -ne 0 ]; then
    echo -e "\n${RED}=== Template Validation Check Logs ===${NC}"
    cat "${LOGS_DIR}/template.log"
  fi

  if [ $YAMLFMT_STATUS -ne 0 ]; then
    echo -e "\n${RED}=== YAML Formatting Check Logs (yamlfmt) ===${NC}"
    cat "${LOGS_DIR}/yamlfmt.log"
  fi

  if [ $MMV1_STATUS -ne 0 ]; then
    echo -e "\n${RED}=== MMv1 Unit Test Logs ===${NC}"
    cat "${LOGS_DIR}/mmv1_unit.log"
  fi

  if [ $TOOLS_STATUS -ne 0 ]; then
    echo -e "\n${RED}=== Tool & Magician Unit Test Logs ===${NC}"
    cat "${LOGS_DIR}/tools_unit.log"
  fi

  exit 1
fi
