# Design


## Decisions

### 1. TOTP of RFC 6238, in the standard library

HMAC-SHA-1, six digits, 30 seconds, one step to each side: what every application understands. Some forty lines with
`crypto/hmac`, checked with the vectors of the RFC; no dependency. The last accepted step is stored with the account, so a
code works once.

### 2. One request, asked again

A right password without the code is answered with 401 and `need: code`, and nothing else. The page asks for the code and sends
all three together: the server keeps nothing between the two steps. This question is no failure for the limit of attempts, and
tells only who knows the password. A wrong code is one, in the same count as wrong passwords: otherwise six digits could be tried out.

### 3. Secrets

The secret has to be readable to be compared. It is in the database as it is, as the key of the console's certificate already is
there and in the backups: encrypting only this one with a key beside the database would promise more than it does. Who takes the
database still needs the password, of which there is only a hash. Recovery codes are kept as hashes too. None is in a log,
the changelog or an answer; a backup has them, as it has the accounts.

### 4. QR code

Drawn in the browser by a small library (`uqr`, no dependencies), never by a service of the Internet: the picture is the secret.

### 5. OpenVPN

The password arrives as `SCRV1`, with the code in its own field (`static-challenge` in the client file). The agent asks
the console process, as today. `auth-gen-token` makes the renewals independent of the code. Client files have to be
delivered again to who turns it on.

## Risks / Trade-offs

- [Wrong clock: nobody signs in] → recovery codes, the command at the machine, and the warning about time servers.
- [Demanded by mistake] → who demands it must have it, so one account always can go back.
- [Tokens of the API] → they have no telephone: a token goes on, but none may decide about the second factor.
- [Demanded, and somebody has the password of an account without one] → they could set it up first. The list of users shows who has none.
