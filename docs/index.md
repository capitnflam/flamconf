# flamconf

flamconf is a dotfile manager for Linux, macOS and Windows. You keep your
configs in a **registry** (a git repo or folder), and flamconf installs the
modules you pick on each machine, filling in templates with that machine's
details.

- Installed files are **symlinks** into the registry, so editing one edits
  the registry, ready to commit. A file can be a real copy instead, for
  programs that handle links badly, and some files can be created once and
  then left to you.
- **Templates** (Go `text/template`) fill in the OS, hostname, per-machine
  answers and **secrets** kept out of the registry.
- flamconf never runs anything from the registry: modules can only
  **suggest** commands for you to run.
- `status`, `diff` and `doctor` show what drifted, and `update` pulls the
  registry and installs again.

## Where to start

- [Installing flamconf](install.md): Homebrew, Scoop, release downloads,
  `go install`, shell completions.
- [Quickstart](quickstart.md): make a registry, install it, change it.
- [Registry reference](registry.md): `registry.yaml` and every
  `module.yaml` field: files and folder trees, links and copies, once-only
  files, templates, secrets, tools and suggested commands.
- [Commands](commands.md): every command and flag, install files, and the
  `status` states.
- [How files are installed](files.md): tracking, files in the way, the
  Windows copy fallback, and where flamconf keeps its files.
- [`examples/registry`](https://github.com/capitnflam/flamconf/tree/main/examples/registry):
  a registry using every feature.

The source is on [GitHub](https://github.com/capitnflam/flamconf).
