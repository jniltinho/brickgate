# Proposal

## Why

Who does not know the project has nowhere to see it, and who runs it has to look for new versions and install them by hand.

## What Changes

- A public site, in English, Portuguese and Spanish, with what the firewall does, its pictures, and the last package and image.
- The site is also a signed repository of apt with the last package. The package brings its address and its key.
- *Management › System updates* and the dashboard tell when BrickGate has a new version, and install it from there.
- The project takes the name BrickGate and the MIT license.
- Out of scope: installing a new version by itself, test versions, going back to an older one from the console.

## Capabilities

### New Capabilities

- `public-site`: what the site shows and serves.
- `product-updates`: a new version of the firewall, from the site to the console.

### Modified Capabilities

None.

## Impact

- New `site/`, `packaging/apt/` and a workflow; the package has a source of apt more.
- The firewall asks the site once a day whether there is a new version.
