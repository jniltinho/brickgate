# API

The console uses nothing but this API, so a program can do what the pages do. The description of every address is
`/api/openapi.yaml`: download it in *Management › Console settings › API*.

It is not the API of UTM 9: names, addresses and formats are others, and a script written for it has to be changed.

## A token for each program

In *Management › Console settings › API* make a token: the account it acts for, whether it only reads, from which addresses it is
used, and its last day. It is shown once. Turn it off there when it is not needed; the list has its last use.

A program may do at most what its token and its account may. **No token** gets to users, tokens, keys, client files, passwords, the shell access,
certificates (that of an IPsec tunnel too), backups, restore, import and packet capture: that takes a person who signs in. A token that changes may still open
the firewall, so keep it as you keep a password.

It confirms or undoes only its own changes. Every change is in the changelog with the names of the account and the token. Refusals are in the access log.

## Examples

They need `curl`, `jq` and `openssl`. The token stays in a file that only you read, and never in a command, which other users
of the computer could see:

```bash
export FW=https://192.0.2.1:4444
umask 077
read -rsp "Token: " token
printf 'header = "Authorization: Bearer %s"\n' "$token" > ~/.brickgate
```

With the certificate that the firewall made by itself, `curl` has to know it. Compare the fingerprint with the one on the screen of
the firewall; from then on only the key of that certificate is accepted. With a certificate that your computer trusts leave this out.

```bash
openssl s_client -connect "${FW#https://}" < /dev/null 2> /dev/null | openssl x509 > firewall.pem
openssl x509 -in firewall.pem -noout -fingerprint -sha256
pin=$(openssl x509 -in firewall.pem -noout -pubkey | openssl pkey -pubin -outform der | openssl dgst -sha256 -binary | base64)
printf 'insecure\npinnedpubkey = "sha256//%s"\n' "$pin" >> ~/.brickgate
```

### Read

```bash
curl -sS -K ~/.brickgate $FW/api/config | jq -r '.objects[] | [.kind, .name] | @tsv'
```

### Make a host

```bash
curl -sS -K ~/.brickgate $FW/api/objects \
  --json '{"kind": "host", "name": "Printer", "data": {"ipv4": "10.0.0.50"}}'
```

### Change something

Read the object, change it, and send it back whole. Its `version` goes with it: if somebody else changed it meanwhile the
answer is 409, and nothing is lost.

```bash
curl -sS -K ~/.brickgate $FW/api/config \
  | jq '.objects[] | select(.kind == "host" and .name == "Printer") | .data.ipv4 = "10.0.0.51"' > printer.json
curl -sS -K ~/.brickgate -X PUT --json @printer.json $FW/api/objects/$(jq -r .id printer.json)
```

### A change that waits

What could cut you off, such as a change of an interface, comes back with `"state": "pending"` and is undone after a minute
unless it is confirmed. The confirmation has to come over a new connection, which each `curl` makes: it proves that you still get in.

```bash
curl -sS -K ~/.brickgate $FW/api/config \
  | jq '[.objects[] | select(.kind == "interface")][0] | .data.mtu = 1400' > card.json
curl -sS -K ~/.brickgate -X PUT --json @card.json $FW/api/objects/$(jq -r .id card.json) > answer.json
if [ "$(jq -r .revision.state answer.json)" = pending ]; then
  curl -sS -K ~/.brickgate -X POST $FW/api/revisions/$(jq .revision.number answer.json)/confirm
fi
```

### Delete

```bash
curl -sS -K ~/.brickgate -X DELETE \
  "$FW/api/objects/$(jq -r .id printer.json)?version=$(curl -sS -K ~/.brickgate $FW/api/config \
  | jq '.objects[] | select(.name == "Printer") | .version')"
```

## Prometheus

`/api/metrics` has the state of the firewall for Prometheus: [Metrics for Prometheus](prometheus.md).

## Answers

| Code | What it means |
|---|---|
| 401 | the token is wrong, off, past its last day, or used from another address; the access log says which |
| 403 | the token may not do this |
| 409 | somebody else changed it, or another change waits for its confirmation |
| 422 | the configuration is not valid; `issues` has the field and the reason |
| 428 | after this change you would not reach the console any more; `?leave=true` does it anyway |
| 429 | too many wrong tokens from this address: wait ten minutes. A right one still gets in |
