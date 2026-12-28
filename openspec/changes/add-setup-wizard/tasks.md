# Tasks

## 1. One setup behind both

- [x] 1.1 Move the checks of the answers and the configuration that they make from `cmd` to `internal/service`, with DHCP and DNS of the internal network; the text setup asks for them too, and its tests stay green
- [x] 1.2 Test: the same answers in text and as JSON make the same configuration, also over a provisional one that differs from it
- [x] 1.3 Stage of the setup in the database (bootstrap, final), read by `unfinished`; tests of a restart in each

## 2. Way in

- [x] 2.1 Screen: choice of browser or text, internal card and address, provisional configuration with an address server only when no other answers
- [x] 2.2 Setup code: made by the root command, stored as a hash, used once, limiter, one hour, a new one from the screen; tests of each end of it, and of two at the same time
- [x] 2.3 Setup mode of the server: `/api/setup/session`, `/check`, `/apply`, `/confirm`, in the OpenAPI document; tests that nothing else answers and that they are gone afterwards
- [x] 2.4 Confirmation: comparison of the networks by the agent, administrator and end of the stage in one transaction, completed at the next start; test with the web server killed between both

## 3. Wizard

- [x] 3.1 Frame: steps, back and next, focus, movement, answers kept in the page; both languages
- [x] 3.2 Drawing of the network that follows the answers, in every theme
- [x] 3.3 The steps, with errors beside the fields, the password generator and the choice of theme and language
- [x] 3.4 Review, progress from the agent, confirmation, last page with its links
- [x] 3.5 Browser tests of each scenario of the specification, by keyboard, at 1366 pixels, Full HD and 4K

## 4. Proof on machines

- [ ] 4.1 Laboratory: a host by DHCP opens the wizard, sets everything up and reaches outside; an uplink that gets the internal network; another address server inside; nobody confirms; power cut before and after the confirmation; nothing answers from the other card
- [ ] 4.2 The test of the image makes one machine with the wizard and one in text
- [x] 4.3 Security review of the setup mode and of the code

## 5. Documentation

- [x] 5.1 `docs/iso.md` and `docs/installation.md`, with pictures made by `make screenshots`; correct decision 4 and the requirement "Closed until the setup" of `add-installer-iso`
