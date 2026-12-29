#!/bin/sh
# build.sh OUT: the package brickgate-snort, in a clean debian:13 as root. OUT keeps the sources that were used.
#   docker run --rm -v $PWD/packaging/snort:/pkg:ro -v $PWD/dist:/out debian:13 sh /pkg/build.sh /out
set -eu
here=$(dirname "$(realpath "$0")") out=$(realpath "$1") work=${WORK:-/work} root=/usr/lib/brickgate-snort
. "$here/versions"
export DEBIAN_FRONTEND=noninteractive
apt-get update -q >/dev/null
# no libssl-dev, so that nothing finds OpenSSL
apt-get install -qy --no-install-recommends ca-certificates curl cmake ninja-build g++ make pkgconf flex libfl-dev bison autoconf automake \
	libtool python3 dpkg-dev libdumbnet-dev libhwloc-dev libluajit-5.1-dev libgnutls28-dev libpcap-dev libpcre2-dev zlib1g-dev libmnl-dev \
	libvectorscan-dev liblzma-dev >/dev/null
get() { # NAME VERSION TAG SHA256
	[ -f "$out/$1-$2.tar.gz" ] || curl -fsSL -o "$out/$1-$2.tar.gz" "https://github.com/snort3/$1/archive/refs/tags/$3.tar.gz"
	echo "$4  $out/$1-$2.tar.gz" | sha256sum -c -
	tar xzf "$out/$1-$2.tar.gz" -C "$work"
}
mkdir -p "$work" && cd "$work"
get libdaq "$DAQ" "v$DAQ" "$DAQ_SHA256"
get snort3 "$SNORT" "$SNORT" "$SNORT_SHA256"
hard="-O2 -g0 -fstack-protector-strong -D_FORTIFY_SOURCE=3 -fstack-clash-protection -fcf-protection"

cd "$work/libdaq-$DAQ" && ./bootstrap >/dev/null 2>&1
CFLAGS="$hard" LDFLAGS="-Wl,-z,relro,-z,now" ./configure --prefix=$root --disable-static $(for m in afpacket bpf divert dump fst gwlb netmap pcap savefile trace; do
	echo --disable-$m-module; done) >/dev/null
make -j"$(nproc)" install >/dev/null

cd "$work/snort3-$SNORT" && python3 "$here/patch.py" .
PKG_CONFIG_PATH=$root/lib/pkgconfig cmake -S . -B b -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=$root -DENABLE_STATIC_DAQ=OFF \
	-DCMAKE_CXX_FLAGS="$hard -fPIE -isystem $here" -DCMAKE_EXE_LINKER_FLAGS="-pie -Wl,-z,relro,-z,now -Wl,-rpath,$root/lib"
ninja -C b install >b/ninja.log || { grep -m3 -A8 "error" b/ninja.log; exit 1; }

deb=$work/deb doc=$work/deb/usr/share/doc/brickgate-snort
rm -rf "$deb" && mkdir -p "$deb$root/lib/daq" "$deb$root/bin" "$deb$root/etc" "$deb/DEBIAN" "$doc" "$work/debian"
strip -o "$deb$root/bin/snort" $root/bin/snort
cp -P $root/lib/libdaq.so.* "$deb$root/lib/" && strip "$deb$root"/lib/libdaq.so.*.*.*
strip -o "$deb$root/lib/daq/daq_nfq.so" $root/lib/daq/daq_nfq.so
cp $root/etc/snort/*.lua $root/etc/snort/*.map "$deb$root/etc/" 2>/dev/null || cp $root/etc/snort/*.lua "$deb$root/etc/"
{
	echo "Snort $SNORT and LibDAQ $DAQ, (C) Cisco and others, GPL version 2 only. Changed by BrickGate: GnuTLS in the place of OpenSSL, and no raw socket."
	echo "Source, our changes and the scripts: https://jniltinho.github.io/brickgate/apt/source/ and https://github.com/jniltinho/brickgate, packaging/snort."
	cat LICENSE
} >"$doc/copyright"
cd "$work" && printf 'Source: brickgate-snort\n\nPackage: brickgate-snort\nArchitecture: amd64\n' >debian/control
deps=$(dpkg-shlibdeps -O --ignore-missing-info -l"$root/lib" -e"$deb$root/bin/snort" -e"$deb$root/lib/daq/daq_nfq.so" 2>/dev/null | sed 's/^shlibs:Depends=//')
case "$deps" in *libssl* | "") echo "dependencies are not right: $deps"; exit 1 ;; esac
cat >"$deb/DEBIAN/control" <<END
Package: brickgate-snort
Version: $SNORT-$REVISION
Architecture: amd64
Maintainer: BrickGate <https://github.com/jniltinho/brickgate>
Installed-Size: $(du -sk "$deb/usr" | cut -f1)
Depends: $deps
Section: net
Priority: optional
Description: Snort 3 for the intrusion prevention of BrickGate
 The engine alone, without rules and without a service: BrickGate starts it when it is turned on.
END
dpkg-deb --root-owner-group -Zxz -b "$deb" "$out/brickgate-snort_amd64.deb"
apt-get install -qy "$out/brickgate-snort_amd64.deb" >/dev/null && $root/bin/snort -V && $root/bin/snort --daq-dir $root/lib/daq --daq-list
