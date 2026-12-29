# Tasks


## 1. Agent

- [x] 1.1 Add the kind `uplinks` with its validation: each interface once, a warning for one without a gateway, addresses of the right family; tests cover each refusal
- [x] 1.2 Render the metrics; tests compare the files of one, two and three uplinks, and nothing changes without the kind
- [x] 1.3 Add probes and decision as a function of time and answers; tests cover loss, one address of two, return, flapping and every uplink failed
- [x] 1.4 Move the route and forget the translated connections; a namespace test with two providers cuts each one with the cable in, for IPv4 and IPv6

## 2. Console

- [x] 2.1 Add routes, state and list of switches, with their description; tests cover each role
- [x] 2.2 Add the page and the card of the dashboard, in both languages; browser tests cover order, state and warning
- [x] 2.3 Write the guide, with what tunnels and published servers do after a switch
