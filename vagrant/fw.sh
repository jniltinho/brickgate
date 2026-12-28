#!/bin/sh
# Installs the binary and the units of this build. Runs again at each "make vm": the configuration stays.
set -eu
from=/tmp/go-astaro
if ! dpkg -s nftables conntrack openvpn >/dev/null 2>&1; then
	apt-get update -q
	DEBIAN_FRONTEND=noninteractive apt-get install -qy nftables conntrack openvpn
	systemctl disable --now openvpn.service nftables.service # both belong to the agent
fi
id go-astaro >/dev/null 2>&1 || useradd --system --home-dir /var/lib/go-astaro --shell /usr/sbin/nologin go-astaro
install -m 0755 "$from/go-astaro" /usr/bin/go-astaro
install -m 0644 "$from"/systemd/*.service /etc/systemd/system/
rm -rf "$from"
echo 'GO_ASTARO_ADDR=[::]:4444' >/etc/default/go-astaro

if [ ! -e /root/console-password ]; then
	install -d -o go-astaro -g go-astaro -m 0750 /var/lib/go-astaro
	(umask 077 && head -c 18 /dev/urandom | base64 >/root/console-password.new)
	# the NAT of VirtualBox is how this computer reaches the machine, for the console and for "vagrant ssh"
	runuser -u go-astaro -- env GO_ASTARO_DATA_DIR=/var/lib/go-astaro /usr/bin/go-astaro setup --allow 10.0.2.0/24 --ssh 10.0.2.0/24 </root/console-password.new
	mv /root/console-password.new /root/console-password
fi
systemctl daemon-reload
systemctl enable systemd-networkd go-astaro-agent go-astaro
systemctl restart go-astaro-agent go-astaro
echo "Console: https://127.0.0.1:4445  user: admin  password: make vm-password"
