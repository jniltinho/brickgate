# Design


## Decisions

### 1. One interface, one device per key

`wg-ga0` belongs to BrickGate and is made by the agent. Every device has fixed addresses from the pool, as OpenVPN has
with its slots (`render.Slots`): that is how rules know the account. `AllowedIPs` of the server is just these addresses,
so a device cannot take the one of another.

### 2. Configured with `wg syncconf`

The configuration goes to `wg syncconf wg-ga0 /dev/stdin` by the standard input: no key is in an argument, in a file or
in the output. `wgctrl-go` was the other way. It brings four modules into the process that runs as root, has no release
and few changes, and makes no interface: addresses and state would still need `ip`. The agent already runs `ip`, `nft`
and `conntrack` with one function, and the tests in namespaces work without a second way in. `syncconf` leaves the
sessions of the devices that did not change alone.

`wg` repeats a wrong key in its message, so the agent looks at every key before. The only text that is read is `wg show
dump`, which is made for programs; its first line has the key of the server and is thrown away.

When any step fails the interface is taken away and tried again: a device that was removed must not stay in.

### 3. Keys

The console process makes the pair of a device, gives the private one in the answer with the file and forgets it. The
key of the server is made and kept by the agent, as the authority of the VPN is, and is in complete backups only.

### 4. The same profiles

Rules are rendered from accounts and profiles. The addresses of the devices join the sets of their account, and no new
kind of rule is needed.

### 5. MTU

1420, and the size of TCP segments limited as for the other tunnels: many links outside have less than 1500.

## Risks / Trade-offs

- [No password: who has the device is in] → said on the page; devices are listed, dated and removed one by one.
- [The clock goes back, and handshakes are refused] → warning about time servers, as for the VPN of today.
- [Networks that only let TCP 443 pass] → OpenVPN stays.
