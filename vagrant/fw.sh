#!/bin/sh
# Installs the package of this build. Runs again at each "make vm": the configuration stays.
set -eu
deb=/tmp/go-astaro.deb
if [ -e /etc/systemd/system/go-astaro.service ] && [ ! -L /etc/systemd/system/go-astaro.service ]; then # of the time before the package
	rm -f /etc/systemd/system/go-astaro.service /etc/systemd/system/go-astaro-agent.service /etc/default/go-astaro /usr/bin/go-astaro
fi
dpkg -s charon-systemd >/dev/null 2>&1 || apt-get update -q
DEBIAN_FRONTEND=noninteractive apt-get install -qy --reinstall --allow-downgrades -o Dpkg::Options::=--force-confold "$deb"
rm -f "$deb"

if [ ! -e /root/console-password ]; then
	(umask 077 && head -c 18 /dev/urandom | base64 >/root/console-password.new)
	# the NAT of VirtualBox is how this computer reaches the machine, for the console and for "vagrant ssh"
	go-astaro setup --keep-network --allow 10.0.2.0/24 --ssh 10.0.2.0/24 </root/console-password.new
	mv /root/console-password.new /root/console-password
fi
echo "Console: https://127.0.0.1:4445  user: admin  password: make vm-password"
