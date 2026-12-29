# Tasks

## 1. Agent

- [x] 1.1 Read the packages with a newer version, those held back and what still runs an old version; tests with the recorded output of apt
- [x] 1.2 Check and install in a unit of its own, with progress and output; tests cover refused names, one at a time, a waiting change, an interrupted one and a restart of the agent
- [x] 1.3 Look for updates once a day when Debian does not

## 2. Console

- [x] 2.1 Add the routes, their description and the access log; tests cover each role
- [x] 2.2 Add the warnings of the dashboard, the urgent ones in red and first
- [x] 2.3 Add the page, in both languages; browser tests cover choosing, progress, output and the end

## 3. Lab

- [x] 3.1 Install real security updates of Debian in a virtual machine through the agent: one, all with a restart of the agent meanwhile, and one that is killed and then finished
- [x] 3.2 Describe it in `docs/installation.md`
