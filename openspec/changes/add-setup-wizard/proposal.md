# Proposal

## Why

A machine installed from the image asks its first setup in text, at its own screen. It works, but it is the first thing
that anybody sees of go-astaro, and it is the part that looks least like a product: long answers typed at a console, no way
back to an earlier question, and no picture of the network that is being made. Astaro / UTM 9 opens a wizard in the
browser. Ours can do the same without its weakness, which is that whoever connects first owns the firewall.

## What Changes

- At the first start the screen asks only what cannot be asked over the network: which card is internal and its
  address, with a proposal that Enter accepts. It then shows the address to open, the fingerprint of the certificate and a
  **setup code** that is used once.
- The browser opens a **setup wizard**: the code first, and then one question at a time, with a drawing of the network that
  fills as the answers come. Steps: welcome (language, theme), administrator, Internet, internal network, what it may do
  outside, review, and the result, with links to restore a backup or import one of a UTM 9.
- The internal network step offers DHCP and DNS for the internal machines, on by default unless another address server answers there.
- Nothing changes before the review is accepted. It is then one change, undone by itself unless the browser confirms it.
- The text setup stays, complete, for who prefers it or has no other computer: it is the other choice at the screen, and it is
  what `go-astaro setup` does on a Debian of one's own.
- Out of scope: the wizard on machines not installed from the image; choosing the disk or the language of Debian, which the installer
  asks; VPN, VLANs and more cards, which the last page links to; setup over the external card; IPv6 inside; changing the internal address or restoring a backup inside the wizard, which the console does afterwards.

## Capabilities

### New Capabilities

- `setup-wizard`: the first setup of a new machine in the browser, opened with a code from its screen.

### Modified Capabilities

None: `installer-image` is not archived yet. Where this change differs from it (the browser may take part before the setup is
complete), its text is corrected in the same commit as the implementation.

## Impact

- `cmd/setup.go`: the choice at the screen, and the code. The web server: a setup mode with its own few routes, which
  exists only while there is no administrator and a code. The agent: before the confirmation it compares the network of the uplink with the internal one.
- Console: one page outside the usual frame, in both languages, with the themes.
- OpenAPI document, `docs/iso.md`, `docs/installation.md`, and the test of the image.
- Depends on `add-installer-iso` and `add-network-services` (DHCP, DNS).
