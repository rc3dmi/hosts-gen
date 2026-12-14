# hosts-gen: agent notes

Go CLI that renders and validates Linux hosts files. See README.md for behavior.

## Layout

- `cmd/hosts-gen/main.go`: CLI (stdlib `flag`), exit codes, atomic write.
- `internal/render`: template engine, `include`/`raw`/`domains`/`withWWW`/`entries` wiring, `os.Root` access.
- `internal/domains`: list parsing, `Load`, `WithWWW`, `Entries`.
- `internal/hostsfile`: hostname/IP validation, output validation, normalization.
- `testdata/golden/<case>/{root/,data.json,want.hosts}`: golden cases. A case with `want.err` (substring of the expected error) is an error case.
- `e2e/`: build tag `e2e`. Builds the real binary and runs it.
- `scripts/container-e2e.sh`: fedora container check (podman or docker).

## Tasks (mise)

`build`, `test`, `test:unit`, `test:e2e`, `test:e2e:container`, `lint`, `fmt`, `golden:update`, `release:snapshot`.
Always run through `mise run ...`. Leave two CPU cores free for heavy runs.

## Rules

- Zero third-party dependencies in `go.mod`.
- Output must be deterministic (sort everything, no timestamps, no map iteration order).
- Every file access goes through `os.OpenRoot`. Never use `os.Open` for template or list paths.
- Errors must name file and line where possible.
- Keep `internal/` coverage at 85% or more.
- After changing the example template, update `testdata/golden/example`, run `mise run golden:update`, and keep README.md in sync.
- Lint must report 0 findings. Commits use conventional commits, with no co-author trailer.
- Do not commit HTML or plan files.
