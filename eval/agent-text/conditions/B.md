# CLAUDE.md

Guidance for working in this repository.

## What flamconf is

A dotfile manager CLI written in Go. It must work on Linux and macOS, and
Windows support through the same CLI is a goal: never add a feature that only
works on one platform without a plan for the others.

The user keeps their configs in a **registry**: a git repo (or local folder)
with a `registry.yaml` and one folder per module, each described by a
`module.yaml`. flamconf installs the modules the user picks, filling in
templates with that machine's details. User docs live in `docs/` (install,
quickstart, registry reference, commands, how files are installed), with a
short overview in the README; keep them in sync with the code. `docs/` is
published as a site (`mkdocs.yml`, `.github/workflows/docs.yml`): list each
new page in the `nav` of `mkdocs.yml`, and link files outside `docs/` by
their GitHub URL, since relative links out of `docs/` break on the site.

## Design decisions (settled, don't revisit without asking)

- **Go**, with cobra for the CLI and `gopkg.in/yaml.v3` for config.
- **YAML** for every file a user writes (`registry.yaml`, `module.yaml`,
  machine config).
- **Templates**: files ending in `.tmpl` are rendered with Go's
  `text/template`, filled with machine facts and module variables, into
  flamconf's `rendered` folder (`config.RenderedDir`). Other files are used
  as is from the registry.
- **Symlink managed files by default.** Each installed file is a symlink: to
  the registry file, or to the rendered copy for a template. A file entry can
  set `install: copy` (default `link`) for software that handles symlinks
  badly; it is then a real copy that flamconf still tracks and updates.
  Folder trees are linked file by file inside real folders, never as one
  folder link, so files an app writes next to them don't land in the registry.
- **Windows**: symlinks need Developer Mode (or an elevated shell). Where
  symlinks can't be created (on any OS), `install` installs copies instead
  and warns, naming each one; never silently. A later install turns them
  back into links once symlinks work (decided by the user, 2026-11-27).
- A file entry can be **a single file or a whole folder tree** (`src` ending
  in `/`).
- `mode: managed` (default): flamconf owns the file, links it, tracks it,
  updates and removes it. `mode: once`: a plain **copy**, created only if
  missing, never tracked or touched again (for user-owned files like
  `~/.zshrc.user`; a link would make the user's edits change the registry).
- **Layered registries**: `init` sets the base registry and `layer add`
  stacks more on top (machine config `layers:`, lowest first; repeated
  `--registry` does the same for one command). A module in a higher layer
  replaces the same-named module below it as a whole (module-level, not
  file-level, override); requirements are checked across the stacked layers.
- **No install hooks.** Modules may list `commands`, which flamconf only
  prints for the user to run. flamconf never executes them.
- `dest` and `run` take a single string or a map keyed by `linux`, `darwin`,
  `windows` (Go's `runtime.GOOS` names). A platform missing from the map skips
  that entry on that platform. A file entry's `when: {os, arch}` limits it to
  matching machines (Go's `GOOS`/`GOARCH` names).
- **Secrets** (decided by the user, 2026-11-27): templates call
  `{{ secret "name" }}`, looked up in `FLAMCONF_SECRET_<NAME>`, then the
  private `secrets.yaml` in the config folder, then an optional
  `secrets.command` from the machine config (never from the registry, never
  through a shell). Files rendered with a secret are written `0600`, and
  `diff` never prints them. Secrets never go in the registry.

## Layout

```
cmd/flamconf/        main package, thin entry point, and the end-to-end tests (testdata/script)
internal/cli/        cobra commands, one file per command (+ _test.go)
internal/config/     machine config, install state and flamconf's folders (registry clone, rendered templates, backups)
internal/registry/   loading and validating registry.yaml and module.yaml, platform helpers, git clones and submodules, scaffolding new registries (scaffold/), adding adopted files
internal/render/     filling templates and dest paths with machine facts and variables
internal/secrets/    looking up template secrets (env, secrets file, command)
internal/install/    planning and applying installs, resolving variables, tracking installed files, status, adopt, save
internal/backup/     keeping files moved out of the way, and putting them back
internal/diff/       unified diffs of text, for `flamconf diff`
internal/doctor/     turning status and missing tools into findings, for `flamconf doctor`, and linting registries, for `flamconf lint`
internal/editor/     finding the user's editor and opening files in it, for `flamconf edit`
internal/watch/      reporting changes to the registry folders (every layer), debounced, for `flamconf watch`
examples/registry/   a complete example registry, used by tests
docs/                user documentation, linked from the README
scripts/sandbox/     Docker image for trying flamconf by hand (scripts/sandbox.sh)
scripts/completions.sh  shell completions for the release archives (run by GoReleaser)
Casks/, bucket/      Homebrew cask and Scoop manifest, written by each release: don't edit by hand
```

Keep packages under `internal/`. Put logic in the domain packages and keep
`internal/cli` to flag parsing, wiring and output.

## Cross-platform rules

- Use `path/filepath` for filesystem paths and `path` only for
  registry-relative, slash-separated paths in YAML.
- Expand `~` and locate flamconf's folders with `os.UserHomeDir` and
  `os.UserConfigDir`; don't hard-code `/home` or `$HOME`. Don't keep anything
  installed files link to in a cache folder: the OS or the user may clear it.
- Don't assume `\n` line endings in input or shell features in output; the
  repo stores text with LF (`.gitattributes`).
- Read `runtime.GOOS`/`runtime.GOARCH` only in `internal/cli` (as flag
  defaults, or for checks on the real machine) and pass `goos`/`goarch` down;
  domain packages take them as parameters and use the platform helpers in
  `internal/registry`, so commands can be previewed with `--os` (and `--arch`
  for `show`).
