#!/bin/sh
# Once in the life of the project, by its owner: makes the key that signs the repository of the site. The public part goes
# in the package, the private one to the secrets of GitHub, and a copy to the file of the first argument: keep it off line.
set -eu
umask 077
cd "$(dirname "$0")"
copy=${1:-$HOME/brickgate-apt-key.asc}
[ ! -e brickgate.asc ] && [ ! -e "$copy" ] || { echo "there is a key already: brickgate.asc or $copy" >&2; exit 1; }
GNUPGHOME=$(mktemp -d)
export GNUPGHOME
trap 'gpgconf --kill all; rm -rf "$GNUPGHOME"' EXIT
gpg --batch --quiet --passphrase '' --quick-gen-key 'BrickGate packages' ed25519 sign never
gpg --batch --armor --export-secret-keys >"$copy"
[ "${LOCAL:-}" ] || gh secret set APT_KEY --repo jniltinho/brickgate <"$copy"
gpg --armor --export >brickgate.asc
chmod 644 brickgate.asc
echo "Done. The private key is in the secrets of GitHub and in $copy: move that file to a safe place."
