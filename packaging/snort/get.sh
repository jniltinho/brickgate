#!/bin/sh
# dist/brickgate-snort_amd64.deb: the file that the repository of apt has, or a new build when it has another version.
set -eu
cd "$(dirname "$0")/../.."
d=$(mktemp -d)
trap 'rm -rf "$d"' EXIT
new=$(python3 packaging/apt/published.py "$d")
mkdir -p dist
if [ "$new" = true ]; then
	make dist/brickgate-snort_amd64.deb
else
	cp "$(ls -v "$d"/brickgate-snort_*_amd64.deb | tail -n 1)" dist/brickgate-snort_amd64.deb
fi
