# Métricas para o Prometheus

[English](../prometheus.md) | **Português**

O [Prometheus](https://prometheus.io/) pode ler o estado do firewall: processador, memória, tráfego, pacotes bloqueados, serviços, túneis e links.
O Grafana mostra a partir dali, e o Prometheus avisa quando algo falha. Ele lê `/api/metrics`, que tem a última medição, de no máximo alguns segundos atrás.

Não há uma chave própria: está ligado quando há um token ligado para isso.

## Ligar

1. *Gerenciamento › Configurações do console › Acesso ao console*: o endereço do servidor do Prometheus precisa estar nas redes permitidas. Ponha só esse endereço, não a rede dele.
2. *Gerenciamento › Configurações do console › API › Novo token da API*: dê um nome, *Pode* **Ler**, e em *Somente de* o endereço do servidor do Prometheus. O token aparece uma única vez.

   ![O token do Prometheus, que só lê e vem de um único endereço](../screenshots/pt-BR/metrics-token.png)

3. No servidor do Prometheus, guarde o token em `/etc/prometheus/brickgate.token`. Ele também lê a configuração e o registro do firewall, então deixe só o Prometheus ler esse arquivo.
4. Guarde o certificado do firewall em `/etc/prometheus/brickgate.pem`. [Os exemplos da API](../api.md#examples), em inglês, o obtêm como `firewall.pem` e mostram como conferi-lo.
5. No `prometheus.yml`:

```yaml
scrape_configs:
  - job_name: brickgate
    scheme: https
    metrics_path: /api/metrics
    authorization:
      credentials_file: /etc/prometheus/brickgate.token
    tls_config:
      ca_file: /etc/prometheus/brickgate.pem # dispense quando o computador já confia no certificado
    static_configs:
      - targets: ["192.0.2.1:4444"]
```

O certificado precisa valer para o nome ou o endereço em `targets`. O que o próprio firewall criou muda quando é criado de novo: aí, guarde-o outra vez.

## Ver se funciona

No Prometheus, *Status › Target health* mostra o firewall como *UP*. No firewall, a lista de tokens tem o último uso:

![A lista de tokens, com a chave e o último uso](../screenshots/pt-BR/metrics-list.png)

| O Prometheus diz | Motivo |
|---|---|
| 401 | O token está errado, desligado ou vencido, ou o pedido vem de outro endereço |
| 503 | O firewall acabou de iniciar, e ainda não mediu |
| certificado de autoridade desconhecida, ou válido para outro nome | O passo 4, ou o endereço em `targets` |
| Sem conexão | O endereço não está nas redes permitidas do console |

## Desligar

Desligue o token nessa lista, ou exclua-o. Tire o endereço das redes permitidas quando nada mais ali usar o console.

## Alarmes

Três para começar: firewall fora do ar, medição parada, e alguma parte com falha.

```yaml
groups:
  - name: brickgate
    rules:
      - alert: FirewallDown
        expr: up{job="brickgate"} == 0
        for: 2m
      - alert: FirewallNotMeasured
        expr: time() - brickgate_measured_timestamp_seconds > 60
        for: 1m
      - alert: FirewallPartFailed
        expr: brickgate_agent_up == 0 or brickgate_service_up == 0 or brickgate_tunnel_up == 0 or brickgate_uplink_up == 0
        for: 5m
```

## As métricas

| Métrica | O que é |
|---|---|
| `brickgate_info` | sempre 1, com `version`, `hostname` e `system` |
| `brickgate_measured_timestamp_seconds` | quando foi medido |
| `brickgate_uptime_seconds` | desde que a máquina iniciou |
| `brickgate_cpu_usage_ratio` | de 0 a 1 |
| `brickgate_memory_used_bytes` | |
| `brickgate_memory_size_bytes` | |
| `brickgate_disk_used_bytes` | |
| `brickgate_disk_size_bytes` | |
| `brickgate_warnings` | avisos do painel, por `urgent` |
| `brickgate_service_up` | 1 ou 0 para cada `service` ligado; um desligado não aparece |
| `brickgate_agent_up` | 0 quando o agente não responde; aí tudo o que vem abaixo não aparece |
| `brickgate_packets_total` | por `action`: `allowed` (permitidos) ou `blocked` (bloqueados) |
| `brickgate_interface_receive_bytes_total` | por `device` |
| `brickgate_interface_transmit_bytes_total` | por `device` |
| `brickgate_interface_up` | se o `device` tem cabo ou portadora |
| `brickgate_tunnel_up` | por `id` e `name`; 0 também quando só algumas das redes estão no ar |
| `brickgate_uplink_up` | por `id`, `device` e `family`, quando os links são vigiados |
| `brickgate_vpn_clients` | clientes do OpenVPN, como no painel |

Os totais recomeçam quando a máquina ou o agente inicia, o que `rate()` e `increase()` já sabem tratar.
