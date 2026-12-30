# `mmv1lint`

Change-scoped lint checks for Magic Modules conventions. Invoked via `tools/template-check mmv1-lint` (run in CI `template-checks` and locally via `make check`), passing each modified or added file's `Before` and `After` contents so rules can parse and compare structure directly.

## Layout

- `lint.go` — public entry point (`ChangedFile`, `Finding`, `Rule`, `Pathspecs`, `CheckFiles`) and rule registry (`allRules`)
- `<rule>.go` / `<rule>_test.go` — one self-contained file and unit test file per rule

## Rules

- `unspecified-enum` (`unspecified_enum.go`) — disallows adding `*_UNSPECIFIED` values under `enum_values` in `mmv1/products/*.yaml`.
- `unjustified-skip` (`unjustified_skip_yaml.go`) — requires a justification comment for `skip_vcr: true` / `exclude_test: true` / `skip_func` in `mmv1/products/*.yaml`.
- `yaml-anchor` (`yaml_anchor.go`) — disallows adding YAML anchors (`&...`) and aliases (`*...`) in `mmv1/products/*.yaml` / `*.yml`.
- `exact-version-beta` (`exact_version_beta.go`) — disallows adding `exact_version: beta` in `mmv1/products/*.yaml` / `*.yml` (silently excludes the field from nightly/private/internal providers; use `min_version: beta` instead).
- `redundant-behavior-prefix` (`redundant_behavior_prefix.go`) — disallows redundant leading API/proto field-behavior prefixes (`Optional.`, `Required.`, `Output only.`, `Input only.`, `Immutable.`, `Non-empty default.`, `Unordered list.`, `Deprecated.`, `Response only.`, and bracketed/colon variants; `Identifier.` is allowed) in field `description` values in `mmv1/products/*.yaml`.
- `empty-object` (`empty_object.go`) — rejects new direct `NestedObject` fields with `properties: []`, explicit `allow_empty_object`/`send_empty_value` on `EmptyObject`, and missing or dropped empty-block flags on `EmptyObject` promotions and `NestedObject` edits in `mmv1/products/*.yaml` / `*.yml`.
- `protobuf-duration` (`protobuf_duration.go`) — rejects new `duration_to_seconds.go.tmpl` expanders, `String` fields with `tpgresource.DurationDiffSuppress`, and writable `String`/`Array<String>` fields describing a protobuf duration in `mmv1/products/*.yaml` / `*.yml` (use `type: Duration`).
- `unguarded-beta-test` (`unguarded_beta_test_rule.go`) — rejects `google-beta` provider / `ProtoV5ProviderBetaFactories` references in plain `services/*_test.go` files (must use `*_test.go.tmpl` with a version guard).
- `time-sleep-in-test` (`time_sleep_in_test_rule.go`) — rejects raw `time.Sleep(...)` in handwritten service tests and test-only template fragments (use `acctest.Sleep` / `acctest.SleepTestCheckFunc`).
- `go-duration-parse` (`go_duration_parse_rule.go`) — rejects new `time.ParseDuration`, `verify.Validate*GoDuration`, and `fwvalidators` Go-duration validator references in non-test service Go files and runtime templates under `mmv1/templates/terraform/`.
- `unjustified-skip` (`unjustified_skip_go.go`) — requires a justification comment for bare `t.Skip` / `t.Skipf` / `t.SkipNow` / `acctest.SkipIfVcr` / `acctest.SkipTestUntil` calls in Go tests.
- `default-logging-mutation` (`default_logging_mutation_rule.go`) — rejects mutating `_Default`/`_Required` via `google_logging_project_sink` or `google_logging_project_bucket_config` in tests and samples without an ephemeral `google_project`.
- `test-func-naming` (`test_func_naming.go`) — enforces `TestAcc...` naming for acceptance tests invoking `VcrTest`/`resource.Test` and rejects the `TestAcc` prefix on pure unit tests.
- `direct-resource-test` (`direct_resource_test_rule.go`) — rejects direct `resource.Test` / `resource.ParallelTest` calls in handwritten Go tests (use `acctest.VcrTest` instead).
- `fragment-package-decl` (`fragment_package_decl.go`) — rejects `package` declarations inside injected Go template fragments under `mmv1/templates/terraform/<subdir>/`.
- `duplicate-constant-func` (`duplicate_constant_func.go`) — flags top-level helper functions added to both `constants/` or `custom_code/` templates and handwritten `*_test.go{,.tmpl}` files in the same diff.

## Adding a rule

1. Add `<rule>.go` defining a `Rule` value (name, git pathspecs, and `Check([]ChangedFile) ([]Finding, error)` function) and `<rule>_test.go` with unit tests.
2. Register the rule in `allRules` in `lint.go` (`Pathspecs()` is derived automatically from registered rules).
3. Document the rule in the list above.
