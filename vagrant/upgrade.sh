#!/bin/sh
# The corrections of Debian since the image was made. Without Internet the machine goes on with what it has.
set -eu
export DEBIAN_FRONTEND=noninteractive
apt-get update -q || exit 0
# the image names the disk of who made it: GRUB is told the one of this machine
disk=$(find /dev/disk/by-id -name 'ata-*' ! -name '*-part*' | head -n 1)
echo "grub-pc grub-pc/install_devices multiselect $disk" | debconf-set-selections
dpkg --configure -a
apt-get -qy -o Dpkg::Options::=--force-confold full-upgrade
apt-get install -qy unattended-upgrades
