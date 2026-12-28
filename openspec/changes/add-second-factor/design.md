# Design


## Decisions

### 1. TOTP of RFC 6238, in the standard library

HMAC-SHA-1, six digits, 30 seconds, one step to each side: what every application understands. Some forty lines with
`crypto/hmac`, checked with the vectors of the RFC; no dependency. The last accepted step is stored with the account, so a
code works once.

### 2. A session in two steps

After the password the server gives a short ticket, bound to the account and good for two minutes and nothing but the
code. The limit of attempts counts by account and by address for both steps together; otherwise six digits could be
tried out.

### 3. Secrets

The secret has to be readable to be compared, so it is encrypted with a key in the directory of the server: a stolen copy
of the database is not enough. Recovery codes are kept as hashes. None is in a log, the changelog or a console backup; a
complete backup has them, as it has the keys of the VPN.

### 4. QR code

Drawn in the browser by a small library of its own, never by a service of the Internet: the picture is the secret.

### 5. OpenVPN

The password arrives as `SCRV1`, with the code in its own field (`static-challenge` in the client file). The agent asks
the console process, as today. `auth-gen-token` makes the renewals independent of the code. Client files have to be
delivered again to who turns it on.

## Risks / Trade-offs

- [Wrong clock: nobody signs in] → recovery codes, the command at the machine, and the warning about time servers.
- [Demanded by mistake] → who demands it must have it, so one account always can go back.
