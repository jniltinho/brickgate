# Proposal

## Why

The console has the pages, but whoever comes from UTM 9 still misses how it works: the form beside the list, everything
about an object unfolded in place, and the menu names. The finish must also be that of a mature product, on every page
and in every theme.

## What Changes

- Lists show each object with its details in place: content, comment, where it is used and what it uses, and who changed
  it last.
- The form opens beside the list, which stays in use for search and drag.
- Lists get sorting, pages with a chosen size, and what can be done with several objects at once.
- Menu entries and tabs in the order and with the names of UTM for what exists here. What does not exist is not shown.
- One set of components (spacing, states, empty lists, loading, focus, motion) used by every page, checked by
  screenshots in all themes at the three resolutions.
- Order: after the pages of `add-firewall-platform` exist. No protection or format of data changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-console`: adds requirements for details, forms beside the list, the work on lists and the visual finish.

## Impact

- Frontend; one new field in the answer of `/api/config` (last change of each object) and in `openapi.yaml`.
