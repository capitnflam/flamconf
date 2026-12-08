# CLAUDE.md

flamconf is a dotfile manager CLI in Go. A user's configs live in a
registry: a `registry.yaml` and one folder per module, each with a
`module.yaml` (see docs/registry.md). `go test ./...` also checks this
repository's conventions (`internal/conventions`); run it with
`go vet ./...` and `gofmt -l .` before committing.

Judgment calls the checks can't make:

- The same CLI supports Linux, macOS and Windows: never add a feature for
  one platform without a plan for the others.
- Settled design; don't revisit it without asking the user: Go with cobra
  and yaml.v3; YAML for every file a user writes; installed files are
  symlinks by default (copies where symlinks can't be made, with a warning
  naming each); folder trees are linked file by file, never as one folder
  link; no install hooks (module `commands` are only printed); secrets
  never go in the registry.
- Put logic in the domain packages under `internal/`; keep `internal/cli`
  to flags, wiring and output.
- Use `path/filepath` for filesystem paths and `path` only for
  slash-separated registry paths. Don't assume `\n` line endings in input.
- Every behaviour change comes with tests. When a command changes what
  lands on the user's disk, add or extend an end-to-end scenario in
  `cmd/flamconf/testdata/script`.
- Keep `docs/` (the published user docs) in sync with the code.
- Git: Conventional Commits; atomic commits that each build and pass
  tests; one fix or feature per PR.
- Releases: only the user pushes tags. Before one, add a
  `docs/changelog.md` section from `git log <previous tag>..main`, in user
  terms, and mark a feature added after v0.1.0 in its doc section with
  "*Added in [vX.Y.Z](changelog.md#vxyz).*".
