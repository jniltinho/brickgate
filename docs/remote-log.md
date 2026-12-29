# The firewall log on another server

**English** | [Português](pt-BR/remote-log.md)

The firewall can send each entry of its log to a log server: *Logging & Reporting › Remote log*. It is off until you turn it on.
With it on, who talks to whom leaves the firewall: the server that gets it needs the same care as the firewall.

Only the firewall log is sent. The changes of the configuration, the sign-ins and the events of intrusion prevention are not.

## Turn it on

1. Open *Logging & Reporting › Remote log*. Type the log server, the protocol and the port. TLS usually has the port 6514, and TCP and UDP the port 514.
2. With TLS, paste the certificate of the authority that signed the one of the log server under *Authority*. Leave it empty
   when a public authority signed it. The certificate has to be valid for the name or the address that you typed.
3. Turn on *Send the firewall log* and press *Apply*.
4. Press *Send a test message*, and look for it on the log server. When it fails, the page shows why.

![The page, with a log server that is reached by TLS](screenshots/remote-log.png)

With TCP and UDP the messages go in clear: use them only on a network of your own. With UDP nobody notices a lost message.

Which rules write to the log is chosen in each rule, with *Log the connections*.

## Turn it off

Turn *Send the firewall log* off and press *Apply*. When you turn it on again, only what is logged from then on is sent.

## When the server is away

![The page while the server does not answer](screenshots/remote-log-waits.png)

The entries wait in the log of the firewall itself, and are sent in their order when the server answers again; also after a
restart of the firewall. The log keeps its limits of days and size: what it removes before it was sent is lost.

What was sent in the last seconds before a connection broke is sent again, so an entry may arrive twice, but does not get lost
because of the break. After a minute without the server the dashboard warns, and so do the [messages by mail](notifications.md).

## What a message looks like

A syslog message of RFC 5424, of the facility `local0`, in UTC:

```
<132>1 2026-12-29T15:04:05.123Z fw.example brickgate - firewall - action=drop rule="Block guests" rule_id=r7 in=lan0 out=wan0 protocol=TCP source=10.0.0.5 source_port=40000 target=198.51.100.80 target_port=443 length=60
```

| Field | What |
|---|---|
| `action` | `allow`, `drop`, `reject`, or what else the log shows |
| `rule`, `rule_id` | The rule by its name of now, and its identifier. `default` is what no rule allowed |
| `in`, `out` | The interfaces |
| `protocol`, `source`, `source_port`, `target`, `target_port`, `length` | The packet |
| `suppressed` | How many entries were left out, because there were too many at once |

A field without a value is left out. The severity is *warning* for what was blocked, *informational* for what was allowed and
*notice* for the rest. The test message has the message identifier `test` instead of `firewall`.

Over TLS each message comes after its length (RFC 5425), over TCP each ends with a new line, and over UDP each is one datagram.

## An rsyslog that receives by TLS

On Debian, with the packages `rsyslog` and `rsyslog-gnutls`, in `/etc/rsyslog.d/brickgate.conf`. The certificate is for the name
that you type in the console, and `ca.pem` is what you paste under *Authority*:

```
global(
  defaultNetstreamDriverCAFile="/etc/rsyslog-tls/ca.pem"
  defaultNetstreamDriverCertFile="/etc/rsyslog-tls/server.pem"
  defaultNetstreamDriverKeyFile="/etc/rsyslog-tls/server.key"
)
module(load="imtcp" StreamDriver.Name="gtls" StreamDriver.Mode="1" StreamDriver.AuthMode="anon")
ruleset(name="brickgate") {
  action(type="omfile" file="/var/log/brickgate.log")
}
input(type="imtcp" port="6514" ruleset="brickgate")
```

`anon` means that the server does not ask the firewall for a certificate: let only the address of the firewall reach that port.

## Graylog

Make an input *Syslog TCP*, and a pipeline with this rule. The prefix keeps the `source` of a packet apart from the `source` of
Graylog, which is the name of the firewall:

```
rule "brickgate"
when
  to_string($message.application_name) == "brickgate"
then
  set_fields(fields: key_value(value: to_string($message.message), trim_value_chars: "\""), prefix: "fw_");
end
```
