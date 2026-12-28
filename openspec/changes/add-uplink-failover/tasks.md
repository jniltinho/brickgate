# Tasks


## 1. Agent

- [ ] 1.1 Add the kind `uplinks` with its validation: only interfaces with a gateway, each once, addresses of the right family; tests cover each refusal
- [ ] 1.2 Render the metrics; tests compare the files of one, two and three uplinks, and nothing changes without the kind
- [ ] 1.3 Add probes and decision as a function of time and answers; tests cover loss, one address of two, return, flapping and every uplink failed
- [ ] 1.4 Move the route and forget the translated connections; a namespace test with two providers cuts each one with the cable in, for IPv4 and IPv6

## 2. Console

- [ ] 2.1 Add routes, state and list of switches, with their description; tests cover each role
- [ ] 2.2 Add the page and the card of the dashboard, in both languages; browser tests cover order, state and warning
- [ ] 2.3 Write the guide, with what tunnels and published servers do after a switch
