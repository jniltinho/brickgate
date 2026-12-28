#!/bin/sh
# Installs the package of this build. Runs again at each "make vm": the configuration stays.
set -eu
deb=/tmp/go-astaro.deb
if [ -e /etc/systemd/system/go-astaro.service ] && [ ! -L /etc/systemd/system/go-astaro.service ]; then # of the time before the package
	rm -f /etc/systemd/system/go-astaro.service /etc/systemd/system/go-astaro-agent.service /etc/default/go-astaro /usr/bin/go-astaro
fi
# packages come by the card of VirtualBox: the Internet interface of the configuration may lead nowhere
away() { for half in 0.0.0.0/1 128.0.0.0/1; do ip route "$1" "$half" via 10.0.2.2 dev eth0 || true; done; }
trap 'away del' EXIT
away replace
# the corrections of Debian since the image was made, and from now on by itself; without Internet it goes on with what it has
if apt-get update -q; then
	DEBIAN_FRONTEND=noninteractive apt-get -qy -o Dpkg::Options::=--force-confold full-upgrade
	DEBIAN_FRONTEND=noninteractive apt-get install -qy unattended-upgrades
fi
DEBIAN_FRONTEND=noninteractive apt-get install -qy --reinstall --allow-downgrades -o Dpkg::Options::=--force-confold "$deb"
rm -f "$deb"

if [ ! -e /root/console-password ]; then
	(umask 077 && head -c 18 /dev/urandom | base64 >/root/console-password.new)
	# the NAT of VirtualBox is how this computer reaches the machine, for the console and for "vagrant ssh"
	go-astaro setup --keep-network --allow 10.0.2.0/24 --ssh 10.0.2.0/24 </root/console-password.new
	mv /root/console-password.new /root/console-password
fi
newest=$(ls /boot/vmlinuz-* | sort -V | tail -n 1)
if [ "$newest" != "/boot/vmlinuz-$(uname -r)" ]; then
	echo "A new kernel, ${newest#/boot/vmlinuz-}: the machine starts again now"
	systemd-run -q --on-active=3 systemctl reboot
fi
echo "Console: https://127.0.0.1:4445  user: admin  password: make vm-password"
