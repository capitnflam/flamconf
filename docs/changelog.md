# Changelog

What changed in each release of flamconf, newest first. The
[GitHub releases](https://github.com/capitnflam/flamconf/releases) list every
change, with links to the pull requests; changes made since the latest
release are in
[the comparison with main](https://github.com/capitnflam/flamconf/compare/v0.2.2...main).

To upgrade, see [Installing flamconf](install.md).

## v0.2.2

*2026-11-28.* Security fixes. Upgrading is recommended.

- A value from `env` in a template can no longer bypass the protections for
  [secrets](registry.md#secrets): the file is written `0600` and `diff` doesn't
  print it.
- Registry files that are links pointing outside the registry are refused.
- A file's permission is narrowed before a secret is written to it, so the
  secret is never readable by others, not even briefly.

## v0.2.1

*2026-11-28.*

- The machine config and install state are written atomically, so a crash or
  a full disk can't leave them half written.
- The sandbox (`scripts/sandbox.sh`) uses the Go release that `go.mod` asks for.

## v0.2.0

*2026-11-28.*

- [`flamconf layer`](commands.md#layer) stacks registries, such as a personal
  one on a team one; a module in a higher layer replaces the one below it.
  Repeat `--registry` to do the same for one command.
- [`flamconf watch`](commands.md#watch) installs again each time the registry
  changes, while you edit it.
- A Docker sandbox for trying flamconf by hand (`scripts/sandbox.sh`).

## v0.1.0

*2026-11-28.* The first release.

- Commands: `init` (and `init --new` to start a registry), `list`, `show`,
  `install`, `status`, `diff`, `doctor`, `lint`, `update`, `uninstall`,
  `adopt`, `edit`, `save`, `restore` and `completion`.
- Files are linked by default, or copied with `install: copy`; copies are
  used, with a warning, where symlinks can't be created.
- Templates filled with machine facts, module variables and
  [secrets](registry.md#secrets).
- [Install files](commands.md#install-files) with per-machine profiles.
- File entries limited to some machines with [`when`](registry.md#conditions).
- `--backup` keeps files in the way in a backups folder, and `restore` puts
  them back.
- Shell completions, shipped in the release archives.
