# Commands

```
flamconf init <git-url | path>     point this machine at a registry, or start one with --new
flamconf layer add <url | path>    stack another registry on top, such as a personal one
flamconf layer list | remove       list the layers, or remove one
flamconf list                      list the registry's modules
flamconf show <module>             show a module's files, variables and commands
flamconf install [module...]       install modules, or bring installed ones up to date
flamconf export                    write an install file that sets up another machine like this one
flamconf adopt <path>...           move existing files into the registry and install them back
flamconf edit <module>             edit a module's files in your editor, then install it again
flamconf save [module...]          copy changes made to installed files back into the registry
flamconf watch                     install again each time the registry changes, while you edit it
flamconf status [module...]        show whether installed files match the registry
flamconf diff [module...]          show what install would change, as diffs
flamconf doctor [module...]        find problems with the installed modules
flamconf lint [folder...]          check a registry for mistakes, for registry authors
flamconf update                    pull the registry and its layers and install again
flamconf uninstall <module>...     remove the files of installed modules
flamconf restore [backup]          list backups, or put a backup's files back
flamconf completion <shell>        print a shell completion script
```

`flamconf <command> --help` shows each command's flags. Every command
takes:

| Flag | Meaning |
| --- | --- |
| `--registry <folder>` | Use the registry in this folder instead of the ones set by `init` and `layer add`. Repeat it to [layer](registry.md#layering-registries) several, the last on top. |
| `-h`, `--help` | Show help. |
| `-v`, `--version` | Print flamconf's version (on `flamconf` itself). |

A command that fails prints `error: ...` and exits with status 1.

### JSON output

*Added in [v0.3.0](changelog.md#v030).*

`list`, `status` and `doctor` take `--json` to print their result as JSON,
for scripts and editor integrations. Only the JSON goes to standard output;
errors and warnings go to standard error. New fields may be added, but
existing ones keep their names and meaning.

- `list`: `{"os", "modules": [{"name", "description", "platforms", "supported", "layer", "overrides"}]}`.
  `platforms` is empty for a module on every platform, `supported` is for
  the `--os` platform, and `layer` and `overrides` are set with layers.
- `status`: `{"modules": [{"name", "error", "files": [{"dest", "state", "install", "fallback", "template", "detail"}]}], "files", "attention", "unchecked"}`.
  `dest` is the full path, `state` is a [state](#status) with dashes
  (`in-sync`, `out-of-date`, `in-the-way`, ...), `install` is `link`, `copy`
  or `once`, and `error` says why a module can't be checked.
- `doctor`: `{"general": [finding], "modules": [{"name", "findings": [finding]}], "problems", "warnings"}`,
  where a finding is `{"severity", "path", "message", "fix", "commands"}`
  and `severity` is `problem` or `warning`.

```sh
flamconf status --json | jq -r '.modules[].files[] | select(.state != "in-sync") | .dest'
```

Commands that change your files or flamconf's records of them (`install`,
`update`, `edit`, `adopt`, `save`, `uninstall`, `restore`, `init`, `layer`,
and each round of `watch`) run one at a time. If another one is running, such
as an `install` still asking its questions, a second one prints
`Waiting for another flamconf command to finish...` and goes on once it is
done. Commands that only read (`status`, `diff`, `doctor`, `list`, `show`)
never wait.

## `init`

```sh
flamconf init https://github.com/you/dotfiles
flamconf init https://github.com/you/dotfiles --branch work
flamconf init ~/dotfiles
flamconf init --new ~/dotfiles
```

Points this machine at a registry and saves it in the machine config.

- A folder that exists is used where it is.
- Anything else is treated as a git URL and cloned, with its submodules,
  into the `registry` folder in flamconf's config folder (see
  [Where flamconf keeps its files](files.md#where-flamconf-keeps-its-files)).
  The clone follows the repository's default branch, or the one named with
  `--branch`, and `flamconf update` pulls that branch.

The registry is checked before anything is saved, so an invalid registry is
reported and not used. `init` warns about any git submodule folder that is
empty. Running `init` again switches to another registry and keeps your
installed modules and answers.

Running `init` again with the URL that is already cloned uses that clone as
it is, still on its branch; `flamconf update` pulls it. A different URL, or
a different `--branch`, stops `init` unless you pass `--force`, because
installed links point into the clone.

| Flag | Meaning |
| --- | --- |
| `--branch <name>` | Clone and follow this branch instead of the repository's default one. Only for git URLs. |
| `--force` | Replace a registry cloned from another URL or branch, or clone the same one again. The old clone is replaced only once the new one is cloned, so a clone that fails leaves it as it was. |
| `--new` | Create a new registry in the folder, then use it. See below. |

### Starting a new registry

```console
$ flamconf init --new ~/dotfiles
Created a new registry in /home/you/dotfiles with an example module, git.
Using registry "dotfiles" from /home/you/dotfiles (1 modules).
...
```

`--new` writes a registry into the folder and uses it where it is: a
`registry.yaml` named after the folder, a short `README.md`, and an example
`git` module (a `module.yaml` asking for your name and email, and a
`gitconfig.tmpl` template installed as `~/.gitconfig`). The folder can be new
or empty; `init --new` refuses a folder with anything in it, so it never
overwrites files. It doesn't run git: make the folder a repo and push it
yourself to use it on other machines. `--new` can't be combined with
`--force` or `--branch`.

## `layer`

*Added in [v0.2.0](changelog.md#v020).*

```sh
flamconf layer add ~/dotfiles
flamconf layer add https://github.com/you/dotfiles --branch laptop
flamconf layer list
flamconf layer remove personal
```

Stacks registries on top of the base one set by `init`, such as a personal
registry on top of a team one. A module in a higher layer replaces the
module of the same name below it; see
[Layering registries](registry.md#layering-registries).

`layer add` takes a folder or a git URL, as `init` does: a folder is used
where it is, and a URL is cloned, with its submodules, into
`layers/<name>` in flamconf's config folder, where `flamconf update` pulls
it. The layers are checked together before the new one is added on top,
and each needs its own `name` in `registry.yaml`. Nothing is installed:
`layer add` lists the modules the new layer overrides, and
`flamconf install` installs the installed ones again from it.

```console
$ flamconf layer add ~/dotfiles
Added layer "personal" from /home/you/dotfiles (2 modules), on top of team.
It overrides zsh (from team).
Run `flamconf install` to install zsh from it.
```

`layer list` shows the layers from the top down, with how many modules
each has:

```console
$ flamconf layer list
LAYER        MODULES  SOURCE
personal     2        /home/you/dotfiles
team (base)  12       https://github.com/acme/dotfiles
```

`layer remove <name>` takes a layer off, deleting its clone if flamconf
cloned it (a local folder is left as it is). Installed modules that come
from the layer would lose their files, so it refuses while any is
installed: `flamconf uninstall` them first, then install them again once the
layer is gone to get them from the layers below. The base registry is
changed with `init`, which checks that the layers still work on top of the
new one.

Layers are kept in the machine config, under `layers:`, lowest first (see
[Where flamconf keeps its files](files.md#where-flamconf-keeps-its-files));
edit that list to reorder them.

| Flag | Meaning |
| --- | --- |
| `--branch <name>` | On `layer add`: clone and follow this branch instead of the repository's default one. Only for git URLs. |

## `list`

```console
$ flamconf list
MODULE  PLATFORMS     DESCRIPTION
git     all           Git identity and aliases
nvim    all           Neovim config
zsh     linux,darwin  Zsh shell config
```

Lists the registry's modules. A module that doesn't support this platform is
marked `(not for <os>)`. With [layers](registry.md#layering-registries), a
`LAYER` column says which layer each module comes from, and which lower
layers it overrides; `show` says the same in a `Layer:` line.

| Flag | Meaning |
| --- | --- |
| `--os <platform>` | List as seen on `linux`, `darwin` or `windows`. |
| `--json` | Print the modules as [JSON](#json-output). |

## `show`

```console
$ flamconf show zsh
zsh: Zsh shell config
Platforms: linux, darwin
Requires: git
Tools: zsh

Shared variables (asked once for every module that uses them):
  editor: Default editor (one of nvim, vim, nano, code; default: nvim)
      saved on this machine: vim

Files on linux/amd64:
  zshrc.tmpl -> ~/.zshrc [template, linked]
  zsh.d/ -> ~/.config/zsh [folder, linked]
  zshrc.user -> ~/.zshrc.user [copied only if missing, not tracked]

Suggested commands (flamconf does not run these):
  Install zsh
    sudo apt install zsh
```

Shows a module: what it requires, its tools, its variables and the
[shared variables](registry.md#shared-variables) it uses, with what answers
they take, their defaults and the answers saved on this machine, each file with where it goes and how it is installed, and its
suggested commands, all for this platform and CPU architecture. A file
limited by [`when`](registry.md#conditions) is shown with its rules, and only
where they match.

| Flag | Meaning |
| --- | --- |
| `--os <platform>` | Show as seen on `linux`, `darwin` or `windows`, such as `flamconf show nvim --os windows`. |
| `--arch <arch>` | Show as seen on this CPU architecture, named as Go names it (`amd64`, `arm64`, ...), such as `flamconf show zsh --os darwin --arch arm64`. |

## `install`

```sh
flamconf install zsh nvim                          # install modules
flamconf install git --set git.email=me@example.com
flamconf install --ask git.email                   # ask a saved answer again
flamconf install --file machine.yaml               # the modules and answers in a file
flamconf install -f machine.yaml --profile work    # with the file's work profile
flamconf install -f machine.yaml -p work,server    # with both, server's answers winning
flamconf install -f machine.yaml --prune           # and uninstall the modules the file dropped
flamconf install --dry-run                         # what installing again would change
flamconf install                                   # bring installed modules up to date
```

Installs the named modules, after the modules they `require`. With no module
named, it installs again the modules already on this machine, which brings
them up to date with the registry. An installed module that the registry no
longer has (it was removed or renamed there) is skipped with a warning, and
its files are left as they are until you run `flamconf uninstall` on it;
`update` and `watch` do the same.

The first time a module is installed, flamconf asks for each of its
[variables](registry.md#variables) (an empty answer takes the default) and
saves the answers in the machine config, so they are asked only once.
`--set` changes an answer, and `--ask` asks it again.

Before changing anything, flamconf checks every destination; if a file it
didn't create is in the way, nothing is installed (see
[Files in the way](files.md#files-in-the-way)). It then creates, updates and
removes files, and lists each one:

```console
$ flamconf install zsh
Default editor (editor) {nvim, vim, nano, code} [nvim]:
git
  unchanged ~/.gitconfig (copy)
zsh
  created   ~/.zshrc -> ~/.config/flamconf/rendered/zsh/zshrc
  created   ~/.config/zsh/aliases.zsh -> ~/dotfiles/zsh/zsh.d/aliases.zsh
  created   ~/.config/zsh/ls.zsh -> ~/.config/flamconf/rendered/zsh/zsh.d/ls.zsh
  created   ~/.zshrc.user (copy; yours from now on)

Suggested commands (flamconf does not run these):
  [zsh] Install zsh
    sudo apt install zsh
```

At the end, it prints the modules' [suggested commands](registry.md#suggested-commands).
It never runs them. Where symlinks can't be created, it installs copies and
warns (see [Windows and the copy fallback](files.md#windows-and-the-copy-fallback)).

| Flag | Meaning |
| --- | --- |
| `--ask <variable>[,...]` | Ask these variables again, ignoring the answers saved on this machine: `module.variable`, a module's name for all of its own variables, or a [shared variable](registry.md#shared-variables)'s name. Comma-separated, or repeat the flag. `flamconf show <module>` lists the saved answers. |
| `--set module.variable=value` | Give or change a variable's answer without being asked. Repeat it for several. The module must be one being installed. For a [shared variable](registry.md#shared-variables), leave out the module: `--set email=me@example.com`. |
| `-f`, `--file <file>` | Install the modules listed in this [install file](#install-files), with its answers. Modules named on the command line are installed too. |
| `-p`, `--profile <name>[,<name>...]` | Use these [profiles](#profiles) of the `--file`, in this order, instead of the ones matching this machine's hostname. Comma-separated, or repeat the flag. |
| `--prune` | With `--file`: after installing, [uninstall](#uninstall) the installed modules that the file (with the profiles used) no longer lists, nor any module it lists requires. With `--dry-run`, lists what would be removed. |
| `--backup` | Move files in the way into flamconf's [backups](files.md#backups) instead of stopping. |
| `-n`, `--dry-run` | Show what would change, without changing anything. |

### Install files

To set up a machine the same way every time, list its modules and your
answers in an install file, and pass it with `--file`:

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

Answers to [shared variables](registry.md#shared-variables) go under a
top-level `vars:`, and a profile can have its own `vars:` too:

```yaml
vars:
  email: me@example.com        # every module that uses email
modules:
  git:
  jj:
```

Each answer is a single value, not a list or a map. A module or variable the
registry doesn't have, an unknown field, or a variable listed with no value
is an error, so a typo can't slip through. Keep secrets out of it: they
belong in [secrets](registry.md#secrets). See
[`examples/machine.yaml`](https://github.com/capitnflam/flamconf/blob/main/examples/machine.yaml).

#### Profiles

One install file can set up different kinds of machine. Its top-level
`modules` go on every machine; each profile under `profiles` adds modules and
answers for one kind, and names the hostnames it is for:

```yaml
# machine.yaml
modules:                 # every machine
  git:
    vars:
      email: me@example.com
  nvim:
profiles:
  work:
    hosts: ["work-*", "WORKSTATION-??"]
    modules:
      git:
        vars:
          email: me@work.example.com   # replaces the top-level answer
      npm:
  server:
    hosts: ["srv*"]
    modules:
      zsh:
```

```console
$ flamconf install --file machine.yaml        # on work-laptop
Using profile work (host work-laptop matches work-*).
...
$ flamconf install --file machine.yaml --profile server
Using profile server.
...
$ flamconf install --file machine.yaml --profile work,server
Using profile work.
Using profile server.
...
```

A machine gets the top-level modules plus those of every profile it uses:

- `--profile` names the profiles to use, whatever the hostname:
  `--profile work,server`, or `-p work -p server`.
- Otherwise every profile with a `hosts` pattern matching the hostname is
  used. Patterns take `*` (any characters) and `?` (one character), ignore
  case, and match the whole hostname or its first part (`laptop` matches
  `laptop.local`). Quote them, as YAML gives `*` and `?` their own meanings.
- If no profile matches, only the top-level modules are installed. A file
  with no top-level modules then stops and asks for `--profile`.

Answers are layered: the top-level answers first, then each profile's on top,
so a profile's answer to a variable replaces the one before it, and answers
it leaves out are kept. Named profiles are applied in the order given, so the
last one named wins. Profiles picked by hostname have no order, so if two of
them answer the same variable differently, flamconf stops and asks you to
name them with `--profile` in the order you want; profiles that agree, or
answer different variables, combine without a fuss.

Each profile must list at least one module or shared `vars` answer, and
`hosts` is optional, for profiles you only pick by name.

`flamconf export` writes an install file from what is installed on a machine.
A module you remove from the file stays installed until you run install with
`--prune`, which uninstalls it, so the machine matches the file.

## `export`

*Added in [v0.3.0](changelog.md#v030).*

```sh
flamconf export > machine.yaml
flamconf export -o machine.yaml --all
```

Prints an [install file](#install-files) listing the modules installed on
this machine and their answers, including the answers to shared variables.
Run `flamconf install --file machine.yaml` with it on another machine to set
it up the same way, or keep it in your registry.

```console
$ flamconf export
vars:
  editor: vim
modules:
  git:
    vars:
      email: me@example.com
  zsh:
```

Answers equal to the variable's default on this machine are left out, so the
other machine gets its own defaults, such as a default built from its
hostname. Secrets are never written: they aren't answers, and each machine
looks them up itself.

| Flag | Meaning |
| --- | --- |
| `-o`, `--output <file>` | Write the install file here instead of printing it. |
| `--all` | Keep answers equal to the variable's default. |

## `adopt`

```sh
flamconf adopt ~/.vimrc
flamconf adopt ~/.config/nvim --module nvim
flamconf adopt ~/.tmux.conf ~/.tmux --module tmux
flamconf adopt ~/.config/app/settings.json --copy
flamconf adopt ~/.vimrc --dry-run
```

Brings files or folders you already have under flamconf: copies them into a
module of the registry, adds them to its `module.yaml`, then installs the
module, so each file becomes a link to its copy in the registry (or, with
`--copy`, a copy flamconf tracks).

```console
$ flamconf adopt ~/.vimrc
Adopted into new module vimrc, in ~/dotfiles/vimrc:
vimrc
  adopted   ~/.vimrc -> ~/dotfiles/vimrc/vimrc
```

- The module is named after the first path, without leading dots or
  extension (`~/.vimrc` makes `vimrc`, `starship.toml` makes `starship`).
  If the registry already has a module of that name, `adopt` stops and asks
  you to say `--module` explicitly. `--module` with a new name creates that
  module; with an existing one, the files are added to it, keeping the
  rest of its `module.yaml`, comments included.
- Each file or folder is kept in the module under its own name without
  leading dots (`.vimrc` as `vimrc`, `~/.config/nvim` as `nvim/`).
- Its `dest` is written for this platform only, from `~` when it is in your
  home folder, for example `dest: {linux: ~/.vimrc}`. Add the other
  platforms to the map in `module.yaml` when the file belongs there too
  (see [Destinations](registry.md#destinations)).
- A folder is adopted as a [tree](registry.md#single-files-and-folder-trees),
  linked file by file inside real folders. Links inside it are not copied:
  they stay where they are, and `adopt` lists them.

Nothing is lost. Your file is only replaced once its copy is in the
registry, and if the module can't be installed (another of its files is in
the way, for example), the registry is put back as it was and nothing on
your machine changes. `adopt` refuses links, files flamconf already
installs (and folders holding them), your home folder itself, anything
overlapping the registry or flamconf's config folder, and files ending in
`.tmpl`, which flamconf would render as templates: rename those first.

Where symlinks can't be created, the adopted files stay where they are as
copies flamconf tracks, as for `install`
([Windows and the copy fallback](files.md#windows-and-the-copy-fallback)).

With [layers](registry.md#layering-registries), a new module goes into the
top layer, and files added to an existing module go into the layer that
module comes from.

The registry is changed in place. If it is a git repository, `adopt`
reminds you to commit and push the new files. For a registry cloned by
`flamconf init`, do it before the next `flamconf update`, which doesn't
pull over changes you haven't committed.

| Flag | Meaning |
| --- | --- |
| `-m`, `--module <name>` | Add the files to this module, creating it if needed. Default: named after the first path. |
| `--copy` | Install the files back as copies instead of links (`install: copy` in `module.yaml`). |
| `-n`, `--dry-run` | Show what would be adopted, without changing anything. |

## `edit`

```sh
flamconf edit zsh
EDITOR="code --wait" flamconf edit nvim
flamconf edit git --no-install
```

Opens the registry files a module installs on this machine in your editor
(every file of a folder tree, and the files of `when` rules that match this
machine), then, once the editor exits, installs the module again, as
`flamconf install <module>` would: templates are rendered and copies updated
with your changes. Linked files show your edits right away, since they point
into the registry.

```console
$ flamconf edit git
Editing 1 file of git with nvim ($EDITOR):
  ~/dotfiles/git/gitconfig.tmpl

Installing git again:
git
  updated   ~/.gitconfig (copy)
```

The editor is `$VISUAL`, then `$EDITOR`. Either may hold arguments, quoted
like in a shell (`"C:\Program Files\Editor\editor.exe" --wait`), but it is
never run through a shell. A graphical editor must wait until you close its
files, as with `code --wait`, or flamconf installs before you have saved.
With neither set, flamconf uses `nano`, or else `vi`, on Linux and macOS,
and Notepad on Windows, opening one file after another.

Nothing is installed if the editor exits with an error, if the module isn't
installed on this machine (`edit` says how to install it), or with
`--no-install`. Files that are `mode: once` are opened too, but your copy of
them is never touched.

The registry is changed in place. If it is a git repository, `edit` reminds
you to commit and push your changes. For a registry cloned by
`flamconf init`, do it before the next `flamconf update`, which doesn't pull
over changes you haven't committed.

| Flag | Meaning |
| --- | --- |
| `--no-install` | Only edit the files; don't install the module again. |

## `save`

```console
$ flamconf save
Saved into the registry:
  ~/.config/app/settings.json -> ~/dotfiles/app/settings.json
  ~/.config/nvim/init.lua -> ~/dotfiles/nvim/nvim/init.lua (a link replaced by a plain file)

Not saved:
  ~/.gitconfig (git): rendered from the template ~/dotfiles/git/gitconfig.tmpl; copy your changes into it by hand (see `flamconf diff git`)

Run `flamconf install` to link 1 replaced file again.
error: 1 file was not saved
```

Copies the changes made in place to the files of the installed modules (or
of the modules named) back into the registry, so they are kept there and
reach your other machines. It covers the files `status` shows as `edited`
(copies installed with `install: copy`, or as copies because symlinks can't
be created) and `replaced` (links an app replaced with a plain file when it
saved). Linked files need nothing: editing them already edits the registry.

Each file's content is written over its file in the registry, keeping that
file's permissions, and the copy is in sync again. A replaced link stays a
plain file until the next `flamconf install` links it again.

Some changes are not saved, and are listed with the reason:

- A file rendered from a [template](registry.md#templates) can't be turned
  back into the template, so copy your changes into the `.tmpl` by hand.
  `flamconf diff` shows them, unless the file holds a
  [secret](registry.md#secrets).
- A copy whose registry file changed too since install (after an `update`,
  for example) is not saved, so that change isn't lost. Look at both with
  `flamconf diff`, then use `--force` to keep your version.

It exits with status 1 when a change was not saved. The registry is changed
in place: if it is a git repository, commit and push the changes yourself.

| Flag | Meaning |
| --- | --- |
| `--force` | Save copies even when their registry file changed too since install. |
| `-n`, `--dry-run` | Show what would be saved, without changing anything. |

## `watch`

*Added in [v0.2.0](changelog.md#v020).*

```console
$ flamconf watch
Installed files are up to date.
Watching ~/dotfiles for changes (Ctrl+C to stop).

[14:02:11] 1 change in the registry
git
  updated   ~/.gitconfig (copy)

[14:03:40] 2 changes in the registry
zsh
  updated   ~/.zshrc -> ~/.config/flamconf/rendered/zsh/zshrc
Left alone (`flamconf diff` shows how each differs from the registry):
  ~/.config/app/settings.json: a copy flamconf installed, edited since
```

Watches the registry, with every [layer](#layer) stacked on it (or each
folder given with `--registry`), and each time a file in one of them changes,
installs the modules on this machine again, as `flamconf install` with no module named
does. Templates are rendered again and copies updated, so they follow your
edits the way linked files already do. It starts by bringing the installed
modules up to date, and runs until you stop it with Ctrl+C.

- Changes that come close together, such as an editor saving or a
  `git checkout`, are handled once, after `--debounce` without changes.
  Changes inside `.git` folders are ignored.
- It never overwrites a file changed in place since flamconf installed it (a
  copy you edited, a link an app replaced with a plain file or that points
  elsewhere), nor one flamconf did not create. Unlike `install`, which then
  installs nothing, `watch` leaves just those files alone, lists each once,
  and keeps the others up to date. `flamconf diff` shows them;
  `flamconf save` or `flamconf install --backup` settles them.
- It never asks anything. If a module gains a variable without a default,
  that round installs nothing until you answer it with `flamconf install`.
  A registry with a mistake in it (half-written YAML, say) is reported the
  same way, and the next change tries again.
- It works the same on Linux, macOS and Windows, using each system's file
  change notifications. On macOS, each watched file uses a file descriptor,
  so a very large registry can hit the open files limit (`ulimit -n`).

| Flag | Meaning |
| --- | --- |
| `--debounce <duration>` | How long to wait after a change for more changes before installing (default `300ms`; for example `1s`). |

## `status`

```console
$ flamconf status
git
  in sync     ~/.gitconfig (copy)
zsh
  in sync     ~/.zshrc (link)
  out of date ~/.config/zsh/ls.zsh (the template's output changed; install updates it)
  yours       ~/.zshrc.user (once; not managed)

1 of 4 files needs attention.
```

Lists each file of the installed modules (or of the modules named), and how
it compares with what `flamconf install` would put there. It changes nothing.
With nothing installed and no module named, `status`, `diff`, `doctor` and
`save` say so and exit with status 0.

| State | Meaning | What install does |
| --- | --- | --- |
| `in sync` | exactly what install would produce | nothing |
| `missing` | not there | creates it |
| `out of date` | a template's output or a copied file changed in the registry, or the entry now installs differently | updates it |
| `broken` | the link is right, but its rendered copy is gone | puts it back |
| `edited` | a copy flamconf installed was changed since | leaves it alone; [`save`](#save) copies it to the registry |
| `replaced` | a link flamconf installed was replaced by a plain file (some apps do this when they save) | leaves it alone; [`save`](#save) copies it to the registry |
| `retargeted` | a link flamconf installed now points somewhere else | leaves it alone |
| `in the way` | a file flamconf did not create | leaves it alone, unless `--backup` |
| `yours` | a `once` file that is there | leaves it alone |
| `dropped` | a file flamconf installed that the module no longer lists | removes it, or stops tracking it if it changed |

Templates are checked with the answers saved for this machine. A module with
a variable that has no saved answer and no default can't be checked until you
install it, and is reported as such.

| Flag | Meaning |
| --- | --- |
| `--json` | Print the files and their states as [JSON](#json-output). |

## `diff`

```console
$ flamconf diff git
# git: out of date
--- ~/.gitconfig (installed)
+++ ~/.gitconfig (after install)
@@ -3,3 +3,4 @@
 [alias]
   st = status -sb
   co = checkout
+  lg = log --oneline
```

Shows the same files as `status`, as unified diffs from what is installed now
to what `flamconf install` would put there. A missing file shows as new, and
a file install would remove as deleted. Files install won't overwrite (edited
copies, replaced or retargeted links, files in the way) are shown too, with a
note, so you can see what you would lose, or copy your changes back into the
registry. A file rendered with a [secret](registry.md#secrets), or with a value
from `env`, is only named, never shown.

Notes about modules that can't be checked go to standard error, so the output
can be saved as a patch. It prints `No differences.` when everything matches.

## `doctor`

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

Checks the installed modules (or the modules named) and lists what needs
fixing, with what to do about each:

- files that drifted from the registry, in any `status` state other than
  `in sync` or `yours`;
- files installed as copies because symlinks can't be created, and whether
  symlinks can be created now (warnings);
- the [`tools`](registry.md#tools) a module lists that aren't on `PATH`, with
  the module's suggested commands to install them;
- installed modules that are no longer in the registry, with the
  `flamconf uninstall` that removes their files;
- modules that can't be checked for another reason.

It changes nothing. It exits with status 1 when it finds a problem, so it can
run in scripts; warnings alone don't fail it.

| Flag | Meaning |
| --- | --- |
| `--json` | Print the findings as [JSON](#json-output). It still exits with status 1 on a problem. |

## `lint`

```console
$ flamconf lint ~/dotfiles
git: ok
npm: ok
nvim
  warning: nvim/module.yaml: files[0] (nvim/): no dest for windows, so it isn't installed there
    fix: add a dest for windows, or list the platforms it is for in when.os to say it's on purpose
zsh
  problem: zsh/zshrc.tmpl: uses .Vars.edtor, which the module doesn't declare
    fix: add edtor under variables in module.yaml, or fix the name
  warning: zsh/module.yaml: variables.editor: no template or dest uses it
    fix: remove it, or use it as {{ .Vars.editor }}

error: found 1 problem and 2 warnings
```

Checks a registry for mistakes before anyone installs it: the folder given,
or else the `--registry` folder, or else the registry set by `init` and its
layers. Several folders are checked as
[layers](registry.md#layering-registries), the last on top: only the module
that wins for each name is checked, and a requirement can be met by any
layer, so check a personal layer on top of the team one it builds on
(`flamconf lint ~/team ~/dotfiles`). Nothing
is installed, and it doesn't need a machine config. It reports:

- everything that makes the registry invalid, as every command would (when
  the registry is invalid, that is all it reports, as the rest can't be
  checked yet);
- templates, `dest` values and template [defaults](registry.md#variables)
  that don't parse;
- templates and `dest` values that use a variable the module doesn't declare
  (`{{ .Vars.edtor }}`), or a field templates don't have (`{{ .Hostnme }}`),
  following each `include` to the template it names (which must exist);
- [variables](registry.md#variables) that no template or `dest` uses
  (a warning; not checked for a module whose templates use `.Vars` as a
  whole, as in `{{ index .Vars "name" }}`);
- file entries whose `dest` map has nothing for a platform the module
  supports, and entries whose `when.os` names none of them (warnings).

A `dest` map that leaves a platform out skips the entry there on purpose
(`adopt` writes a `dest` for the current platform only), so it is only a
warning. To say it's on purpose, list the platforms the entry is for in
[`when.os`](registry.md#conditions), or the module's in `platforms`.

| Flag | Meaning |
| --- | --- |
| `--strict` | Fail on warnings too. |

It exits with status 1 when it finds a problem, or with `--strict` a
warning, so it can run in a registry's CI.

## `update`

```sh
flamconf update
flamconf update --dry-run
```

Pulls the latest registry, and each [layer](#layer), lists the commits and
files they brought (under a heading per layer when there are layers), then
installs the modules on this machine again, as `flamconf install` with no
module named does (a new variable is asked).

- A registry cloned by `init` or `layer add` is fast-forwarded to its upstream, with its
  submodules. flamconf never merges or rebases. Installed links point into
  the clone, so files you edit through them change the clone: commit and
  push those edits (or stash them) when `update` says the clone can't be
  fast-forwarded.
- If the clone's folder was deleted, `update` clones it again from the URL
  and branch it was cloned from, then installs again, which fixes the installed
  links that pointed into it. Other commands say so and stop until then.
- A registry in a local folder, or one given with `--registry`, is yours to
  update, so `update` uses it as it is.

If the pull works but installing fails, the registry stays updated: fix the
problem and run `flamconf install`.

| Flag | Meaning |
| --- | --- |
| `--backup` | As for `install`. |
| `-n`, `--dry-run` | Fetch and list the commits that would be pulled, without pulling them (or say that the clone would be cloned again). |

## `uninstall`

```sh
flamconf uninstall nvim
flamconf uninstall zsh git --dry-run
```

Removes the files flamconf installed for the named modules, the rendered
copies of their templates, and their saved answers. It works from what
flamconf recorded installing, so a module can be uninstalled after it was
removed from the registry.

Nothing you changed is lost: a copy you edited, or a link an app replaced
with a plain file, is left where it is and no longer tracked. `once` files
are yours, and are never touched. Folders flamconf created for a folder tree
are left in place.

A module that another installed module `requires` can only be uninstalled
together with it:

```console
$ flamconf uninstall git
error: zsh requires git; uninstall those modules too, by naming them
```

| Flag | Meaning |
| --- | --- |
| `-n`, `--dry-run` | Show what would be removed, without removing anything. |

## `restore`

```sh
flamconf restore                                   # list the backups
flamconf restore latest                            # put back every file of the newest backup
flamconf restore 20261128-150405 ~/.zshrc          # put back one file of a backup
flamconf restore latest --dry-run
```

Puts back files that `install --backup` or `update --backup` moved into
flamconf's [backups](files.md#backups). With no argument it lists the
backups, oldest first, with the files each one holds:

```console
$ flamconf restore
20261128-150405  (2026-11-28 15:04, 1 file)
  ~/.zshrc (moved aside for zsh)

Run `flamconf restore <backup> [file...]` to put files back.
```

Name a backup, or `latest` for the newest, to put all its files back; add
files to put back only those. What flamconf installed in a file's place is
removed first, and flamconf stops tracking it. If anything else is there (a
file flamconf did not install, or a copy you edited since), nothing is
restored and each one is listed, as for `install`. A restored file leaves
its backup, and a backup left empty is deleted.

```console
$ flamconf restore latest
backup 20261128-150405
  restored  ~/.zshrc [removed what flamconf installed there]

Installing zsh again stops at these files, unless you pass --backup.
```

| Flag | Meaning |
| --- | --- |
| `-n`, `--dry-run` | Show what would be put back, without changing anything. |

## `completion`

```sh
flamconf completion bash
flamconf completion zsh
flamconf completion fish
flamconf completion powershell
```

Prints a completion script for the shell. It completes commands, flags,
module names from your registry, installed modules for `uninstall`, backups
and their files for `restore`, and platforms for `--os`. See [Shell completions](install.md#shell-completions)
for where to put it. `--no-descriptions` leaves out the module descriptions
shown next to each name.
