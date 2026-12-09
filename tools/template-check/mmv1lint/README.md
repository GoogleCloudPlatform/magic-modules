# `mmv1lint`

Diff-scoped lint checks for Magic Modules conventions. Invoked via `tools/template-check mmv1-lint` (run in CI `template-checks` and locally via `make check`).

## Layout

- `diff.go` — unified diff parser (`FileDiff`, `Hunk`, `Line` with 1-based post-change line numbers)
- `lint.go` — public entry point (`Rule`, `Finding`, `Pathspecs`, `CheckDiff`, `CheckParsedDiff`) and rule registry (`allRules`)
- `<rule>.go` / `<rule>_test.go` — one self-contained file and unit test file per rule

## Rules

- `unspecified-enum` (`unspecified_enum.go`) — disallows adding `*_UNSPECIFIED` values under `enum_values` in product YAMLs.

## Adding a rule

1. Add `<rule>.go` defining a `Rule` value (name, git pathspecs, and `Check([]FileDiff, fs.FS) []Finding` function) and `<rule>_test.go` with unit tests.
2. Register the rule in `allRules` in `lint.go` (`Pathspecs()` is derived automatically from registered rules).
3. Document the rule in the list above.
