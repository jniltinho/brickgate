# Proposal


## Why

The dashboard warns, but only who looks at it. UTM 9 sends notifications by mail for some hundred events. A firewall that
lost its link at night, has a full disk or saw thousands of refused sign-ins should say so by itself.

## What Changes

- New page *Management › Notifications*: mail server, sender, recipients, and which of a short list of events are sent.
- A test message, with the answer of the mail server when it fails.
- Each event says when it begins and when it is over, once. Many at the same time come in one message.
- Messages wait on the machine while the mail server does not answer.
- Depends on `add-firewall-platform`.
- Out of scope: SNMP, messengers, reports with charts, and a mail server on the firewall.

## Capabilities

### New Capabilities

- `mail-alerts`: tells administrators by mail what needs them.

### Modified Capabilities

None.

## Impact

- A password of a mail account becomes part of the configuration, and of the encrypted backup.
- Messages leave the firewall with its name and with what happened, never with addresses of the network's users.
