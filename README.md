# flamconf

A dotfile manager CLI for Linux, macOS and Windows. You keep your configs in a
**registry** (a git repo or folder), and flamconf installs the modules you pick
on each machine, filling in templates with that machine's details.

> Status: early. `init`, `list` and `show` work. Templating, `install`,
> `status`, `diff`, `update` and `uninstall` are next.

## Install

```sh
go install github.com/capitnflam/flamconf/cmd/flamconf@latest
```

## Usage

```sh
flamconf init https://github.com/you/dotfiles   # or a local folder
flamconf list                                   # modules in the registry
flamconf show zsh                               # files, variables, suggested commands
flamconf show nvim --os windows                 # the same, as seen on another OS
```

A git registry is cloned with its submodules, so a module can live in its own
repo. For a local folder, run `git submodule update --init --recursive` there
yourself; `init` warns about any submodule folder that is still empty.

Any command can use a registry folder directly with `--registry <path>`
instead of the one set by `init`.

## Registry format

A registry is a folder with a `registry.yaml` and one sub-folder per module.
See [`examples/registry`](examples/registry) for a complete example.

```
my-dotfiles/
  registry.yaml          # name: my-dotfiles
  zsh/
    module.yaml
    zshrc.tmpl
    zsh.d/
    zshrc.user
```

```yaml
name: zsh
description: Zsh shell config
platforms: [linux, darwin]     # omit for all platforms
requires: [git]                # other modules installed first
variables:
  editor:
    prompt: Default editor
    default: nvim
files:
  - src: zshrc.tmpl            # one file; .tmpl files are rendered
    dest: ~/.zshrc
  - src: zsh.d/                # a whole folder tree
    dest: ~/.config/zsh
    install: copy              # real copies instead of links (default: link)
  - src: zshrc.user            # copied only if missing, never tracked
    dest: ~/.zshrc.user
    mode: once
commands:                      # printed for you to run; flamconf never runs them
  - description: Install zsh
    run:
      linux: sudo apt install zsh
      darwin: brew install zsh
```

`dest` and `run` take either one string for every platform, or a map keyed by
`linux`, `darwin` and `windows`. A platform missing from the map skips that
entry there.

`mode` is `managed` (the default: flamconf owns the file and keeps it up to
date) or `once` (flamconf creates the file if it is missing and then leaves it
alone).

## How files are installed

Managed files are **symlinks** by default, so editing an installed file edits the
registry, ready to commit:

- A plain file links straight to the file in the registry.
- A `.tmpl` file is rendered into flamconf's `rendered` folder (see below), and
  the installed file links to that rendered copy. Change the template in the
  registry, not the rendered file, which is overwritten on the next update.
- A folder tree is linked file by file: flamconf creates real folders at the
  destination and links each file inside them, so files an app adds there stay
  out of the registry.

Some software does not handle symlinks well (it replaces the link with a plain
file when it saves, or refuses to follow it). For those files, set
`install: copy` on the entry: flamconf then installs a real copy (rendered, for
a template) and still tracks, updates and removes it. Edits to a copy don't
reach the registry, so make them in the registry instead. `install` is `link`
(the default) or `copy`.

`once` files are always plain **copies**: they belong to you from the moment
they are created, so editing them never touches the registry. `install: link`
is an error on a `once` entry.

On Windows, creating symlinks needs
[Developer Mode](https://learn.microsoft.com/windows/apps/get-started/enable-your-device-for-development)
or an elevated shell. Without it, `flamconf install` stops and tells you so.

## Where flamconf keeps its files

| What | Where | Override |
| --- | --- | --- |
| Machine config (`config.yaml`) | your OS config folder + `/flamconf` | `FLAMCONF_CONFIG_DIR` |
| Cloned registry | the same folder + `/registry` | `FLAMCONF_CONFIG_DIR` |
| Rendered templates | the same folder + `/rendered` | `FLAMCONF_CONFIG_DIR` |

## Development

```sh
go test ./...
go run ./cmd/flamconf --registry examples/registry list
```

CI runs the tests on Linux, macOS and Windows.
