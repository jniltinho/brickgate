#!/bin/sh
# make.sh DIRECTORY PACKAGE.deb...: a repository of apt with those packages, signed with the only secret key of GNUPGHOME.
set -eu
out=$1 && shift
mkdir "$out"
for deb; do
	cp "$deb" "$out/$(dpkg-deb -f "$deb" Package)_$(dpkg-deb -f "$deb" Version)_amd64.deb"
done
cd "$out"
apt-ftparchive packages . >Packages
gzip -9nk Packages
o=APT::FTPArchive::Release
release=$(apt-ftparchive -o $o::Origin=BrickGate -o $o::Label=BrickGate -o $o::Suite=stable -o $o::Architectures=amd64 release .)
printf '%s\n' "$release" | gpg --batch --clearsign --digest-algo SHA512 -o InRelease
