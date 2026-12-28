#!/bin/sh
# ntopng on "fw" (make vm-ntopng) or "gate" (vagrant provision gate --provision-with ntopng), as docs/network-usage.md says
set -eu
export DEBIAN_FRONTEND=noninteractive
# by the card of VirtualBox: the Internet of the lab leads nowhere
away() { for half in 0.0.0.0/1 128.0.0.0/1; do ip route "$1" "$half" via 10.0.2.2 dev eth0 || true; done; }
trap 'away del' EXIT
away replace
apt-get install -qy --no-install-recommends wget gpg ca-certificates
wget -qO /etc/apt/keyrings/ntop.asc https://packages.ntop.org/apt-stable/ntop.key
gpg --show-keys --with-colons /etc/apt/keyrings/ntop.asc | grep -q '^fpr:*8E07231F05757F56FECE39773D84C955924F7599:'
for d in x64 all; do echo "deb [signed-by=/etc/apt/keyrings/ntop.asc] https://packages.ntop.org/apt-stable/trixie $d/"; done >/etc/apt/sources.list.d/ntop.list
printf 'Package: *\nPin: origin packages.ntop.org\nPin-Priority: -1\n\nPackage: ntopng ntopng-data pfring ndpi ntop-license\nPin: origin packages.ntop.org\nPin-Priority: 500\n' >/etc/apt/preferences.d/ntop
apt-get update -q
apt-get install -qy --no-install-recommends ntopng ethtool
systemctl disable -q --now redis-server ntopng
sed -i 's/^[^#]/#&/' /etc/cron.d/ntopng
