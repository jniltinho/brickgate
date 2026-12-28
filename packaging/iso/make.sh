#!/bin/sh
# dist/go-astaro-VERSION-amd64.iso from dist/go-astaro_amd64.deb, in a container without privileges that sees nothing of
# this machine but a volume of Docker with the packages of earlier builds. See docs/iso.md.
set -eu
cd "$(dirname "$0")/../.."
version=$1
id=$(docker run -d --rm -v go-astaro-iso-packages:/cache debian:trixie sleep infinity)
trap 'docker stop -t 1 "$id" >/dev/null' EXIT INT TERM
docker exec "$id" mkdir -p /w/profiles
docker cp -q packaging/iso/profile/. "$id:/w/profiles/"
for f in conf snapshot build.sh; do docker cp -q "packaging/iso/$f" "$id:/w/"; done
docker cp -q dist/go-astaro_amd64.deb "$id:/w/"
docker exec "$id" bash /w/build.sh
out="go-astaro-$version-amd64"
docker cp -q "$id:/w/go-astaro.iso" "dist/$out.iso"
docker cp -q "$id:/w/go-astaro.packages.txt" "dist/$out.packages.txt"
cd dist
sha256sum "$out.iso" "$out.packages.txt" >"$out.sha256"
ls -l "$out".*
