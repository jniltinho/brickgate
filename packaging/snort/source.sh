#!/bin/sh
# source.sh DIRECTORY: all that brickgate-snort is built from, to give beside the package.
set -eu
here=$(dirname "$(realpath "$0")")
. "$here/versions"
mkdir -p "$1" && cd "$1"
curl -fsSL -o "libdaq-$DAQ.tar.gz" "https://github.com/snort3/libdaq/archive/refs/tags/v$DAQ.tar.gz"
curl -fsSL -o "snort3-$SNORT.tar.gz" "https://github.com/snort3/snort3/archive/refs/tags/$SNORT.tar.gz"
printf '%s  %s\n' "$DAQ_SHA256" "libdaq-$DAQ.tar.gz" "$SNORT_SHA256" "snort3-$SNORT.tar.gz" | sha256sum -c -
tar czf "brickgate-snort-$SNORT-$REVISION.tar.gz" -C "$here/.." snort
