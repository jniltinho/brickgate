# Messages by mail

The firewall can tell by mail what its dashboard warns about: *Management › Notifications*. It is off until you turn it on.

## What is told

| Kind | When |
|---|---|
| Services and tunnels | A service that is on does not run, or a tunnel to another firewall is down |
| Interfaces and cables | A card has no cable or is missing, or an address from outside overlaps a network inside |
| Space on the disk | Less than 10 % is free |
| Certificates that end | That of the console, or a VPN client file, within 14 days |
| Restart of the machine | After each start |
| Changes that were undone | Nobody confirmed a risky change in time. When no browser is open, it is told about five minutes after the change |
| Refused sign-ins | So many that the firewall refuses more for ten minutes, at the console, by the API or at OpenVPN |

A problem is told once when it began, after it lasted for a minute, and once when it is over. One that comes and goes is told
at most four times in an hour; the messages say how often it happened. What happens at the same time comes in one message.

A message has the name of the firewall, the time and the page of the console. It never says who did what on the network.

## Set it up

1. Type the mail server, the port, the sender and the recipients, and press *Apply*. With STARTTLS the port is usually 587, and
   with TLS from the start 465. Many providers write "SSL" for both: on port 587 choose *STARTTLS*.
2. If the server asks for a user, type the password under *Account and delivery*, beside it, and press *Set the password*.
3. Press *Send a test message*. When it fails, the answer of the mail server is shown there.

The certificate of the mail server has to be valid for the name that you typed. *None* sends without protection, and then
without a password: use it only for a server of your own network.

### An account that asks for an application password

Many providers do not take the usual password from a program. For a Gmail account:

1. Turn on the two-step verification of the account, and make an *app password* in its security settings.
2. Mail server `smtp.gmail.com`, port `587`, *STARTTLS*. User and sender are the address of the account.
3. The password is the app password.

A provider that takes only OAuth, and no password, does not work here. Use another account, or a mail server of your own.

## The password

Nothing shows it again: not the console, the API, the changelog or a log. It is in the encrypted backup. It is sent only to the
server and for the user that it was typed for: when you change one of them, type the password again.

## When a message does not arrive

While the mail server does not answer, the messages wait on the firewall for up to a day, 200 at most, and are tried again after
one minute, later every 15 minutes. A message about a lost link arrives when the link is back, with the time of the failure. If
some had to be dropped, the next one tells how many.
