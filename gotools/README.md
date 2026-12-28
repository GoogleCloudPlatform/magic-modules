# `gotools`

Pinned upstream Go CLI tools used by CI and local scripts, managed via Go `tool`
directives in `go.mod` / `go.sum`.

Keeping upstream tools here separates their transitive dependencies from custom
in-repo Go tools under `tools/` (and avoids triggering `tools/**` CI workflows
when bumping an upstream CLI).

## Usage

Run tools from the repository root with `go -C gotools tool <name>`:

```bash
go -C gotools tool yamlfmt -conf ../.yamlfmt -lint ../mmv1/products
```

Or via `Makefile` shortcuts (`make lint-yaml`, `make format-yaml`).

## Adding or updating a tool

```bash
cd gotools
go get -tool <module/cmd/tool>@<version>
go mod tidy
```

Keep the `go` directive in `gotools/go.mod` aligned with the Go version used in
`.github/workflows/unit-test-mmv1.yml`.
