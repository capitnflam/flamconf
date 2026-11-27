#!/bin/sh
# Writes flamconf's shell completion scripts to completions/, for the release
# archives and the Homebrew formula. Run by GoReleaser before it builds.
set -eu
rm -rf completions
mkdir completions
go build -o completions/flamconf-tmp ./cmd/flamconf
for shell in bash zsh fish; do
	completions/flamconf-tmp completion "$shell" > "completions/flamconf.$shell"
done
completions/flamconf-tmp completion powershell > completions/flamconf.ps1
rm completions/flamconf-tmp
