# Limite de conexões por origem

[English](../connection-limits.md) | **Português**

Uma regra pode dizer quantas conexões novas por minuto cada origem abre. Isso freia quem tenta senhas sem parar em um servidor publicado, como uma
área de trabalho remota ou um servidor de e-mail. Vem desligado em toda regra, até você escrever um número.

## Ligar

Para um servidor publicado com NAT:

1. Abra *Proteção de rede › NAT › NAT*, e crie ou edite a regra do servidor.
2. Marque *Regra de firewall automática*. Sem ela o campo do limite não aparece, porque aí quem permite o tráfego é uma regra de firewall: ponha o limite nela.
3. Em *Avançado*, escreva o número em *Conexões novas por minuto de cada origem*, de 1 a 10000, e salve.
4. Uma regra nova nasce desligada: ligue-a na lista.

![A regra de NAT de uma área de trabalho remota, com dez conexões novas por minuto](../screenshots/pt-BR/limit-nat.png)

Em uma regra de firewall o campo é o mesmo, em *Proteção de rede › Firewall › Regras*. Só uma regra que permite tem o campo.

A lista mostra o limite ao lado do comentário:

![A regra na lista, com o limite](../screenshots/pt-BR/limit-list.png)

## Que número usar

| Servidor | Comece com |
|---|---|
| Área de trabalho remota, SSH | 10 |
| E-mail que as pessoas leem | 60 |
| Página da web | sem limite, ou um alto: um navegador abre muitas conexões de uma vez |

É só um começo: olhe o registro por alguns dias, e aumente o número quando ele bloquear alguém que você conhece.

Pessoas atrás de um mesmo endereço, como em um escritório, dividem um só limite. Para liberá-las, ponha uma regra para esse endereço **acima**, sem limite.

## Ver o que foi bloqueado

*Registros e relatórios › Registro do firewall › Pesquisar*. O que um limite bloqueia está sempre lá, mesmo com *Registrar as conexões no log* desligado na regra, e a entrada leva à regra.

## Desligar

Edite a regra, esvazie o campo e salve. A regra continua, sem limite.

## O que saber

- Conta conexões TCP novas, por endereço IPv4 ou por rede IPv6 /64. As que já estão abertas continuam.
- Uma origem que estava quieta pode abrir de uma vez o equivalente a um minuto inteiro.
- Não detém um ataque que vem de muitos endereços. Uma boa senha e uma [VPN](../first-steps.md#4-connect-a-person) continuam necessárias.

Os detalhes estão em [How the firewall decides](../how-it-decides.md#a-limit), em inglês.
