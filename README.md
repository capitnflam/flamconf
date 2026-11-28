# flamconf

A dotfile manager CLI for Linux, macOS and Windows. You keep your configs in a
**registry** (a git repo or folder), and flamconf installs the modules you pick
on each machine, filling in templates with that machine's details.

> Status: early. `init`, `list`, `show`, `install`, `status`, `diff`,
> `update` and `uninstall` work.

## Install

On macOS or Linux, with [Homebrew](https://brew.sh):

```sh
brew tap capitnflam/flamconf https://github.com/capitnflam/flamconf
brew install --cask flamconf
```

On Windows, with [Scoop](https://scoop.sh):

```powershell
scoop bucket add flamconf https://github.com/capitnflam/flamconf
scoop install flamconf/flamconf
```

Or download the archive for your system from the
[releases page](https://github.com/capitnflam/flamconf/releases) (Linux,
macOS and Windows, on amd64 and arm64), unpack it and put `flamconf` (or
`flamconf.exe`) somewhere on your `PATH`. `checksums.txt` lists each
archive's SHA-256.

With Go installed, you can instead build it yourself:

```sh
go install github.com/capitnflam/flamconf/cmd/flamconf@latest
```

### Shell completions

`flamconf completion <shell>` prints a completion script for `bash`, `zsh`,
`fish` or `powershell`. It completes commands, flags, module names from your
registry (and installed modules for `uninstall`) and `--os` platforms. See
`flamconf completion <shell> --help` for where to load it. Homebrew installs
the bash, zsh and fish scripts for you. The release archives (and Scoop's
install folder) hold all four in `completions/`. To write one yourself:

```sh
flamconf completion bash > ~/.local/share/bash-completion/completions/flamconf
flamconf completion zsh > "${fpath[1]}/_flamconf"
flamconf completion fish > ~/.config/fish/completions/flamconf.fish
```

```powershell
flamconf completion powershell | Out-String | Invoke-Expression   # add to $PROFILE
```

## Usage

```sh
flamconf init https://github.com/you/dotfiles   # or a local folder
flamconf list                                   # modules in the registry
flamconf show zsh                               # files, variables, suggested commands
flamconf show nvim --os windows                 # the same, as seen on another OS
flamconf install zsh nvim                       # install modules (and what they require)
flamconf install --file machine.yaml            # install the modules and answers in a file
flamconf install --dry-run                      # what reinstalling would change
flamconf install                                # bring installed modules up to date
flamconf status                                 # which installed files match the registry
flamconf diff                                   # what install would change, as a diff
flamconf doctor                                 # drifted files, broken links, missing tools
flamconf update                                 # pull the registry, show what changed, install again
flamconf uninstall nvim                         # remove a module's files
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
tools: [zsh]                   # programs the files are for; see `flamconf doctor`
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

`tools` names the programs the module's files are for. flamconf doesn't
install them: `flamconf doctor` reports the ones it can't find on `PATH`,
with the module's suggested `commands` to install them. Like `dest`, each
entry is one name, or a map keyed by platform for a program named
differently on each (`{linux: fdfind, darwin: fd}`).

`dest` and `run` take either one string for every platform, or a map keyed by
`linux`, `darwin` and `windows`. A platform missing from the map skips that
entry there.

`mode` is `managed` (the default: flamconf owns the file and keeps it up to
date) or `once` (flamconf creates the file if it is missing and then leaves it
alone).

## Installing

`flamconf install <module>...` installs the named modules, after the modules
they `require`. Run with no module named, it installs again the modules
already on this machine, which brings them up to date with the registry.

The first time a module is installed, flamconf asks for each of its
variables (an empty answer takes the default) and saves the answers in the
machine config, so they are asked only once. `--set module.variable=value`
gives or changes an answer without asking, for example
`flamconf install git --set git.email=me@example.com`.

Before changing anything, flamconf checks every destination. If a file it did
not create is in the way, nothing is installed and the files are listed. Move
them yourself, or pass `--backup` to have flamconf rename each one to
`<name>.flamconf-bak` first. A file that already holds exactly what flamconf
would install is simply replaced. `--dry-run` (`-n`) shows what would change.

At the end, flamconf prints the modules' suggested `commands`. It never runs
them.

### Install files

To set up a machine the same way every time, list its modules and your
answers in an install file and pass it with `--file` (`-f`):

```yaml
# machine.yaml
modules:
  git:
    vars:
      email: me@example.com    # git's `name` is not given, so it is asked
  nvim:                        # a module with nothing to answer
```

```sh
flamconf install --file machine.yaml
```

The file can answer all of a module's variables, some, or none: the ones it
leaves out are asked (or saved answers are used), as for any install. So the
file can hold what is the same everywhere and leave per-machine values to be
asked. An answer in the file replaces a saved one, and `--set` beats both.
Modules named on the command line are installed as well as the file's.
A module or variable the registry doesn't have, or an unknown field, is an
error, so a typo can't slip through. See
[`examples/machine.yaml`](examples/machine.yaml).

## Templates

Files ending in `.tmpl` are rendered with Go's
[`text/template`](https://pkg.go.dev/text/template), and installed without
the `.tmpl` suffix when they are inside a folder tree. A template sees:

| Field | Value |
| --- | --- |
| `{{ .OS }}` | `linux`, `darwin` or `windows` |
| `{{ .Arch }}` | CPU architecture, such as `amd64` or `arm64` |
| `{{ .Hostname }}` | the machine's name |
| `{{ .User }}` | your login name |
| `{{ .Home }}` | your home folder |
| `{{ .Module }}` | the module's name |
| `{{ .Vars.name }}` | the module's variable `name` |
| `{{ env "NAME" }}` | the environment variable `NAME` |
| `{{ secret "name" }}` | the secret `name`, from this machine (see [Secrets](#secrets)) |

```
[user]
  name = {{ .Vars.name }}
{{- if eq .OS "windows" }}
[core]
  autocrlf = true
{{- end }}
```

Using a variable the module does not declare is an error, so a typo stops the
install instead of writing an empty value.

`dest` values are templates too, so a destination can use the same fields,
such as `'{{ env "LOCALAPPDATA" }}/nvim'`. In a `dest`, `env` fails if the
variable is not set. A leading `~` is your home folder, and a `dest` must
start with `~` or be an absolute path.

## Secrets

A template can use a secret, such as an API token, with
`{{ secret "name" }}`. Secrets never go in the registry: each machine
provides its own, and flamconf looks for each one in this order:

1. The environment variable `FLAMCONF_SECRET_<NAME>`: the name in capitals,
   with `.` and `-` turned into `_`. `npm.token` is `FLAMCONF_SECRET_NPM_TOKEN`.
2. `secrets.yaml` in flamconf's config folder (see below), as `name: value`
   pairs. Only you may read it: on Linux and macOS flamconf refuses a file
   others can read, so run `chmod 600` on it.

   ```yaml
   npm.token: npm_abc123
   ```

3. A command you set in the machine config (`config.yaml`), such as your
   password manager's CLI. `{name}` in an argument is replaced by the
   secret's name; with no `{name}`, the name is added at the end. Its
   output, without the final newline, is the secret. It runs directly, not
   through a shell, and can ask you to unlock.

   ```yaml
   secrets:
     command: [pass, show, "dotfiles/{name}"]
     # or: [op, read, "op://Private/{name}/credential"]
   ```

A secret found nowhere stops the install, naming where it can go. Secret
names are letters, digits, `.`, `_` and `-`. A `dest` can't use secrets.

A file rendered with a secret is written readable only by you (mode `0600`,
which Windows ignores): the rendered copy a link points to, and any copy.
`flamconf diff` doesn't show such files' contents, only that they differ.
`status` and `diff` render templates like install does, so they look secrets
up too. See [`examples/registry/npm`](examples/registry/npm).

The secrets command comes only from your machine config, never from the
registry; modules still can't make flamconf run anything.

## How files are installed

Managed files are **symlinks** by default, so editing an installed file edits the
registry, ready to commit:

- A plain file links straight to the file in the registry.
- A `.tmpl` file is rendered into flamconf's `rendered` folder (see below), and
  the installed file links to that rendered copy. Change the template in the
  registry, not the rendered file, which is overwritten on the next install.
- A folder tree is linked file by file: flamconf creates real folders at the
  destination and links each file inside them, so files an app adds there stay
  out of the registry.

Some software does not handle symlinks well (it replaces the link with a plain
file when it saves, or refuses to follow it). For those files, set
`install: copy` on the entry: flamconf then installs a real copy (rendered, for
a template) and still tracks, updates and removes it. Edits to a copy don't
reach the registry, so make them in the registry instead. `install` is `link`
(the default) or `copy`.

flamconf remembers the managed files it installed (the state file, see
below). On the next install it updates them, and removes the ones a module no
longer lists. It never overwrites a copy you edited: that is reported as a
file in the way. A dropped copy you edited stays where it is, no longer
tracked.

`once` files are always plain **copies**: they belong to you from the moment
they are created, so editing them never touches the registry. `install: link`
is an error on a `once` entry.

On Windows, creating symlinks needs
[Developer Mode](https://learn.microsoft.com/windows/apps/get-started/enable-your-device-for-development)
or an elevated shell. Without it (or on any system where symlinks can't be
created), flamconf installs the files that should be links as copies
instead, and warns you, listing each one as
`(copy, as symlinks can't be created)`. They are tracked and updated like any
`install: copy` file, so edits to them don't reach the registry, and one you
edited is never overwritten. Once symlinks work, the next `flamconf install`
turns them back into links.

## Checking installed files

`flamconf status` lists each file of the installed modules (or of the modules
you name) and how it compares with what `flamconf install` would put there.
It changes nothing.

| State | Meaning | What install does |
| --- | --- | --- |
| `in sync` | exactly what install would produce | nothing |
| `missing` | not there | creates it |
| `out of date` | a template's output or a copied file changed in the registry, or the entry now installs differently | updates it |
| `broken` | the link is right, but its rendered copy is gone | puts it back |
| `edited` | a copy flamconf installed was changed since | leaves it alone |
| `replaced` | a link flamconf installed was replaced by a plain file (some apps do this when they save) | leaves it alone |
| `retargeted` | a link flamconf installed now points somewhere else | leaves it alone |
| `in the way` | a file flamconf did not create | leaves it alone, unless `--backup` |
| `yours` | a `once` file that is there | leaves it alone |
| `dropped` | a file flamconf installed that the module no longer lists | removes it, or stops tracking it if it changed |

Templates are checked with the variable answers saved for this machine. A
module with a variable that has no saved answer and no default can't be
checked until you install it.

`flamconf diff` shows the same files as unified diffs, from what is installed
now to what `flamconf install` would put there. A missing file shows as new,
and a file install would remove as deleted. Files install won't overwrite
(edited copies, replaced or retargeted links, files in the way) are shown
too, under a note, so you can see what you would lose, or copy your changes
back into the registry. Notes about modules that can't be checked go to
standard error, so the output can be saved as a patch.

## Finding problems

`flamconf doctor` checks the installed modules (or the modules you name) and
lists what needs fixing, with what to do about each:

- files that drifted from the registry, in any `flamconf status` state other
  than `in sync` or `yours`: missing or out of date files, broken links,
  edited copies, links that were replaced or retargeted, files in the way;
- files installed as copies because symlinks can't be created, and whether
  symlinks can be created now (warnings);
- the `tools` a module lists that aren't on `PATH`, with the module's
  suggested `commands` to install them;
- modules that can't be checked, such as one no longer in the registry.

It changes nothing. It exits with status 1 when it finds a problem, so it can
run in scripts; warnings alone don't fail it.

```console
$ flamconf doctor
git: ok
nvim
  problem: ~/.config/nvim/init.lua: missing
    fix: run `flamconf install nvim`
  problem: `nvim` is not on PATH
    fix: install it; the module suggests:
      brew install neovim

error: found 2 problems
```

## Updating

`flamconf update` pulls the latest registry, lists the commits and files it
brought, and then installs the modules on this machine again, as
`flamconf install` with no module named does. `--dry-run` (`-n`) fetches and
lists the commits it would pull, without pulling them.

A registry cloned by `flamconf init` is fast-forwarded to its upstream, with
its submodules. flamconf never merges or rebases. Installed links point into
the clone, so files you edit through them change the clone: commit and push
those edits (or stash them) when update says the clone can't be
fast-forwarded. A registry in a local folder is yours to update with git or
otherwise, so update uses it as it is. `--backup` works as for install.

## Uninstalling

`flamconf uninstall <module>...` removes the files flamconf installed for the
named modules, the rendered copies of their templates, and their saved
variable answers. It works from what flamconf recorded installing, so a module
can be uninstalled after it was removed from the registry.

Nothing you changed is lost: a copy you edited, or a link an app replaced
with a plain file, is left where it is and no longer tracked. Files created
only if missing (`mode: once`, such as `~/.zshrc.user`) are yours, and
uninstall never touches them. Folders flamconf created for a folder tree are
left in place.

A module that another installed module `requires` can only be uninstalled
together with it, for example `flamconf uninstall zsh git`. `--dry-run`
(`-n`) shows what would be removed.

## Where flamconf keeps its files

| What | Where | Override |
| --- | --- | --- |
| Machine config (`config.yaml`: registry, installed modules, variable answers) | your OS config folder + `/flamconf` | `FLAMCONF_CONFIG_DIR` |
| Installed files (`state.yaml`) | the same folder | `FLAMCONF_CONFIG_DIR` |
| Cloned registry | the same folder + `/registry` | `FLAMCONF_CONFIG_DIR` |
| Rendered templates | the same folder + `/rendered` | `FLAMCONF_CONFIG_DIR` |
| Secrets for templates (`secrets.yaml`, yours to write) | the same folder | `FLAMCONF_CONFIG_DIR` |

## Development

```sh
go test ./...
go run ./cmd/flamconf --registry examples/registry list
```

CI runs the tests on Linux, macOS and Windows, and builds every release
binary with [GoReleaser](https://goreleaser.com) to check that they build.

To release, push a tag such as `v0.1.0`. The release workflow runs the tests on
all three OSes again, then GoReleaser builds the archives and publishes them
with a changelog on the GitHub release. Try it locally with
`goreleaser release --snapshot --clean`.
