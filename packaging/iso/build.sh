#!/bin/bash
# In the container: makes /w/go-astaro.iso and the list of its packages. make.sh calls it.
set -euo pipefail
read -r date </w/snapshot
archive=http://snapshot.debian.org/archive
export DEBIAN_FRONTEND=noninteractive

# the tools are of the same day as what goes into the image
rm -f /etc/apt/sources.list.d/*
cat >/etc/apt/sources.list <<EOF
deb [check-valid-until=no] $archive/debian/$date trixie main
deb [check-valid-until=no] $archive/debian-security/$date trixie-security main
EOF
apt-get update -q
apt-get install -qy curl >/dev/null
# 0.6.9, the one of trixie, cannot make an image of trixie
curl -fsSLo /tmp/simple-cdd.deb "$archive/debian/$date/pool/main/s/simple-cdd/simple-cdd_0.6.10_all.deb"
echo "cf061b5b12b2898ce0d992819bd2b979db735fb5f0a194a4b3c26a57e5729dda  /tmp/simple-cdd.deb" | sha256sum -c
apt-get install -qy /tmp/simple-cdd.deb xorriso isolinux lsb-release >/dev/null

cat >>/w/conf <<EOF
debian_mirror="$archive/debian/$date/"
security_mirror="$archive/debian-security/$date/"
EOF
useradd -m builder
chown -R builder /w
test -x /w/profiles/go-astaro.postinst # simple-cdd leaves out, without a word, a script that cannot run
# the packages of earlier builds, if any: the snapshot is slow, and their checksums are compared with the index again
if [ -d /cache/pool ]; then
	install -d -o builder /w/tmp /w/tmp/mirror
	cp -r /cache/pool /w/tmp/mirror/
	chown -R builder /w/tmp
fi
su builder -c "cd /w && build-simple-cdd --conf conf" || { tail -n 40 /w/tmp/log/build-debian-cd.log >&2; exit 1; }

if [ -d /cache ]; then
	tar -C /w/tmp/mirror --exclude='go-astaro*' -cf - pool | tar -C /cache -xf -
fi
cp /w/images/*.iso /w/go-astaro.iso
xorriso -indev /w/go-astaro.iso -osirrox on -extract /dists /tmp/dists 2>/dev/null
find /tmp/dists/trixie -path '*binary-amd64/Packages.gz' -exec zcat {} + | awk '/^Package:/{p=$2} /^Version:/{print p, $2}' | sort -u >/w/go-astaro.packages.txt
for p in $(grep -hv '^#' /w/profiles/go-astaro.packages /w/profiles/go-astaro.downloads); do
	grep -q "^$p " /w/go-astaro.packages.txt || { echo "the image has no package $p" >&2; exit 1; }
done
