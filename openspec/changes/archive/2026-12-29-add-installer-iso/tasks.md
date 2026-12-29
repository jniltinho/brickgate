# Tasks

## 1. Image

- [x] 1.1 Add `packaging/iso/` (package list, answers, late script) and `make iso`, in a container without privileges, with `simple-cdd` 0.6.10 by its checksum and the date of the mirror in the repository; the build fails when a package is missing
- [x] 1.2 Write the checksum and the list of packages beside the image; a test builds twice and compares the lists
- [x] 1.5 Add a workflow that makes the image of a tag and attaches it to its release, by hand only; the workflow of the release makes only the package
- [x] 1.3 Configure the sources of Debian and its security archive in the installed machine; check them after an installation without a network
- [x] 1.4 Check that nothing in the image is a shared secret: host keys, machine identity, certificates and passwords of two installed machines

## 2. Setup

- [x] 2.1 List every card with MAC address, speed and cable, configured or not; tests cover none, one and several
- [x] 2.2 Add the external card (DHCP, fixed, none) and name servers to the questions, options and answers file; tests cover each refused combination and the setup of today unchanged
- [x] 2.3 Add the choice of basic rules, in the summary and in the change; tests compare the rules of the three choices, with IPv4 and IPv6
- [x] 2.4 Test with packets in the lab: allowed, refused, translated, and closed from outside, for each choice

## 3. First start

- [x] 3.1 Add the setup to the login of the first terminal and of a serial one, in the image only; tests cover interrupted, not confirmed, power cut and done
- [x] 3.2 Keep the machine closed until the confirmation: no address, no SSH, no port; scan it from both cards
- [x] 3.3 Show the address of the console and its certificate fingerprint above the login; a test changes the address

## 4. Whole installation

- [x] 4.1 Test the image in VirtualBox with BIOS and UEFI, answering at the serial terminal: install, set up, open the console, send packets, restart; no service failed
- [x] 4.2 Test a disk with data that nobody confirmed, a disk that is too small, and a machine without a known card
- [x] 4.3 Test with Secure Boot on; write the result in the documentation
- [x] 4.4 Write `docs/iso.md`: building, writing to a stick, installing, restoring a backup on the new machine, and what has to be decided before publishing

## 5. Engine of the intrusion prevention

- [x] 5.1 Install `brickgate-snort` from the image, the same file as in the repository of apt, and leave it off; the test of the image looks at it with BIOS, UEFI and Secure Boot
