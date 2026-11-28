# Quickstart

This walks through making a registry with one module, installing it, and
changing it. It takes about five minutes. You need flamconf
([installing](install.md)) and git.

## 1. Make a registry

> **In a hurry?** `flamconf init --new ~/dotfiles` creates the registry below
> (with a `name` variable too) and points flamconf at it, so you can skip to
> [step 3](#3-install-it). Push it to a git repo, as at the end of this step,
> when you want it on other machines.

A registry is a folder with a `registry.yaml` and one sub-folder per module.
Start one for your git config:

```sh
mkdir -p ~/dotfiles/git
cd ~/dotfiles
```

`registry.yaml` only needs a name:

```yaml
# ~/dotfiles/registry.yaml
name: my-dotfiles
```

A module is a folder with a `module.yaml` and the files it installs. This one
asks for your email once and fills it into `~/.gitconfig`:

```yaml
# ~/dotfiles/git/module.yaml
name: git
description: Git identity and aliases
tools: [git]
variables:
  email:
    prompt: Git email
files:
  - src: gitconfig.tmpl
    dest: ~/.gitconfig
```

The file ends in `.tmpl`, so it is a [template](registry.md#templates):

```ini
# ~/dotfiles/git/gitconfig.tmpl
[user]
  email = {{ .Vars.email }}
[alias]
  st = status -sb
```

Make it a git repo and push it somewhere your machines can reach, such as a
GitHub repo:

```sh
git init
git add .
git commit -m "Add git module"
git remote add origin https://github.com/you/dotfiles
git push -u origin main
```

## 2. Point flamconf at it

```console
$ flamconf init https://github.com/you/dotfiles
Cloning into '/home/you/.config/flamconf/registry'...
Using registry "my-dotfiles" from /home/you/.config/flamconf/registry (1 modules).
```

flamconf clones the registry into its own config folder (see
[Where flamconf keeps its files](files.md#where-flamconf-keeps-its-files)).
You can also pass a local folder, `flamconf init ~/dotfiles`, and flamconf
uses it where it is.

```console
$ flamconf list
MODULE  PLATFORMS  DESCRIPTION
git     all        Git identity and aliases
$ flamconf show git
git: Git identity and aliases
Platforms: all
Tools: git

Variables:
  email: Git email

Files on linux/amd64:
  gitconfig.tmpl -> ~/.gitconfig [template, linked]
```

## 3. Install it

```console
$ flamconf install git
Git email (git.email): me@example.com
git
  created   ~/.gitconfig -> ~/.config/flamconf/rendered/git/gitconfig
```

flamconf rendered the template with your answer and linked `~/.gitconfig` to
the rendered copy. The answer is saved, so it isn't asked again. To give it
without being asked, or change it later, use
`flamconf install git --set git.email=me@example.com`.

If `~/.gitconfig` already existed, flamconf would have stopped and changed
nothing. Look at your file, then pass `--backup` to have flamconf move it into
its backups folder and install anyway.

## 4. Check it

```console
$ flamconf status
git
  in sync     ~/.gitconfig (link)

All 1 file is in sync.
$ flamconf doctor
git: ok

No problems found.
```

`status` compares each installed file with what `install` would put there,
`diff` shows the differences, and `doctor` also checks that the module's
`tools` are on your `PATH`.

## 5. Change it

Edit the template in the registry, commit and push, as you would any repo.
Add an alias to `gitconfig.tmpl`:

```ini
  co = checkout
```

Then, on each machine:

```console
$ flamconf update
Registry pulled 1 commit:
  da9a79c Add co alias
Files changed:
  changed  git/gitconfig.tmpl

git
  updated   ~/.gitconfig -> ~/.config/flamconf/rendered/git/gitconfig
```

`update` pulls the registry and installs your modules again.
`flamconf update --dry-run` shows the commits first, without pulling.

A file that isn't a template is linked straight to the registry, so editing
the installed file edits the registry clone: commit and push from there
(`~/.config/flamconf/registry` on Linux). Edits to a file installed as a
copy stay on this machine until `flamconf save` copies them into the
registry; see [`save`](commands.md#save).

Already have configs on this machine? `flamconf adopt ~/.vimrc` copies a
file (or folder) into a new module of the registry and links it back, so
you don't have to write the `module.yaml` yourself. See
[`adopt`](commands.md#adopt).

## 6. Set up another machine

Install flamconf, then:

```sh
flamconf init https://github.com/you/dotfiles
flamconf install git
```

To install the same modules and answers everywhere, write them in an
[install file](commands.md#install-files) and run
`flamconf install --file machine.yaml`. Its [profiles](commands.md#profiles)
let one file give work, home and server machines different modules, and a
machine can combine several.

## Next

- [Registry reference](registry.md): every `module.yaml` field, folder trees,
  copies, once-only files, templates, secrets, tools and suggested commands.
- [Commands](commands.md): what each command does, and its flags.
- [How files are installed](files.md): links, copies, Windows, and where
  flamconf keeps its files.
- [`examples/registry`](https://github.com/capitnflam/flamconf/tree/main/examples/registry): a registry using every feature.
