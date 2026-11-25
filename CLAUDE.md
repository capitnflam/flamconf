# CLAUDE.md

Guidance for working in this repository.

## What flamconf is

A dotfile manager CLI written in Go. It must work on Linux and macOS, and
Windows support through the same CLI is a goal: never add a feature that only
works on one platform without a plan for the others.

The user keeps their configs in a **registry**: a git repo (or local folder)
with a `registry.yaml` and one folder per module, each described by a
`module.yaml`. flamconf installs the modules the user picks, filling in
templates with that machine's details. The README documents the registry
format; keep it in sync with the code.

## Design decisions (settled, don't revisit without asking)

- **Go**, with cobra for the CLI and `gopkg.in/yaml.v3` for config.
- **YAML** for every file a user writes (`registry.yaml`, `module.yaml`,
  machine config).
- **Templates**: files ending in `.tmpl` are rendered with Go's
  `text/template`, filled with machine facts and module variables. Other files
  are copied as is.
- **Copy, never symlink.** Installed files are real copies.
- A file entry can be **a single file or a whole folder tree** (`src` ending
  in `/`).
- `mode: managed` (default): flamconf owns the file, tracks it, updates and
  removes it. `mode: once`: created only if missing, never tracked or touched
  again (for user-owned files like `~/.zshrc.user`).
- **No install hooks.** Modules may list `commands`, which flamconf only
  prints for the user to run. flamconf never executes them.
- `dest` and `run` take a single string or a map keyed by `linux`, `darwin`,
  `windows` (Go's `runtime.GOOS` names). A platform missing from the map skips
  that entry on that platform.
- **Secrets are out of scope for now.** Don't add secret handling.

## Layout

```
cmd/flamconf/        main package, thin entry point
internal/cli/        cobra commands, one file per command (+ _test.go)
internal/config/     machine config and flamconf's folders (registry clone, rendered templates)
internal/registry/   loading and validating registry.yaml and module.yaml
examples/registry/   a complete example registry, used by tests
```

Keep packages under `internal/`. Put logic in the domain packages and keep
`internal/cli` to flag parsing, wiring and output.

## Build, test, lint

```sh
go build ./...
go test ./...
go vet ./...
gofmt -l .            # must print nothing
go run ./cmd/flamconf --registry examples/registry list
```

CI (`.github/workflows/ci.yml`) runs vet, tests and a build on Linux, macOS
and Windows, plus a gofmt check on Linux. Run `gofmt -w` on files you touch
and make sure `go vet ./...` and `go test ./...` pass before committing.

## Cross-platform rules

- Use `path/filepath` for filesystem paths and `path` only for
  registry-relative, slash-separated paths in YAML.
- Expand `~` and locate flamconf's folders with `os.UserHomeDir` and
  `os.UserConfigDir`; don't hard-code `/home` or `$HOME`. Don't keep anything
  installed files link to in a cache folder: the OS or the user may clear it.
- Don't assume `\n` line endings in input or shell features in output; the
  repo stores text with LF (`.gitattributes`).
- Branch on `runtime.GOOS` only through the platform helpers in
  `internal/registry`, so commands can be previewed for another OS with
  `--os`.

## Tests

- Every behaviour change comes with tests. Use table-driven tests where it fits.
- Tests must not touch the real home or config folders. In CLI tests, call
  `isolate(t)` (sets `FLAMCONF_CONFIG_DIR` to a temp dir) and use
  `t.TempDir()` for any destination.
- Tests must pass on all three OSes; avoid hard-coded separators and
  Unix-only permissions assumptions.
- When the registry format changes, update `examples/registry` and the README
  in the same change.

## Git conventions

- Commit messages follow [Conventional Commits](https://www.conventionalcommits.org/):
  `feat(scope): ...`, `fix: ...`, `docs: ...`, `test: ...`, `refactor: ...`,
  `ci: ...`, `chore: ...`. Scopes are usually the package (`cli`, `registry`,
  `config`) or area.
- Commits are **atomic**: one logical change each, and every commit builds and
  passes tests on its own.
- Each PR covers **one** bugfix, feature, etc. Split unrelated work into
  separate PRs.
- PR titles follow Conventional Commits too.
