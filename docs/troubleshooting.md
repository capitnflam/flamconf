# Troubleshooting and moving to flamconf

Start with `flamconf doctor`. It lists what is wrong with the installed
modules and what to do about each, and changes nothing. `flamconf status`
lists every file and its state, and `flamconf diff` shows what an install
would change. For a registry you are writing, `flamconf lint` finds mistakes
before you install.

## Common problems

### "These files are in the way, so nothing was installed"

A file flamconf didn't create is where a module installs one. flamconf
installs nothing rather than overwrite it. If you want to keep that file in
the registry, [`flamconf adopt`](commands.md#adopt) it. If not, move it
away, or run the install again with `--backup` to have flamconf move it
into its backups folder, from which [`flamconf restore`](commands.md#restore)
can put it back. See [Files in the way](files.md#files-in-the-way).

### Files were installed as copies, not links

flamconf couldn't create symlinks, so it installed copies and warned you.
On Windows, turn on Developer Mode (Settings > System > For developers) or
run flamconf from an elevated shell, then run `flamconf install` to turn the
copies back into links. Until then, edits to the copies don't reach the
registry: run `flamconf save` to copy them back. See
[Windows and the copy fallback](files.md#windows-and-the-copy-fallback).

### An installed file isn't updated any more

`status` says `edited`, `replaced` or `retargeted`: you or an app changed a
file flamconf installed, so install leaves it alone rather than lose the
change. To keep the change, run [`flamconf save`](commands.md#save) to copy
it into the registry. To drop it, delete the file, or move it with
`--backup`, and run `flamconf install`.

Some apps save their settings by writing a new file in place of the link.
That shows as `replaced`. For such an app, set `install: copy` on the file
entry: a copy is updated by install and saved back by `save`.

### A module is "no longer in the registry"

The module was removed or renamed in the registry. Its installed files are
left as they are, and the other modules keep installing. Run
`flamconf uninstall <module>` to remove its files, then install the new
name if it was renamed.

### A wrong answer to a variable

flamconf saves each answer for the machine and doesn't ask again. To change
one, pass it with `--set`, as in
`flamconf install git --set git.email=me@example.com`. The answers are in the
machine config (see [Where flamconf keeps its files](files.md#where-flamconf-keeps-its-files)),
so you can also edit them there.

### `update` says the clone can't be fast-forwarded

Installed links point into flamconf's clone of the registry, so editing a
linked file changes the clone. Commit and push those edits, or stash them,
then run `flamconf update` again. flamconf never merges or rebases for you.

### "Waiting for another flamconf command to finish..."

Only one flamconf command changes a machine's files at a time. Another one
is running, perhaps `flamconf watch` in another terminal. The command goes
on once that one finishes or stops.

### A template doesn't render

The error names the file and line. Run `flamconf lint` on the registry
folder to check every template, including variables that a module doesn't
declare and fields that templates don't have. See
[Templates](registry.md#templates).

## Moving from another dotfile manager

The quickest way in is [`flamconf adopt`](commands.md#adopt). It moves files
you already have into a registry module and installs them back as links, so
nothing changes for the programs using them. Do it a few files at a time,
check with `flamconf status`, and commit the registry as you go.

1. Make a registry: `flamconf init --new ~/dotfiles` starts one, with an
   example module you can delete, and sets this machine up to use it.
2. Undo the other tool's links for a group of files, so that the real files
   are in your home folder again (see below), or adopt plain files directly.
3. Run `flamconf adopt ~/.zshrc ~/.config/zsh --module zsh` for each group.
4. Add the other platforms' destinations to the new `module.yaml` files
   where a file belongs on them too, since `adopt` writes the `dest` for
   this platform only.
5. Make the registry a git repository and push it, then run
   `flamconf init <git-url>` and `flamconf install <modules>` on your other
   machines.

### From GNU Stow, or links you made yourself

`adopt` refuses links. Replace each link with the file it points to first,
for example with `stow -D <package>` and then copying the package's files
back into place. Or skip `adopt`: copy the package folder into the registry
as a module, and write a `module.yaml` with a file entry for each file or
folder in it, with its `dest` under `~`. Then remove the Stow links
(`stow -D <package>`) and run `flamconf install`.

### From a bare git repository or yadm

Your files are real files in your home folder, so `flamconf adopt` takes
them as they are. Keep the old repository until the registry is set up on
every machine, then stop using it.

### From chezmoi

chezmoi keeps copies, not links. Run `chezmoi apply` so that your home
folder is up to date, then adopt the files from there. chezmoi templates
are Go templates too, but they use different names: in flamconf a template
ends in `.tmpl` and uses `{{ .OS }}`, `{{ .Hostname }}`, `{{ .Vars.name }}` and
`{{ secret "name" }}` (see [Templates](registry.md#templates)). Rewrite them
by hand, and declare their answers as module
[variables](registry.md#variables).

### Files that differ between machines

Before adopting a file that varies between your machines, compare the
versions. If they differ only in a few values, such as an email or a path,
adopt one of them, rename it to end in `.tmpl` in the registry, and replace
those values with variables or machine facts. If they are entirely
different, use a separate file entry for each machine, limited with
[`when`](registry.md#conditions), or a different module for each.
