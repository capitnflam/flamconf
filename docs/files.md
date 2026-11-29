# How files are installed

This page covers what flamconf puts on disk and how it keeps track of it. The
fields that choose it are in the [registry reference](registry.md#files).

## Links, copies and once-only files

| Entry | Installed as | Tracked | Your edits to it |
| --- | --- | --- | --- |
| plain file (default) | a symlink to the file in the registry | yes | change the registry |
| template (`.tmpl`) | a symlink to the rendered copy in flamconf's `rendered` folder | yes | are lost on the next install: edit the template instead |
| `install: copy` | a real copy (rendered, for a template) | yes | stay on this machine until [`flamconf save`](commands.md#save) copies them to the registry (not for a template); flamconf won't overwrite the edited copy |
| `mode: once` | a real copy, only if nothing is there | no | are yours: flamconf never touches the file again |

A folder tree is installed file by file inside real folders, each file
following the rules above.

## Tracking

flamconf records each managed file it installs in its state file,
`state.yaml`: where it is, whether it is a link or a copy, and what a link
points to or a copy holds. That is how it knows which files it may update or
remove:

- On each install it updates the files it installed, and removes the ones a
  module no longer lists.
- It never overwrites or removes a file you changed: a copy you edited, or a
  link an app replaced with a plain file. [`flamconf save`](commands.md#save)
  copies those changes into the registry. A file a module dropped that you
  changed is left where it is, no longer tracked.
- `flamconf uninstall` works from this record, so it can remove a module that
  is no longer in the registry.

`once` files are not recorded, so nothing ever updates or removes them.

## Files in the way

Before changing anything, `install` checks every destination. If something
flamconf did not create is there (a file, a link or a folder), nothing is
installed and each one is listed:

```console
$ flamconf install zsh
These files are in the way, so nothing was installed:
  ~/.zshrc: a file flamconf did not create
Move them away, or pass --backup to have flamconf move them into its backups folder.
error: 1 file is in the way
```

Move them yourself, or pass `--backup` to have flamconf move them into its
`backups` folder first (see [Backups](#backups)). A file that already holds
exactly what flamconf would install is simply replaced.

## Backups

`install --backup` (and `update --backup`) moves each file in the way into a
new backup before installing: a folder in `backups/`, in flamconf's config
folder, named after the time it was made, such as `20261128-150405`. It
holds the files, links or folders that were moved, under `files/`, and a
`manifest.yaml` saying where each one came from. Nothing is left next to your
files, and a later backup never replaces an earlier one.

```console
$ flamconf install zsh --backup
zsh
  replaced  ~/.zshrc -> ~/.config/flamconf/rendered/zsh/zshrc [old one backed up]

Files that were in the way are in backup 20261128-150405, in ~/.config/flamconf/backups/20261128-150405.
```

`--dry-run` with `--backup` shows which files would be backed up, without
moving them. [`flamconf restore`](commands.md#restore) lists the backups and
puts their files back.

## Windows and the copy fallback

On Windows, creating symlinks needs
[Developer Mode](https://learn.microsoft.com/windows/apps/get-started/enable-your-device-for-development)
(Settings > System > For developers) or an elevated shell. flamconf checks
whether it can create a symlink before each install. Where it can't, on
Windows or any other system, it installs the files that should be links as
copies instead, and warns you, naming each one:

```console
> flamconf install nvim
nvim
  created   ~\AppData\Local\nvim\init.lua (copy, as symlinks can't be created)

warning: can't create symlinks: on Windows, turn on Developer Mode (Settings > System > For developers) or run flamconf from an elevated shell (...)
So 1 file that should be a link was installed as a copy (marked above). Edits to them don't reach the registry until you run `flamconf save`. Once symlinks work, `flamconf install` turns them back into links.
```

These copies are tracked and updated like any `install: copy` file, so edits
to them don't reach the registry until you run
[`flamconf save`](commands.md#save), and one you edited is never overwritten.
Once symlinks work, the next `flamconf install` turns them back into links.
`flamconf status` marks them `(copy, as symlinks can't be created)`, and
`flamconf doctor` warns while symlinks can't be created.

## Where flamconf keeps its files

Everything lives in flamconf's config folder: `flamconf` inside your OS's
config folder, which is

| OS | Config folder |
| --- | --- |
| Linux | `~/.config/flamconf` (or `$XDG_CONFIG_HOME/flamconf`) |
| macOS | `~/Library/Application Support/flamconf` |
| Windows | `%AppData%\flamconf` |

Set `FLAMCONF_CONFIG_DIR` to use another folder.

| What | Where in it |
| --- | --- |
| Machine config: the registry and its layers, installed modules, variable answers, `secrets.command` | `config.yaml` |
| The files flamconf installed | `state.yaml` |
| A git registry cloned by `flamconf init` | `registry/` |
| Git layers cloned by `flamconf layer add`, one folder each | `layers/` |
| Rendered templates, which installed links point to | `rendered/` |
| Files moved out of the way by `--backup` | `backups/` |
| Secrets for templates (yours to write, `chmod 600`) | `secrets.yaml` |
| The lock held by a command changing the config or the installed files | `lock` |

Installed links point into `registry/`, `layers/` and `rendered/`, so don't
delete them while modules are installed. If a clone in `registry/` or
`layers/` is deleted anyway, `flamconf update` clones it again. flamconf keeps them here rather than in a cache
folder, which the OS or you might clear.

`config.yaml` is written by flamconf, but you can edit it, for example to set
the [secrets command](registry.md#secrets):

```yaml
registry:
  source: https://github.com/you/dotfiles
  path: /home/you/.config/flamconf/registry
  git: true
  branch: work      # only when cloned with `init --branch`
layers:             # added by `flamconf layer add`, lowest first
  - name: personal
    source: /home/you/dotfiles
    path: /home/you/dotfiles
vars:               # answers to the registry's shared variables
  editor: nvim
modules:
  git:
    vars:
      email: me@example.com
secrets:
  command: [pass, show, "dotfiles/{name}"]
```
