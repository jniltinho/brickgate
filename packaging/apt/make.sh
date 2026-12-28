#!/bin/sh
# make.sh PACKAGE.deb DIRECTORY: a repository of apt with that package, signed with the only secret key of GNUPGHOME.
set -eu
deb=$(realpath "$1") out=$2
mkdir "$out" && cd "$out"
cp "$deb" "brickgate_$(dpkg-deb -f "$deb" Version)_amd64.deb"
apt-ftparchive packages . >Packages
gzip -9nk Packages
o=APT::FTPArchive::Release
release=$(apt-ftparchive -o $o::Origin=BrickGate -o $o::Label=BrickGate -o $o::Suite=stable -o $o::Architectures=amd64 release .)
printf '%s\n' "$release" | gpg --batch --clearsign --digest-algo SHA512 -o InRelease
