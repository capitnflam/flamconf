# flamconf

A dotfile manager CLI for Linux, macOS and Windows. You keep your configs in a
**registry** (a git repo or folder), and flamconf installs the modules you pick
on each machine, filling in templates with that machine's details.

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

> Status: released, but before 1.0, so the registry format and commands may
> still change between versions; each change is listed in the
> [release notes](https://github.com/capitnflam/flamconf/releases).

## Install

```sh
go install github.com/capitnflam/flamconf/cmd/flamconf@latest
```

You can also use Homebrew
(`brew tap capitnflam/flamconf https://github.com/capitnflam/flamconf`, then
`brew install --cask flamconf`), Scoop on Windows, or a download from the
[releases page](https://github.com/capitnflam/flamconf/releases). See
[Installing flamconf](docs/install.md), including shell completions.

## Quickstart

A registry is a folder with a `registry.yaml` and a folder per module:

```
dotfiles/
  registry.yaml          # name: my-dotfiles
  git/
    module.yaml
    gitconfig.tmpl       # [user] email = {{ .Vars.email }}
```

```yaml
# git/module.yaml
name: git
variables:
  email:
    prompt: Git email
files:
  - src: gitconfig.tmpl
    dest: ~/.gitconfig
```

```sh
flamconf init https://github.com/you/dotfiles   # or a local folder
flamconf install git                            # asks for your email once
flamconf status                                 # is everything in sync?
flamconf update                                 # pull the registry, install again
```

To start from scratch, `flamconf init --new ~/dotfiles` creates a registry
like this one and uses it. The [quickstart](docs/quickstart.md) walks
through it step by step.

## Usage

```sh
flamconf init https://github.com/you/dotfiles   # or a local folder
flamconf init --new ~/dotfiles                  # start a new registry with an example module
flamconf layer add ~/dotfiles                   # stack a personal registry on top of a team one
flamconf list                                   # modules in the registry
flamconf show zsh                               # files, variables, suggested commands
flamconf show nvim --os windows                 # the same, as seen on another OS
flamconf install zsh nvim                       # install modules (and what they require)
flamconf install --file machine.yaml            # install the modules and answers in a file
flamconf install -f machine.yaml --profile work # plus the file's modules for work machines
flamconf install --dry-run                      # what reinstalling would change
flamconf install                                # bring installed modules up to date
flamconf export > machine.yaml                  # an install file to set up another machine the same way
flamconf adopt ~/.vimrc                         # move a file you have into the registry, link it back
flamconf edit zsh                               # edit a module's files in $EDITOR, then install it again
flamconf save                                   # copy edits of installed copies back into the registry
flamconf watch                                  # re-render templates and copies as you edit the registry
flamconf status                                 # which installed files match the registry
flamconf diff                                   # what install would change, as a diff
flamconf doctor                                 # drifted files, broken links, missing tools
flamconf lint .                                 # check a registry you are writing for mistakes
flamconf update                                 # pull the registry and layers, show what changed, install again
flamconf uninstall nvim                         # remove a module's files
flamconf restore latest                         # put back files install --backup moved aside
flamconf completion zsh                         # shell completions
```

Any command can use a registry folder directly with `--registry <folder>`
instead of the one set by `init`; repeat it to stack several as layers.

## Documentation

The documentation is published at
<https://capitnflam.github.io/flamconf/>, built from [`docs/`](docs).

- [Installing flamconf](docs/install.md): Homebrew, Scoop, release
  downloads, `go install`, shell completions.
- [Quickstart](docs/quickstart.md): make a registry, install it, change it.
- [Registry reference](docs/registry.md): `registry.yaml` and every
  `module.yaml` field: files and folder trees, links and copies, once-only
  files, templates, secrets, tools and suggested commands, and layering a
  personal registry on a team one.
- [Commands](docs/commands.md): every command and flag, install files, and
  the `status` states.
- [How files are installed](docs/files.md): tracking, files in the way, the
  Windows copy fallback, and where flamconf keeps its files.
- [Troubleshooting](docs/troubleshooting.md): fixing common problems, and
  moving from Stow, chezmoi, yadm or a bare git repository.
- [Changelog](docs/changelog.md): what changed in each release.
- [`examples/registry`](examples/registry): a registry using every feature.

## Development

```sh
go test ./...
go run ./cmd/flamconf --registry examples/registry list
```

### Trying flamconf in a sandbox

To try a change by hand without touching your own dotfiles, open a shell in
a throwaway Linux container (needs [Docker](https://docs.docker.com/get-docker/)):

```sh
scripts/sandbox.sh                    # the example registry
scripts/sandbox.sh -r ~/dotfiles      # a copy of your own registry
scripts/sandbox.sh flamconf list      # run one command instead of a shell
```

It builds flamconf from your checkout, so run it again after each change.
Inside, the home folder is empty apart from `~/registry`, a git copy of the
registry that flamconf is set up to use as if cloned from a remote: commit
there and run `flamconf update` to pull the change. zsh, git, Neovim (the
`EDITOR`, for `flamconf edit`) and passwordless `sudo` are installed. Your
own registry is mounted read-only and copied, and everything is gone when
you exit.

Without a POSIX shell, as in PowerShell, run the same thing with Docker
directly:

```sh
docker build -t flamconf-sandbox -f scripts/sandbox/Dockerfile .
docker run --rm -it flamconf-sandbox
docker run --rm -it -v "${HOME}/dotfiles:/mnt/registry:ro" flamconf-sandbox
```

### CI and releases

CI runs the tests on Linux, macOS and Windows, and builds every release
binary with [GoReleaser](https://goreleaser.com) to check that they build.

To release, push a tag such as `v0.1.0`. The release workflow runs the tests on
all three OSes again, then GoReleaser builds the archives and publishes them
with a changelog on the GitHub release. It then commits the Homebrew cask and
Scoop manifest to `main` over SSH, with a deploy key: the repo needs a deploy
key with write access, its private half in the `PACKAGES_DEPLOY_KEY` secret
of the `release` environment (which only `v*` tags may deploy to, so no other
branch's workflow can read the key), and "Deploy keys" in the bypass list of
the `main` ruleset (which otherwise only takes pull requests). GoReleaser is
pinned to an exact version in both workflows, since it runs with these
secrets: bump it by hand. Try it locally with
`goreleaser release --snapshot --clean`.
