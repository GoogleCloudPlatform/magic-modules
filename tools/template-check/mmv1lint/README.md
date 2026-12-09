# `mmv1lint`

Diff-scoped lint checks for Magic Modules product YAMLs, Go template fragments, and handwritten Terraform provider tests. Invoked via `tools/template-check mmv1-lint` (run in CI `template-checks` and locally via `make check`).

## Layout

- `mmv1lint.go` — public entry point (`Pathspecs`, `CheckDiff`)
- `internal/diff/` — unified diff parser (`FileDiff`, `Hunk`, `DiffLine`)
- `rules/` — independent lint rules grouped by target domain:
  - `yaml.go` — product YAML checks (`unjustified-skip`, `unspecified-enum`)
  - `tests.go` — handwritten Go test checks (`unjustified-skip`, `unguarded-beta-test`, `time-sleep-in-test`, `test-func-naming`)
  - `templates.go` — template fragment checks (`fragment-package-decl`, `duplicate-constant-func`)

## Adding a rule

Add a checker function in the matching `rules/*.go` file (or a new file in `rules/`), register it in `rules.All` (`rules/rules.go`), update `Pathspecs` in `mmv1lint.go` if new file patterns are needed, and add unit tests alongside it.
