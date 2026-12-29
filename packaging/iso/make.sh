#!/bin/sh
# dist/brickgate-VERSION-amd64.iso from dist/brickgate_amd64.deb and dist/brickgate-snort_amd64.deb, in a container without privileges that sees nothing of
# this machine but a volume of Docker with the packages of earlier builds. See docs/iso.md.
set -eu
cd "$(dirname "$0")/../.."
version=$1
id=$(docker run -d --rm -v brickgate-iso-packages:/cache debian:trixie sleep infinity)
trap 'docker stop -t 1 "$id" >/dev/null' EXIT INT TERM
docker exec "$id" mkdir -p /w/profiles
docker cp -q packaging/iso/profile/. "$id:/w/profiles/"
for f in conf snapshot build.sh; do docker cp -q "packaging/iso/$f" "$id:/w/"; done
for p in brickgate brickgate-snort; do docker cp -q "dist/${p}_amd64.deb" "$id:/w/"; done
docker exec "$id" bash /w/build.sh
out="brickgate-$version-amd64"
docker cp -q "$id:/w/brickgate.iso" "dist/$out.iso"
docker cp -q "$id:/w/brickgate.packages.txt" "dist/$out.packages.txt"
cd dist
sha256sum "$out.iso" "$out.packages.txt" >"$out.sha256"
ls -l "$out".*
