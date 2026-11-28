#!/bin/sh
# Builds flamconf from this checkout into a Docker image and opens a shell in
# a throwaway container, to try flamconf by hand without touching your own
# dotfiles. See "Trying flamconf in a sandbox" in the README.
#
#   scripts/sandbox.sh                       the example registry, a shell
#   scripts/sandbox.sh -r ~/dotfiles         a copy of your own registry
#   scripts/sandbox.sh flamconf list         run one command instead
set -eu

usage() {
	echo "usage: $0 [-r registry-folder] [command...]" >&2
	exit 2
}

registry=
while getopts r:h opt; do
	case $opt in
	r) registry=$OPTARG ;;
	*) usage ;;
	esac
done
shift $((OPTIND - 1))

root=$(cd "$(dirname "$0")/.." && pwd)
image=flamconf-sandbox

docker build --quiet --tag "$image" --file "$root/scripts/sandbox/Dockerfile" "$root" >/dev/null

set -- --rm --hostname sandbox "$image" "$@"
if [ -n "$registry" ]; then
	if [ ! -d "$registry" ]; then
		echo "$0: $registry is not a folder" >&2
		exit 1
	fi
	registry=$(cd "$registry" && pwd)
	# Read-only: the sandbox works on a copy of it.
	set -- --volume "$registry:/mnt/registry:ro" "$@"
fi
if [ -t 0 ] && [ -t 1 ]; then
	set -- --interactive --tty "$@"
fi
exec docker run "$@"
