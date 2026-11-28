#!/bin/sh
# Starts the flamconf sandbox: copies a registry into ~/registry as a git
# repo with one commit, points flamconf at it, then runs the command given
# (a login shell by default).
#
# The registry is the one mounted at /mnt/registry, if any, or else the
# repository's examples/registry. It is a copy, so nothing done in the
# sandbox changes the folder on your machine.
set -eu

src=/opt/flamconf/example-registry
if [ -d /mnt/registry ]; then
	src=/mnt/registry
fi

if [ ! -d "$HOME/registry" ]; then
	cp -R "$src" "$HOME/registry"
	rm -rf "$HOME/registry/.git"
	git -C "$HOME/registry" init --quiet --initial-branch main
	git -C "$HOME/registry" add --all
	git -C "$HOME/registry" -c user.name=sandbox -c user.email=sandbox@localhost \
		commit --quiet --message "registry for the sandbox"
	# A file:// URL makes flamconf clone it, as it would a real remote, so
	# `flamconf update` pulls what you commit in ~/registry.
	if ! out=$(flamconf init "file://$HOME/registry" 2>&1); then
		printf '%s\n' "$out" >&2
		exit 1
	fi
fi

if [ -t 1 ]; then
	cat <<'MSG'
flamconf sandbox: a throwaway home with flamconf built from your checkout.

  ~/registry   the registry, a git repo. flamconf uses a clone of it, so
               commit changes here and run `flamconf update` to pull them.

Try: flamconf list, flamconf install zsh, flamconf status, then `zsh`.
Secrets: export FLAMCONF_SECRET_NPM_TOKEN=... before installing npm.
Everything here is gone when you exit.

MSG
fi

exec "$@"
