# Proposal

## Why

UTM 9 has a RESTful API with tokens, so that a script or another system reads and changes the firewall. go-astaro has the API
already: the console uses nothing else, and `/api/openapi.yaml` describes it. But only a browser with a session gets in. A
script would have to keep the password of an administrator, which opens everything and never ends.

## What Changes

- An administrator makes **API tokens** in *Management › API*: a name, the account it acts for, *read* or *change*, the networks it may
  come from and the day it ends. The token is shown once.
- Every request with `Authorization: Bearer …` is judged as one of that account, never with more than the token has.
- What would let a token make itself permanent or take secrets away is refused to every token: accounts, tokens, certificates, keys and
  client files, passwords, backups, restore, import and packet capture.
- The page lists the tokens with their last use, turns them off and deletes them, and links the description of the API.
- The changelog names the token that made a change.
- `docs/api.md` with examples for `curl`.
- Out of scope: the names, addresses and formats of the API of UTM 9, so scripts written for it need changes; a page to try requests; webhooks; limits of
  requests for each token.

## Capabilities

### New Capabilities

- `api-tokens`: access to the API of the console by programs, with tokens.

### Modified Capabilities

None: the routes stay as they are.

## Impact

- `internal/store` (one table, two databases), `internal/service`, `guard` in `internal/server/api.go`, the OpenAPI document, one page and
  one dialog in the console, both languages.
- The agent and the ruleset do not change: the port is that of the console, open only to its networks.
