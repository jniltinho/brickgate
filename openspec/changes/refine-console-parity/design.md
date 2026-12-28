# Design

## Context

Extends the console of `add-firewall-platform`. The public manual and use of the product show how UTM works; code, icons,
images and texts are our own, and no screenshot of a real firewall enters the repository.

## Goals / Non-Goals

**Goals:** who knows UTM finds things without help; the same component looks and behaves the same everywhere.

**Non-Goals:** a pixel copy of UTM; mobile; showing features that do not exist.

## Decisions

- **Form beside the list.** A panel at the left, the width of a dialog, with the list at its right, narrower and alive.
  The panel is not modal: search, pages and drag keep working. Confirmations and what interrupts stay dialogs. One
  component serves both, so that validation and drag exist once.
- **Details in place.** The row grows, instead of a dialog with the uses. A use is shown by its place in the menu
  ("Network protection → Firewall → Rules") and is a link that opens the list with that object found.
- **Last change.** Each object already has the revision that changed it last; the server adds its time, author and
  source. No new table.
- **State of the list in the address.** Search, type, order and page are in the query, so that Back and a copied
  address work. Values typed in forms never are.
- **Advanced fields.** Sections that fold, closed unless one of their fields has a value or an error.
- **Motion.** Under 200 ms, only for what answers an action, off with `prefers-reduced-motion`.
- **Proof.** A page with every component in every state, only in development, photographed in all themes at the three
  resolutions. Differences are read by a person; no tool compares pixels.

## Risks / Trade-offs

- [Three columns do not fit Full HD] → under 1700 pixels of width the panel covers the menu, not the list.
- [Each page is refined alone and they drift apart] → components first, then pages; a page has no colours or measures of
  its own.
