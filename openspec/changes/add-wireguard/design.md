# Design


## Decisions

### 1. One interface, one device per key

`wg0` belongs to go-astaro and is made by the agent. Every device has fixed addresses from the pool, as OpenVPN has with its
slots (`render.Slots`): that is how rules know the account. `AllowedIPs` of the server is just these addresses, so a
device cannot take the one of another.

### 2. Configured over netlink

`wgctrl-go`, of the authors of WireGuard, in place of `wg`: no key in an argument and no text to parse. Its last changes
are looked at before it is added; `wg syncconf` with a file in `/run` is the way out.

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
