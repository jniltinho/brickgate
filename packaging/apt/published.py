#!/usr/bin/env python3
"""published.py DIRECTORY [URL]: the packages brickgate-snort that our repository already has.

The version of packaging/snort/versions is built once: whoever installed it has the same file as whoever installs it
later. The version before it stays, for the way back. Prints "true" when the version has to be built.
"""
import hashlib, pathlib, subprocess, sys, tempfile, urllib.request

HERE = pathlib.Path(__file__).parent
KEEP = 1  # versions of before


def get(url):
    with urllib.request.urlopen(url, timeout=60) as r:
        return r.read()


def stanzas(text):
    return [dict(l.split(": ", 1) for l in s.splitlines() if ": " in l and l[0] != " ") for s in text.split("\n\n") if s.strip()]


def main(out, url="https://jniltinho.github.io/brickgate/apt"):
    out = pathlib.Path(out)
    out.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory() as d:
        d = pathlib.Path(d)
        (d / "InRelease").write_bytes(get(url + "/InRelease"))
        subprocess.run(["gpg", "--homedir", d, "--quiet", "--dearmor", "-o", d / "key.gpg", HERE / "brickgate.asc"], check=True)
        release = subprocess.run(["gpgv", "--quiet", "--keyring", d / "key.gpg", "-o", "-", d / "InRelease"], check=True, stdout=subprocess.PIPE).stdout.decode()
    packages = get(url + "/Packages")
    sums = release.split("SHA256:\n", 1)[1]
    assert f" {hashlib.sha256(packages).hexdigest()} " in sums, "Packages is not the one that was signed"

    v = dict(l.split("=", 1) for l in (HERE / "../snort/versions").read_text().splitlines() if "=" in l and l[0] != "#")
    want = f"{v['SNORT']}-{v['REVISION']}"
    have = {s["Version"]: s for s in stanzas(packages.decode()) if s["Package"] == "brickgate-snort"}
    order = subprocess.run(["sort", "-V"], input="\n".join(have), text=True, check=True, stdout=subprocess.PIPE).stdout.split()
    before = [x for x in order if x != want][-KEEP:]
    for version in before + [want] * (want in have):
        deb = get(url + "/" + have[version]["Filename"].removeprefix("./"))
        assert hashlib.sha256(deb).hexdigest() == have[version]["SHA256"], version
        (out / f"brickgate-snort_{version}_amd64.deb").write_bytes(deb)
    print("false" if want in have else "true")


if __name__ == "__main__":
    main(*sys.argv[1:])
