# Registry reference

A **registry** is where you keep your configs: a git repo or a local folder
holding a `registry.yaml` and one folder per **module**. A module is a set of
files that install together, such as your zsh config, described by its
`module.yaml`. [`examples/registry`](https://github.com/capitnflam/flamconf/tree/main/examples/registry) is a complete
registry using every feature below.

## Layout

```
my-dotfiles/
  registry.yaml
  git/
    module.yaml
    gitconfig.tmpl
  zsh/
    module.yaml
    zshrc.tmpl
    zshrc.user
    zsh.d/
      aliases.zsh
      ls.zsh.tmpl
```

Every folder at the top of the registry that holds a `module.yaml` is a
module. Other folders, and folders whose name starts with `.` (such as
`.git`), are ignored. The module's name comes from its `module.yaml`, not
from the folder name, and two modules can't share a name.

A module folder can be a git submodule, so a module can live in its own repo.
`flamconf init` clones a git registry with its submodules, and `update` pulls
them. For a registry in a local folder, run
`git submodule update --init --recursive` there yourself; `init` warns about
any submodule folder that is still empty.

## `registry.yaml`

```yaml
name: my-dotfiles                 # required
description: My configs           # optional
variables:                        # optional: shared variables, see below
  email:
    prompt: Your email
```

`variables` declares [shared variables](#shared-variables): values several
modules need, such as your email, asked once per machine.

## `module.yaml`

```yaml
name: zsh
description: Zsh shell config
platforms: [linux, darwin]
requires: [git]
tools: [zsh]
variables:
  editor:
    prompt: Default editor
    default: nvim
files:
  - src: zshrc.tmpl
    dest: ~/.zshrc
  - src: zsh.d/
    dest: ~/.config/zsh
  - src: zshrc.user
    dest: ~/.zshrc.user
    mode: once
commands:
  - description: Install zsh
    run:
      linux: sudo apt install zsh
      darwin: brew install zsh
```

| Field | Required | Meaning |
| --- | --- | --- |
| `name` | yes | The module's name: lowercase letters, digits, `.`, `_` and `-`, starting with a letter or digit. |
| `description` | no | One line, shown by `list` and `show`. |
| `platforms` | no | The platforms the module supports: `linux`, `darwin`, `windows`. Omit it for all of them. See [Platforms](#platforms). |
| `requires` | no | Other modules installed before this one, and with it. See [Requiring other modules](#requiring-other-modules). |
| `tools` | no | Programs the module's files are for. See [Tools](#tools). |
| `variables` | no | Values asked once per machine and used in templates. See [Variables](#variables). |
| `uses` | no | Shared variables from `registry.yaml` the module's templates use. See [Shared variables](#shared-variables). |
| `files` | yes | What to install, at least one entry. See [Files](#files). |
| `commands` | no | Commands flamconf suggests you run. See [Suggested commands](#suggested-commands). |

An unknown field is an error, so a typo can't be silently ignored. flamconf
checks the whole registry whenever it loads it and lists every problem at
once, so you can fix them in one pass.

### Platforms

Platforms are named as Go names them: `linux`, `darwin` (macOS) and
`windows`. A module with `platforms` can't be installed on other platforms,
and `list` marks it `(not for <os>)` there.

Several fields take either **one value for every platform**, or **a map keyed
by platform**:

```yaml
dest: ~/.config/nvim              # the same everywhere

dest:                             # per platform
  linux: ~/.config/nvim
  darwin: ~/.config/nvim
  windows: '{{ env "LOCALAPPDATA" }}/nvim'
```

A platform missing from the map skips that entry on that platform. This works
for `dest`, `run` and each entry of `tools`.

`flamconf list --os <platform>` and `flamconf show <module> --os <platform>`
show a module as another platform sees it.

### Requiring other modules

`requires` names modules that must be installed with this one.
`flamconf install zsh` installs `git` first, then `zsh`. A module that
requires an unknown module, or modules that require each other in a loop,
make the registry invalid: every command that loads it, `list` and `doctor`
included, reports the problem. A required module can only be
[uninstalled](commands.md#uninstall) together with the modules that require
it.

### Variables

A variable is a value your templates need that differs between machines or
people, such as your git email.

```yaml
variables:
  email:
    prompt: Git email             # required: the question flamconf asks
  editor:
    prompt: Default editor
    default: nvim                 # optional: used when the answer is empty
```

The first time a module is installed, flamconf asks for each variable. An
empty answer takes the default, and a variable with no default must be
answered. Answers are saved in the machine config, so they are asked only
once. For each variable flamconf uses, in order: `--set module.name=value`,
the [install file](commands.md#install-files), the saved answer, your answer,
then the default.

Templates read a variable as `{{ .Vars.email }}`. Using a variable the module
doesn't declare is an error, so a typo stops the install instead of writing an
empty value.

A variable can say what answers it takes, and work out its default on each
machine:

```yaml
variables:
  sign:
    prompt: Sign commits
    type: bool                    # string (default), bool or int
    default: false
  shell:
    prompt: Login shell
    choices: [zsh, bash, fish]    # the only answers allowed
  email:
    prompt: Git email
    pattern: '[^@]+@[^@]+'        # a regular expression the whole answer matches
    default: '{{ env "EMAIL" }}'  # a template, filled with the machine's facts and env
  opener:
    prompt: Program that opens files
    default:                      # by platform, like dest
      linux: xdg-open
      darwin: open
```

| Field | Meaning |
| --- | --- |
| `type` | `string` (the default), `bool` or `int`. A `bool` answer is `yes`/`no` (or `true`/`false`, `y`/`n`, `1`/`0`), and templates get a real boolean, so `{{ if .Vars.sign }}` works. An `int` is a whole number. |
| `choices` | The only answers allowed. The prompt lists them. |
| `pattern` | For a string: a regular expression ([Go syntax](https://pkg.go.dev/regexp/syntax)) the whole answer must match. |
| `default` | Used when the answer is empty. It can be a template using the [template fields](#templates) and `env` (but not `.Vars` or secrets), and a map by platform; a platform left out has no default. A template that comes out empty, such as an unset environment variable, counts as no default. |

A typed answer is asked again until it fits. An answer given with `--set` or
in an install file that doesn't fit is an error, and a saved answer that no
longer fits (after the registry changed the variable) is asked again. A
variable with no `type` keeps a value written in an install file as YAML reads
it, as it always has, so `sign: true` stays a boolean.

Don't put secrets in defaults: an answer is saved in the machine config. Use
[secrets](#secrets) for them.

#### Shared variables

*Added in [v0.3.0](changelog.md#v030).*

When several modules need the same answer, such as your email for git, jj and
npm, declare it once in `registry.yaml` and list it under `uses` in each
module that needs it:

```yaml
# registry.yaml
name: my-dotfiles
variables:
  email:
    prompt: Your email
```

```yaml
# git/module.yaml
name: git
uses: [email]
```

A shared variable is asked once per machine, the first time a module using
it is installed, and saved for the machine, not for one module. Templates
read it as `{{ .Vars.email }}`, like the module's own variables. It is set
with `--set email=VALUE` (no module name) and answered under a top-level
`vars:` in an [install file](commands.md#install-files). Uninstalling a
module keeps the answer, for the other modules using it.

A module can't have a variable of its own with the name of a shared one it
uses. With [layers](#layering-registries), a higher layer's declaration of a
shared variable replaces a lower one's, for the modules of every layer.

### Files

Each entry of `files` installs one file, or a whole folder tree.

```yaml
files:
  - src: gitconfig.tmpl           # required: path inside the module folder
    dest: ~/.gitconfig            # required: where it goes
    mode: managed                 # managed (default) or once
    install: link                 # link (default) or copy
    when: {os: darwin, arch: arm64}  # only on these machines; omit for all
```

| Field | Values | Meaning |
| --- | --- | --- |
| `src` | path | A file or folder inside the module folder, with `/` between folders. It must exist and can't point outside the module folder. |
| `dest` | path, or map by platform | Where it is installed. See [Destinations](#destinations). |
| `mode` | `managed` (default), `once` | Who owns the file. See [Once-only files](#once-only-files). |
| `install` | `link` (default), `copy` | How a managed file is installed. See [Links and copies](#links-and-copies). |
| `when` | `os` and `arch` rules | Install the entry only on matching machines. See [Conditions](#conditions). |
| `ignore` | list of patterns | For a folder tree: files and folders to leave out of it. See [Single files and folder trees](#single-files-and-folder-trees). |

Two entries, in the same module or in different ones, can't install to the
same destination on the same machine. Entries whose [conditions](#conditions)
never match together can share one, so each machine gets its own version.

#### Single files and folder trees

When `src` is a file, it is installed at `dest`. A template keeps the name
you give in `dest`, so `src: gitconfig.tmpl` with `dest: ~/.gitconfig`
installs `~/.gitconfig`.

When `src` is a folder (write it with a trailing `/`, such as `zsh.d/`), its
whole tree is installed under `dest`, file by file: flamconf creates real
folders at the destination and installs each file inside them. It never links
the folder itself, so files an app writes next to yours stay out of the
registry. Templates inside a tree are installed without their `.tmpl` suffix
(`zsh.d/ls.zsh.tmpl` becomes `~/.config/zsh/ls.zsh`). Symlinks inside the
registry are followed, and anything that isn't a regular file is skipped.

Some files in a tree are never installed: what the OS, editors and git leave
next to real files, wherever they are in the tree.

| Left out | Left by |
| --- | --- |
| `.DS_Store`, `._*` | macOS Finder |
| `Thumbs.db`, `desktop.ini` | Windows Explorer |
| `*.swp`, `*.swo`, `*~`, `.#*`, `#*#` | editors (swap, backup and lock files) |
| `.git` | git (a submodule's `.git` file, or a repository inside the tree) |

To leave out more, list patterns under `ignore`, such as notes kept for the
registry:

```yaml
files:
  - src: nvim/
    dest: ~/.config/nvim
    ignore:
      - README.md        # a name: any file or folder with it, anywhere in the tree
      - "*.bak"          # * and ? match any characters, or one
      - spell/*.add      # a path from the tree's root
```

A pattern without a `/` matches the name of any file or folder in the tree;
one with a `/` matches the path from the tree's root. Patterns name the files
in the registry, so a template is `*.tmpl`. `ignore` only applies to a tree,
and `watch` doesn't react to changes to these files. A file that was
installed before it was ignored is removed on the next `install`, like a file
the module no longer lists.

A symlink in the registry, as a `src` or inside a tree, may point to another
file of the same registry (or layer), such as one shared by two modules, but
not out of it. Installing a file that leads elsewhere on the machine, such as
to a key in `~/.ssh`, would copy or link it to the module's `dest`, and
`save` and `edit` would write to it. `install`, `status`, `diff`, `save` and
`edit` stop with an error naming the link instead.

#### Destinations

A `dest` must start with `~` (your home folder) or be an absolute path. Write
it with `/`; flamconf turns that into `\` on Windows.

A `dest` is a [template](#templates) too, so it can use the machine facts,
the module's variables and `env`, such as `'{{ env "LOCALAPPDATA" }}/nvim'`.
In a `dest`, `env` fails if the variable isn't set, instead of quietly
producing a path like `/nvim`. A `dest` can't use secrets. Quote a `dest`
that starts with `{{`, as YAML would otherwise read it as a map.

[`flamconf adopt`](commands.md#adopt) writes the `dest` of each file it adopts
as a map with only the platform it ran on, such as `dest: {linux: ~/.vimrc}`,
never as one path for every platform: a path that is right on one platform
isn't always right on the others (`~/.config/nvim` is
`%LOCALAPPDATA%\nvim` on Windows). The file is skipped on the other
platforms until you add them to the map.

#### Links and copies

A managed file is a **symlink** by default, so editing the installed file
edits the registry, ready to commit. A plain file links straight to the file
in the registry. A template is rendered into flamconf's `rendered` folder,
and the installed file links to that rendered copy: change the template in
the registry, not the rendered file, which the next install overwrites.

Some programs don't handle symlinks well: they replace the link with a plain
file when they save, or refuse to follow it. For those files, set
`install: copy`. flamconf then installs a real copy (rendered, for a
template) and still tracks it, updates it and removes it. Edits to a copy
don't reach the registry until [`flamconf save`](commands.md#save) copies
them there (a template's must be made in the template); flamconf never
overwrites a copy you edited.

Where symlinks can't be created (on Windows without Developer Mode, for
example), flamconf installs copies instead and warns you. See
[How files are installed](files.md).

#### Conditions

`when` installs an entry only on the machines it matches, so one module can
ship a different file for each OS or CPU architecture:

```yaml
files:
  - src: brew/arm64.zsh           # Homebrew on Apple silicon
    dest: ~/.config/zsh/brew.zsh
    when: {os: darwin, arch: arm64}
  - src: brew/amd64.zsh           # Homebrew on Intel Macs
    dest: ~/.config/zsh/brew.zsh
    when: {os: darwin, arch: amd64}
  - src: unix.conf
    dest: ~/.config/tool/os.conf
    when:
      os: [linux, darwin]         # a list matches any of its values
```

| Rule | Values | Matches |
| --- | --- | --- |
| `os` | one platform, or a list: `linux`, `darwin`, `windows` | Machines running one of them. |
| `arch` | one architecture, or a list, named as Go names them: `amd64`, `arm64`, `386`, `arm`, `riscv64`, ... | Machines with one of these CPUs. Use `amd64` for x86-64 and `arm64` for Apple silicon or aarch64. |

A rule you leave out matches every machine, and an entry with both rules is
installed only where both match. A `dest` map keyed by platform still applies
too: an entry is installed only if `when` matches and `dest` has a value for
the platform. An unknown platform or architecture, such as `x86_64`, is an
error when the registry is loaded.

When a machine stops matching an entry flamconf installed there, the next
install removes that file like a file dropped from the module, and installs
the entry that matches instead. `flamconf show <module> --os <platform> --arch <arch>` shows
which files another machine gets.

Templates can also branch on `{{ .OS }}` and `{{ .Arch }}` inside one file;
use `when` when the files differ enough to keep apart.

#### Once-only files

`mode: once` is for a file that is yours after it is created, such as a
`~/.zshrc.user` that your managed `~/.zshrc` sources for per-machine
settings. flamconf copies it only if nothing is at `dest`, and never tracks,
updates or removes it afterwards. It is always a plain copy, so your edits
never change the registry; `install: link` is an error on a `once` entry. A
`once` folder tree creates each of its files that is missing.

### Templates

A file whose name ends in `.tmpl` is rendered with Go's
[`text/template`](https://pkg.go.dev/text/template) before it is installed.
A template sees:

| Field | Value |
| --- | --- |
| `{{ .OS }}` | `linux`, `darwin` or `windows` |
| `{{ .Arch }}` | CPU architecture, such as `amd64` or `arm64` |
| `{{ .Hostname }}` | the machine's name |
| `{{ .User }}` | your login name (without the domain, on Windows) |
| `{{ .Home }}` | your home folder |
| `{{ .ConfigDir }}` | where programs keep their settings: `$XDG_CONFIG_HOME` or `~/.config` on Linux, `~/Library/Application Support` on macOS, `%AppData%` on Windows |
| `{{ .Distro }}` | the Linux distribution, as `ID` in `/etc/os-release` (`ubuntu`, `fedora`, `arch`, ...); empty on macOS and Windows |
| `{{ .DistroLike }}` | the distributions it is like, as `ID_LIKE` (Ubuntu's is `[debian]`) |
| `{{ .Module }}` | the module's name |
| `{{ .Vars.name }}` | the module's variable `name` |
| `{{ env "NAME" }}` | the environment variable `NAME`, or nothing if it isn't set; a file using one is kept private (`FLAMCONF_SECRET_*` variables are refused: use `secret`) |
| `{{ secret "name" }}` | the secret `name`, from this machine (see [Secrets](#secrets)) |

All of `text/template` works: `if`, `eq`, `range`, and `{{-` / `-}}` to trim
whitespace. flamconf adds these functions, in templates, `dest` values and
variable defaults. The value they work on comes last, so they chain in
pipelines, as in `{{ .Vars.name | lower | replace " " "." }}`:

| Function | Gives |
| --- | --- |
| `lower`, `upper` | the text in lower or upper case |
| `trim` | the text without spaces around it |
| `replace "old" "new"` | the text with every `old` replaced by `new` |
| `split "sep"`, `join "sep"` | the text split into a list at `sep`; a list joined into text with `sep` |
| `contains "sub"`, `hasPrefix "pre"`, `hasSuffix "suf"` | whether the text contains, starts with or ends with it, for `if` |
| `default "value"` | `value` when the input is empty (`""`, `false`, `0` or nothing) |
| `quote` | the text in double quotes, escaped |

`{{ include "shared/header.tmpl" . }}` renders another template of the
registry in place, such as a header several modules share. The path is from
the registry's top folder (the layer's, with
[layers](#layering-registries)), with `/` between folders, and must stay
inside it. Pass `.` so the included template sees the same module, variables
and facts. A folder without a `module.yaml`, such as `shared/`, is not a
module, so it is a good place for them. A file using a secret through an
include is kept private, and `lint` checks included templates too.

`{{ .ConfigDir }}` lets one `dest` cover every platform, for programs that
use the OS's config folder:

```yaml
dest: '{{ .ConfigDir }}/Code/User/settings.json'
```

```
[user]
  name = {{ .Vars.name }}
{{- if eq .OS "windows" }}
[core]
  autocrlf = true
{{- end }}
```

A rendered file keeps the template's permissions, unless it used a secret or
a value from `env`: environment variables often hold tokens, so such a file
is kept private like one rendered with a secret (see below).

### Secrets

A template can use a secret, such as an API token, with `{{ secret "name" }}`:

```
//registry.npmjs.org/:_authToken={{ secret "npm.token" }}
```

Secrets never go in the registry. Each machine provides its own, and flamconf
looks for each one in this order:

1. The environment variable `FLAMCONF_SECRET_<NAME>`: the name in capitals,
   with `.` and `-` turned into `_`. `npm.token` is
   `FLAMCONF_SECRET_NPM_TOKEN`.
2. `secrets.yaml` in flamconf's config folder (see
   [Where flamconf keeps its files](files.md#where-flamconf-keeps-its-files)),
   as `name: value` pairs. Only you may read it: on Linux and macOS flamconf
   refuses a file others can read, so run `chmod 600` on it.

   ```yaml
   npm.token: npm_abc123
   ```

3. A command set in the machine config (`config.yaml`), such as your password
   manager's CLI. `{name}` in an argument is replaced by the secret's name;
   with no `{name}`, the name is added at the end. Its output, without the
   final newline, is the secret. It runs directly, not through a shell, and
   can ask you to unlock.

   ```yaml
   secrets:
     command: [pass, show, "dotfiles/{name}"]
     # or: [op, read, "op://Private/{name}/credential"]
   ```

A secret found nowhere stops the install, naming where it can go. Secret names
are letters, digits, `.`, `_` and `-`. `env` refuses the `FLAMCONF_SECRET_*`
variables, in templates and destinations, so a secret always goes through
`secret` and gets the care below.

A file rendered with a secret is written readable only by you (mode `0600`,
which Windows ignores): both the rendered copy a link points to, and any
copy. `flamconf diff` doesn't show such files' contents, only that they
differ. `status`, `diff` and `doctor` render templates as install does, so
they look secrets up too. The secrets command comes only from your machine
config, never from the registry: a module still can't make flamconf run
anything. See [`examples/registry/npm`](https://github.com/capitnflam/flamconf/tree/main/examples/registry/npm).

### Tools

`tools` names the programs the module's files are for:

```yaml
tools:
  - git
  - linux: fdfind                 # named differently on each platform
    darwin: fd
```

flamconf doesn't install them. `flamconf show` lists them, and
`flamconf doctor` reports the ones it can't find on your `PATH`, with the
module's suggested commands to install them.

### Suggested commands

flamconf never runs commands from a registry: there are no install hooks.
Instead, a module can list commands for you to run, such as installing the
program its files are for:

```yaml
commands:
  - description: Install Neovim   # optional
    run:                          # required: one string, or a map by platform
      linux: sudo apt install neovim
      darwin: brew install neovim
      windows: winget install Neovim.Neovim
```

`flamconf show` lists them, `flamconf install` prints them when it's done,
and `flamconf doctor` prints them next to a missing tool. Only the command for
the current platform is shown, and a command with no entry for it is left
out.

On Linux, one command rarely fits every distribution, so a key can name one,
as `ID` or `ID_LIKE` in `/etc/os-release` call it:

```yaml
commands:
  - description: Install Neovim
    run:
      linux: sudo apt install neovim         # any other distribution
      linux/fedora: sudo dnf install neovim  # Fedora, and RHEL, Rocky, ... (ID_LIKE)
      linux/arch: sudo pacman -S neovim
      darwin: brew install neovim
```

flamconf tries the machine's `ID` first (`ubuntu`), then each of its
`ID_LIKE` (`debian`), then plain `linux`. The same machine facts are in
templates, as [`.Distro` and `.DistroLike`](#templates).

## Layering registries

*Added in [v0.2.0](changelog.md#v020).*

Several registries can be stacked as **layers**, for example a personal
registry on top of a shared team one. The registry set by `flamconf init` is
the base, and `flamconf layer add` puts more on top of it, each a local
folder or a git URL (see [`layer`](commands.md#layer)). For one command,
repeat `--registry` instead: `--registry ~/team --registry ~/dotfiles`
stacks them in that order, the last on top.

- Every module of every layer can be installed.
- A module in a higher layer **replaces** the module of the same name in the
  layers below it, as a whole: its files, variables, requirements and
  commands are the only ones used. To change one file of a team module,
  copy the module into your layer and change it there.
- A module can [require](#requiring-other-modules) modules of any layer, so
  a personal `zsh` can require the team's `git`. Requirements are checked
  once the layers are stacked, so a layer like that is only valid on top of
  the one it builds on.
- Each layer needs a `name` of its own in `registry.yaml`: the `layer`
  commands, `flamconf list` and `flamconf show` name layers by it.

```console
$ flamconf list
MODULE  LAYER                      PLATFORMS  DESCRIPTION
git     team                       all        Git identity and aliases
nvim    personal                   all        My Neovim config
zsh     personal (overrides team)  all        My zsh
```

## Checking a registry

`flamconf lint <folder>` checks a registry you are writing without installing
anything: templates that don't parse, variables used but not declared (or
declared but not used), and file entries with no `dest` for a platform the
module supports. Give it several folders to check them as layers, the last
on top: `flamconf lint ~/team ~/dotfiles`. See [`lint`](commands.md#lint).
