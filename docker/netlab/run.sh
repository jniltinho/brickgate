#!/bin/sh
# Runs every TestLab of bin/lab at the same time, each in a container, and so in a network, of its own.
# run.sh [pattern of test names]
#
# Never --privileged, and never an init of systemd inside: it would write settings of the kernel that belong to the
# whole machine. These are the capabilities for namespaces, networkd and nftables, and /proc/sys/net of the container.
cd "$(dirname "$0")/../.." || exit 1
run() {
	docker run --rm --network=none --cap-add=NET_ADMIN --cap-add=NET_BROADCAST --cap-add=SYS_ADMIN --cap-add=BPF \
		--security-opt=apparmor=unconfined --security-opt=systempaths=unconfined --tmpfs=/run --device=/dev/net/tun -v "$PWD/bin/lab:/lab:ro" go-astaro-netlab "$@"
}
out=$(mktemp -d) && trap 'rm -rf "$out"' EXIT
for file in bin/lab/*.test; do
	name=$(basename "$file")
	for t in $(run "/lab/$name" -test.list "${1:-.}" | grep ^TestLab); do
		[ "$t" = TestLabSize ] && size=$name && continue
		{ run "/lab/$name" -test.v -test.run "^$t\$" >"$out/$t" 2>&1 || touch "$out/failed"; } &
	done
done
wait
# it measures time, so nothing else runs meanwhile
[ -z "$size" ] || run "/lab/$size" -test.v -test.run '^TestLabSize$' >"$out/TestLabSize" 2>&1 || touch "$out/failed"
grep -hv '^=== \|^PASS$' "$out"/Test*
[ ! -e "$out/failed" ]
