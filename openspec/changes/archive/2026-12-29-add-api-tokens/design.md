# Design

## Context

Motivation: [proposal.md](proposal.md). `guard` ([internal/server/api.go](../../../../internal/server/api.go)) is the one place where a request
is judged: origin, session, role. Sessions are random values in a cookie, stored as a hash. Every change goes through `internal/service`, with versions,
the changelog, and the trial that is undone when nobody confirms.

## Goals / Non-Goals

**Goals:** a program works with its own secret, which can be taken away alone; a stolen one does limited harm; no second API.

**Non-Goals:** compatibility with UTM 9; OAuth; users of the VPN with tokens.

## Decisions

### 1. The same routes, another way in

`guard` accepts the header in place of the cookie, and everything after it is as it was. A request with the header never looks at the cookie and does
not need `X-Requested-With`, because a page of another site cannot send the header. *Alternative:* Basic with the user `token`, as in UTM: it would invite
browsers to keep it.

### 2. A token is less than its account

It has the lower of its own right (*read*, *change*) and the role that the account has at that moment. An account that is off or deleted takes its
tokens with it. The routes that no token may use are a mark in the table of routes, and a new route has to say which it is: a test fails for one that does not.

### 3. The secret

`ga_` and 32 random bytes in base 32. The prefix lets scanners of leaked secrets find it. Only the SHA-256 is stored: with that many random
bits a slow hash adds nothing. It is compared through the index of the hash, shown once in the answer that makes it, and never written to a log
or the changelog. Tokens are not in backups: a restored firewall gets new ones.

### 4. Where from and until when

Networks are optional and come after those of the console, which the ruleset enforces. The end is a day, offered in one year; *without end* has to
be chosen. Wrong tokens go through the limiter of sign-in, by address. A token of another network is answered as a wrong one, and the log says why.

### 5. Changes that wait for a confirmation

A risky change waits for 60 seconds as from the browser. The program confirms with `POST /api/revisions/N/confirm` over a new connection, which
proves that it still gets in. `docs/api.md` shows it with `curl`. Nothing is confirmed by itself.

### 6. The page

*Management › API*: the list (name, account, right, networks, ends, last use, on), the dialog as the others, and the secret once with *Copy*, as
the client file of the VPN is given. The last use is written at most once a minute.

## Risks / Trade-offs

- [A token with *change* leaks] → it can open rules, which is what it is for; networks, the end, and the changelog with its name limit it.
- [Restore from outside is wanted for automation] → refused now; the complete backup has the keys of the VPN, and one permission for it can come later.

## Migration Plan

One new table. Without tokens nothing changes. Going back leaves an unused table.
