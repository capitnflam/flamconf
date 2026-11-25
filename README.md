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
  - src: zshrc.user            # created only if missing, never tracked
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
