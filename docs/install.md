# Installing flamconf

flamconf is a single program with no dependencies, built for Linux, macOS
and Windows on amd64 and arm64. `git` must be on your `PATH` to use a git
registry (`flamconf init <url>` and `flamconf update` run it); a registry in
a local folder needs nothing else.

> No release has been tagged yet. Until the first one, the Homebrew tap, the
> Scoop bucket and the release downloads below are empty: build from source
> with `go install` instead. The first `v*` tag publishes all three.

## Homebrew (macOS and Linux)

The flamconf repo is its own Homebrew tap. Each release commits a cask to its
`Casks/` folder.

```sh
brew tap capitnflam/flamconf https://github.com/capitnflam/flamconf
brew install --cask flamconf
```

The cask also installs the bash, zsh and fish completions. `brew upgrade
--cask flamconf` updates it. The binary isn't notarized, so the cask clears
the macOS quarantine flag on install; without that, macOS would refuse to run
it.

## Scoop (Windows)

The flamconf repo is also a Scoop bucket. Each release commits a manifest to
its `bucket/` folder.

```powershell
scoop bucket add flamconf https://github.com/capitnflam/flamconf
scoop install flamconf/flamconf
```

`scoop update flamconf` updates it. The PowerShell completion script is in the
install folder's `completions\` (see [Shell completions](#shell-completions)).

Symlinks on Windows need Developer Mode or an elevated shell. flamconf works
without them, installing copies instead: see
[Windows and the copy fallback](files.md#windows-and-the-copy-fallback).

## Release downloads

Each [release](https://github.com/capitnflam/flamconf/releases) has an archive
for every system, named `flamconf_<version>_<os>_<arch>`: a `.tar.gz` for
Linux (`linux`) and macOS (`darwin`), a `.zip` for Windows (`windows`), each
for `amd64` and `arm64`. An archive holds the `flamconf` program (or
`flamconf.exe`), `LICENSE`, `README.md` and the completion scripts in
`completions/`.

1. Download the archive for your system, and `checksums.txt`.
2. Check it: `sha256sum -c checksums.txt --ignore-missing` (on macOS,
   `shasum -a 256 -c checksums.txt --ignore-missing`; in PowerShell, compare
   `Get-FileHash <archive>` with the line in `checksums.txt`).
3. Unpack it and put `flamconf` somewhere on your `PATH`, such as
   `~/.local/bin` or `/usr/local/bin`.

On macOS, a downloaded binary is quarantined. If macOS won't open it, run
`xattr -d com.apple.quarantine /path/to/flamconf` once.

## With Go

With Go installed (the version in [`go.mod`](../go.mod) or newer):

```sh
go install github.com/capitnflam/flamconf/cmd/flamconf@latest
```

This puts `flamconf` in `$(go env GOPATH)/bin` (usually `~/go/bin`), which
must be on your `PATH`. `@latest` is the newest tag once there is one, and
the latest commit on `main` until then; `@main` always builds `main`.
`flamconf --version` prints `dev` for a build made this way.

## Check it works

```sh
flamconf --version
flamconf --help
```

Then follow the [quickstart](quickstart.md).

## Shell completions

`flamconf completion <shell>` prints a completion script for `bash`, `zsh`,
`fish` or `powershell`. It completes commands, flags, module names from your
registry (for `show`, `install`, `status`, `diff` and `doctor`), installed modules (for
`uninstall`) and platform names for `--os`. `flamconf completion <shell>
--help` says where to load it.

Homebrew installs the bash, zsh and fish scripts for you. The release archives
(and Scoop's install folder) hold all four in `completions/`. To write one
yourself:

```sh
flamconf completion bash > ~/.local/share/bash-completion/completions/flamconf
flamconf completion zsh > "${fpath[1]}/_flamconf"
flamconf completion fish > ~/.config/fish/completions/flamconf.fish
```

```powershell
flamconf completion powershell | Out-String | Invoke-Expression   # add to $PROFILE
```

## Uninstalling flamconf

Run `flamconf uninstall` on your modules first if you want their files gone
(see [`uninstall`](commands.md#uninstall)): installed links point into the
registry and flamconf's config folder, so they break when those are deleted. Then remove the program
(`brew uninstall --cask flamconf`, `scoop uninstall flamconf`, or delete the
binary) and, if you like, flamconf's config folder (see
[Where flamconf keeps its files](files.md#where-flamconf-keeps-its-files)).
