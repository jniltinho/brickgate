# O registro do firewall em outro servidor

[English](../remote-log.md) | **Português**

O firewall pode enviar cada entrada do seu registro para um servidor de registros (syslog). Vem desligado até você ligar.
Com isto ligado, quem fala com quem sai do firewall: o servidor que recebe precisa do mesmo cuidado que o firewall.

Só o registro do firewall é enviado. As mudanças da configuração, os acessos ao console e os eventos da prevenção de intrusão não são.

## Ligar

1. Abra *Registros e relatórios › Registro remoto*. Escreva o servidor de registros, o protocolo e a porta. TLS costuma usar a porta 6514, e TCP e UDP a porta 514.
2. Com TLS, cole em *Autoridade* o certificado da autoridade que assinou o do servidor de registros. Deixe vazio quando foi uma
   autoridade pública. O certificado precisa valer para o nome ou o endereço que você escreveu.
3. Ligue *Enviar o registro do firewall* e clique em *Aplicar*.
4. Clique em *Enviar mensagem de teste*, e procure por ela no servidor de registros. Quando falha, a página mostra o motivo.

![A página, com um servidor de registros acessado por TLS](../screenshots/pt-BR/remote-log.png)

Com TCP e UDP as mensagens vão sem proteção: use-os só em uma rede sua. Com UDP ninguém percebe uma mensagem perdida.

Quais regras escrevem no registro se escolhe em cada regra, com *Registrar as conexões no log*.

## Desligar

Desligue *Enviar o registro do firewall* e clique em *Aplicar*. Quando você ligar de novo, só é enviado o que for registrado a partir daí.

## Quando o servidor está fora do ar

![A página enquanto o servidor não responde](../screenshots/pt-BR/remote-log-waits.png)

As entradas esperam no registro do próprio firewall, e são enviadas em ordem quando o servidor volta a responder, também depois de
reiniciar o firewall. O registro mantém os seus limites de dias e de tamanho: o que ele remove antes do envio se perde.

O que foi enviado nos últimos segundos antes de uma conexão cair é enviado de novo. Assim, uma entrada pode chegar duas vezes, mas não se perde
por causa da queda. Depois de um minuto sem o servidor, o painel avisa, e as [mensagens por e-mail](../notifications.md) também.

## Como é uma mensagem

Uma mensagem syslog da RFC 5424, da facility `local0`, em UTC:

```
<132>1 2026-12-29T15:04:05.123Z fw.example brickgate - firewall - action=drop rule="Block guests" rule_id=r7 in=lan0 out=wan0 protocol=TCP source=10.0.0.5 source_port=40000 target=198.51.100.80 target_port=443 length=60
```

| Campo | O que é |
|---|---|
| `action` | `allow` (permitido), `drop` (bloqueado), `reject` (recusado), ou o que mais o registro mostrar |
| `rule`, `rule_id` | A regra pelo nome atual, e o identificador dela. `default` é o que nenhuma regra permitiu |
| `in`, `out` | As interfaces |
| `protocol`, `source`, `source_port`, `target`, `target_port`, `length` | O pacote |
| `suppressed` | Quantas entradas ficaram de fora, porque eram muitas de uma vez |

Um campo sem valor não aparece. A severidade é *warning* para o que foi bloqueado, *informational* para o que foi permitido e
*notice* para o resto. A mensagem de teste tem o identificador `test` em vez de `firewall`.

Por TLS cada mensagem vem depois do seu tamanho (RFC 5425), por TCP cada uma termina com uma quebra de linha, e por UDP cada uma é um datagrama.

## Um rsyslog que recebe por TLS

No Debian, com os pacotes `rsyslog` e `rsyslog-gnutls`, em `/etc/rsyslog.d/brickgate.conf`. O certificado é para o nome
que você escreve no console, e `ca.pem` é o que você cola em *Autoridade*:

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

`anon` quer dizer que o servidor não pede um certificado ao firewall: deixe só o endereço do firewall chegar a essa porta.

## Graylog

Crie uma entrada *Syslog TCP*, e um pipeline com esta regra. O prefixo separa o `source` de um pacote do `source` do
Graylog, que é o nome do firewall:

```
rule "brickgate"
when
  to_string($message.application_name) == "brickgate"
then
  set_fields(fields: key_value(value: to_string($message.message), trim_value_chars: "\""), prefix: "fw_");
end
```
