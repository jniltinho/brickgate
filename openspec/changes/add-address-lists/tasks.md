# Tasks


## 1. Agent

- [ ] 1.1 Add the kind `address_list` and its sets; tests compare the ruleset, and a namespace test changes a list under traffic
- [ ] 1.2 Keep the last good content and load it at boot; tests cover damaged, missing and too large
- [ ] 1.3 Refuse the protected networks; tests cover the console, addresses given by DHCP, and both families

## 2. Console

- [ ] 2.1 Fetch and parse with the limits; tests cover redirect, private address, error page, half of the lines, and a fuzz test of the parser
- [ ] 2.2 Add the routes, their description and the changelog of each fetch that changed something
- [ ] 2.3 Add form, state and *Fetch now*, in both languages; browser tests cover each state
- [ ] 2.4 Measure 200,000 networks: time to load, memory and packets per second, and write it in the guide

## 3. Countries

- [ ] 3.1 Choose a source whose licence allows the use, write the reasons in the design, and add the countries as definitions
