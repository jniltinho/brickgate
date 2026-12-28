# Proposal


## Why

Who knows the password of an administrator owns the firewall. UTM 9 has one-time passwords for WebAdmin, the user portal
and the VPN, and OPNsense has them too. Here there is only the password, and the networks that may reach the console.

## What Changes

- Every account can turn on a second factor: a code of six digits from an application of the telephone (TOTP).
- An administrator can demand it from all administrators and auditors. Who has none sets it up at the next sign-in.
- Ten recovery codes, each good for one time, shown once.
- An administrator can remove the second factor of somebody else; `go-astaro password` removes it at the machine.
- After the console, the same for the remote access with OpenVPN: the code is asked by the client when it connects.
- Depends on `add-firewall-platform`.
- Out of scope: codes by mail or SMS, hardware keys (WebAuthn needs a name with a trusted certificate, which many of these
  consoles do not have), and outside directories.

## Capabilities

### New Capabilities

- `second-factor`: one-time codes at the sign-in.

### Modified Capabilities

None.

## Impact

- The sign-in becomes two steps. Sessions, limits of attempts and the access log follow.
- The clock of the firewall becomes necessary for signing in: the recovery codes work without it.
- The secrets are in the database and in complete backups.
