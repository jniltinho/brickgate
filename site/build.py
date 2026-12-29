#!/usr/bin/env python3
"""Writes the site: build.py RELEASE.json OUTPUT. The file is what "gh release view --json tagName,assets" gives.

[[text]] is English in the pages, and its translations come from pt.json and es.json: a missing one, or one too many, is an error.
{{name}} is a value of the build. No dependency but Python.
"""
import hashlib
import json
import pathlib
import re
import shutil
import sys

HERE = pathlib.Path(__file__).parent
SITE = "https://jniltinho.github.io/brickgate/"
REPO = "https://github.com/jniltinho/brickgate"
# directory, code of the language, its name
LANGS = (("", "en", "English"), ("pt/", "pt-BR", "Português"), ("es/", "es", "Español"))
TITLES = {
    "index": ("BrickGate: a firewall for Debian with a web console", "Free and open source network firewall for Debian 13: rules, NAT, OpenVPN, WireGuard and IPsec in one web console. A change that could cut off your access rolls back unless you confirm it."),
    "guide": ("BrickGate guide: install, rules, NAT, VPN, updates", "Learn how to install BrickGate, allow Internet access, publish a server, configure VPNs, install updates and recover from problems."),
}
HEAD = """<!doctype html>
<html lang="{{lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>[[%s]]</title>
<meta name="description" content="[[%s]]">
<link rel="canonical" href="{{self}}">
{{alternates}}
<meta property="og:type" content="website">
<meta property="og:title" content="[[%s]]">
<meta property="og:description" content="[[%s]]">
<meta property="og:url" content="{{self}}">
<meta property="og:image" content="{{site}}img/dashboard.png">
<meta name="twitter:card" content="summary_large_image">
<meta name="theme-color" content="#360d0b">
<link rel="icon" href="{{root}}favicon.svg">
<link rel="preload" href="{{root}}fonts/grotesk-Bold.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="{{root}}style.css?{{mark}}">
<script src="{{root}}site.js?{{mark}}" defer></script>
</head>
<body>
<a class="skip" href="#top">[[Skip to the content]]</a>
<header class="top"><div class="wrap">
<a class="brand" href="{{home}}"><img src="{{root}}favicon.svg" alt="" width="30" height="30">BrickGate</a>
<nav aria-label="[[Site]]"><a href="{{home}}#features">[[Features]]</a><a href="{{home}}#hardware">[[Hardware]]</a><a href="{{home}}#download">[[Download]]</a><a href="{{guide}}">[[Guide]]</a><a href="{{repo}}">GitHub</a>{{others}}</nav>
</div></header>
<div id="top"></div>"""
FOOT = """<footer><div class="wrap">
<p>[[BrickGate, a network firewall for Debian. MIT license.]] <a href="{{repo}}">[[Code]]</a> <a href="{{repo}}/releases">[[All versions]]</a> <a href="{{repo}}/issues">[[Problems and questions]]</a></p>
<p>[[Independent project, not affiliated with or endorsed by Sophos or the Debian project. All trademarks belong to their respective owners.]]</p>
</div></footer>
</body>
</html>"""


def release(path):
    r = json.loads(pathlib.Path(path).read_text())
    deb = next(a for a in r["assets"] if a["name"] == "brickgate_amd64.deb")  # not the engine of the intrusion prevention
    # an image is made apart and later: until then the page leads to the release
    iso = next((a for a in r["assets"] if a["name"].endswith(".iso")), None)
    size = lambda a: f"{a['size'] / 2**20:.0f} MB"
    digest = lambda a: (a.get("digest") or "").removeprefix("sha256:")
    notes = f"{REPO}/releases/tag/{r['tagName']}"
    return {"version": r["tagName"].removeprefix("v"), "notes_url": notes, "deb_url": f"{REPO}/releases/latest/download/{deb['name']}",
            "deb_size": size(deb), "deb_sum": digest(deb), "iso_url": iso["url"] if iso else notes, "iso_size": size(iso) if iso else "", "iso_sum": digest(iso) if iso else ""}


def main(source, out):
    values, out = release(source), pathlib.Path(out)
    # a new style has a new address, so that no browser shows a new page with the old one
    values["mark"] = hashlib.sha256(b"".join((HERE / f).read_bytes() for f in ("style.css", "site.js"))).hexdigest()[:8]
    words, used = {d: json.loads((HERE / f"{d[:-1]}.json").read_text()) for d, _, _ in LANGS if d}, set()
    if out.exists():
        shutil.rmtree(out)
    for d in ("img", "fonts"):
        (out / d).mkdir(parents=True)
    for page, (title, about) in TITLES.items():
        body = (HERE / f"{page}.html").read_text().replace("{{head}}", HEAD % (title, about, title, about)).replace("{{foot}}", FOOT)
        tail = "guide/" if page == "guide" else ""
        for d, lang, _ in LANGS:
            here = d + tail
            root = "../" * here.count("/")
            v = values | {"lang": lang, "root": root, "site": SITE, "repo": REPO, "self": SITE + here, "home": root + d or "./", "guide": f"{root}{d}guide/",
                          "alternates": "\n".join(f'<link rel="alternate" hreflang="{c}" href="{SITE}{o}{tail}">' for o, c, _ in (*LANGS, ("", "x-default", ""))),
                          "others": "".join(f'<a href="{root + o + tail or "./"}" hreflang="{c}" lang="{c}">{name}</a>' for o, c, name in LANGS if o != d)}

            def text(m):
                s = m[1]
                used.add(s)
                if d:
                    s = words[d][s]
                return re.sub(r"\{(version|iso_size|deb_size|home)\}", lambda k: v[k[1]], s)

            html = re.sub(r"\{\{(\w+)\}\}", lambda m: v[m[1]], re.sub(r"\[\[(.+?)\]\]", text, body))
            (out / here).mkdir(parents=True, exist_ok=True)
            (out / here / "index.html").write_text(html)
    for d, w in words.items():
        if extra := set(w) - used:
            sys.exit(f"{d} translations that no page uses: {extra}")
    for f in ("style.css", "site.js"):
        shutil.copy(HERE / f, out)
    shutil.copy(HERE.parent / "frontend/public/favicon.svg", out)
    for f in (HERE / "fonts").iterdir():
        shutil.copy(f, out / "fonts")
    for f in ("dashboard", "rules", "live-log", "nat", "setup", "updates"):
        shutil.copy(HERE.parent / f"docs/screenshots/{f}.png", out / "img")
    for f in ("network", "vpn"):
        shutil.copy(HERE.parent / f"docs/diagrams/{f}.png", out / "img")
    (out / "robots.txt").write_text(f"User-agent: *\nAllow: /\nSitemap: {SITE}sitemap.txt\n")
    (out / "sitemap.txt").write_text("".join(f"{SITE}{p}\n" for d, _, _ in LANGS for p in (d, d + "guide/")))


main(*sys.argv[1:])
