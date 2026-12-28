# Design

## Decisions

### 1. The site is a repository of apt

The console installs updates of Debian already. With the package in a repository, a new version is one more line of that list: no
code that downloads or installs, the same progress, and dependencies, checksums and signatures are the work of apt.
A download with a checksum beside it was refused: who changes one changes the other.

### 2. Signed with a key of its own

`InRelease` is signed; the public key is in the package and `Signed-By` limits it to this source. The private key is a secret of
the workflow that publishes the site, which only runs from `main`, and a copy stays with the owner.

### 3. Built from the releases

The workflow takes the package of the last release, writes the repository around it and publishes it with the pages. Nothing binary is in git.
The image is too large for the site and is linked at the release.

### 4. No framework

Two pages of HTML and one style, written by hand. The number of the version and the links are written when the site is built, so the page asks nobody else
for anything: no trackers, no fonts of others, and it works without scripts.

## Risks / Trade-offs

- [The console restarts during its own update] → apt runs in a unit of its own; the page waits, and loads itself again.
- [The site learns the address of each firewall that asks] → said in the documentation, with how to turn it off.
- [Pages may serve an old list and a new signature for some minutes after a release] → the check fails and the next one works.
