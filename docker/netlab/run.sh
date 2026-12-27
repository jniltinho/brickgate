#!/bin/sh
# Runs every TestLab of bin/lab at the same time, each in a container, and so in a network, of its own.
# run.sh [pattern of test names]
cd "$(dirname "$0")/../.." || exit 1
run() { docker run --rm --privileged --network=none -v "$PWD/bin/lab:/lab:ro" go-astaro-netlab "$@"; }
out=$(mktemp -d) && trap 'rm -rf "$out"' EXIT
for file in bin/lab/*.test; do
	name=$(basename "$file")
	for t in $(run "/lab/$name" -test.list "${1:-.}" | grep ^TestLab); do
		{ run "/lab/$name" -test.v -test.run "^$t\$" >"$out/$t" 2>&1 || touch "$out/failed"; } &
	done
done
wait
grep -hv '^=== \|^PASS$' "$out"/Test*
[ ! -e "$out/failed" ]
