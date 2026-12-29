# O firewall de um escritório

[English](../office-firewall.md) | **Português**

O firewall básico que a maioria das empresas tem: uma rede interna atrás de NAT que navega na Internet, uma rede para visitantes, e nada que entre
de fora. Vale para IPv4 com um endereço público; o [IPv6](#ipv6) está no fim.

![A Internet, o firewall, a rede interna e os visitantes](../diagrams/pt-BR/office-network.png)

## NAT ou mascaramento?

**Para navegar: mascaramento, e mais nada.** Mascaramento *é* um tipo de NAT: ele troca o endereço de origem do que sai pelo endereço da interface
externa, e acompanha esse endereço quando o provedor o muda. Os outros tipos servem para outras necessidades:

| Você quer | Use | Onde |
|---|---|---|
| computadores internos navegando na Internet | **Mascaramento** (masquerading) | *Proteção de rede › NAT › Mascaramento* |
| um servidor interno que pessoas de fora abram | DNAT | *Proteção de rede › NAT › NAT* |
| um servidor que saia com um endereço público específico, entre vários | SNAT, ou *Usar o endereço* na regra de mascaramento | as mesmas páginas |
| computadores com endereço público próprio | sem NAT, só regras de firewall | *Proteção de rede › Firewall* |

![Um computador pede um site, e o firewall põe o próprio endereço no lugar do interno](../diagrams/pt-BR/office-masquerading.png)

São sempre necessárias duas coisas, e uma delas é fácil de esquecer: **o mascaramento traduz, a regra de firewall permite.** Com só uma delas, nada funciona.

## O que o assistente já fez

O [assistente de instalação](../installation.md) (em inglês) pergunta tudo isto. Com uma placa externa e a resposta *Páginas da web*, você já tem:

- as interfaces *Internal* e *External*;
- o servidor DHCP e o servidor de nomes da rede interna, se você os escolheu;
- o mascaramento de *Internal (Network)* em *External*;
- uma regra que permite *Web surfing* e *DNS* de *Internal (Network)* para *Internet*.

Nesse caso, os computadores internos já navegam, e você pode ir para [as regras](#5-as-regras). Os passos abaixo fazem o mesmo à mão.

Nas imagens, a interface interna se chama *LAN* e a externa, *Internet*. **O que você acrescenta a uma lista fica desligado até ligar na chave dela.**

## 1. As interfaces

*Interfaces e roteamento › Interfaces › Nova interface…*

| Nome | Placa de rede | IPv4 | Gateway padrão |
|---|---|---|---|
| *External* | a que vai para o provedor, como `eth0` | DHCP, ou estático com o endereço do provedor | o do provedor; com DHCP, ele vem sozinho |
| *Internal* | a que vai para o switch, como `eth1` | estático, `10.0.0.1/24` | nenhum |

`10.0.0.1` passa a ser o gateway dos computadores. Se um dia você for unir escritórios por VPN, escolha uma rede que não seja `192.168.0.0/24` nem
`192.168.1.0/24`: meio mundo usa essas, e dois escritórios não podem ter a mesma.

## 2. Endereços para os computadores: DHCP

*Serviços de rede › DHCP › Servidores › Novo servidor DHCP…*

![O formulário do servidor DHCP](../screenshots/pt-BR/office-dhcp.png)

Deixe *Gateway padrão* e *Servidores de nomes* vazios: os computadores recebem o firewall para os dois. Guarde endereços fora da faixa para o que
tem endereço fixo: servidores, impressoras, o switch. Só pode haver um servidor DHCP em cada rede: desligue o do roteador do provedor e o do aparelho de Wi-Fi.

## 3. Nomes: DNS

*Serviços de rede › DNS › Resolvedor*, **Redes permitidas**: *Internal (Network)*. O firewall passa a responder às perguntas de nomes, e a porta dele abre sozinha para essa rede. **Encaminhadores** pode
ficar vazio.

Do mesmo modo, *Serviços de rede › NTP* dá a hora certa aos computadores.

## 4. O mascaramento

*Proteção de rede › NAT › Mascaramento › Nova regra de mascaramento…*

![O formulário da regra de mascaramento](../screenshots/pt-BR/office-masquerading.png)

- **Rede**: *Internal (Network)*. Cada rede interna precisa da própria regra.
- **Interface**: *External*, aquela **por onde as conexões saem**. Escolher a interna é o erro mais comum.

## 5. As regras

*Proteção de rede › Firewall › Regras › Nova regra…*

![O formulário da regra que deixa a rede interna abrir páginas](../screenshots/pt-BR/office-rule.png)

O que uma empresa costuma precisar:

![Quem pode o quê: quatro regras, e o que fica fechado sem nenhuma](../diagrams/pt-BR/office-rules.png)

| | Origens | Serviços | Destinos | Por quê |
|---|---|---|---|---|
| 1 | o host da TI | *Any* | *Internet* | quem cuida da rede precisa testar |
| 2 | *Internal (Network)* | *Web surfing* | *Internet* | HTTP, HTTPS e HTTP/3 |
| 3 | *Internal (Network)* | *IMAPS*, *SMTP submission* | *Internet* | programas como Outlook e Thunderbird. E-mail pelo navegador não precisa |
| 4 | *Visitantes (Network)* | *Web surfing* | *Internet* | os visitantes, e só isto |

Todas com a ação **Permitir**. Bom saber:

- **O destino *Internet* não é o mesmo que *Any*.** *Internet* é o que sai pela interface externa. *Any* inclui também as outras redes internas: com ele, os visitantes
  alcançariam os seus computadores.
- **Não é preciso regra para a volta**, nem uma no fim que feche o resto: já está fechado.
- **O DNS pode sair da regra** quando os computadores usam o firewall como servidor de nomes. Assim, ninguém usa outro pela porta normal, e o programa que tentar aparece no registro.
- **Não permita *SMTP* (porta 25)** a partir dos computadores, nem o grupo *E-mail*, que a contém. Só um servidor de e-mail seu precisa dela. É por ali que um computador com vírus envia
  spam, e o seu endereço acaba bloqueado.
- **Não abra RDP, SMB nem o console** para fora, nem por regra nem por DNAT. Quem está fora entra por [VPN](../first-steps.md#4-connect-a-person).
- Para um programa que não funciona, veja no registro *Ao vivo* a porta que ele quer, crie-a em *Definições e usuários › Definições de serviço* e permita só ela.

## 6. Uma rede para os visitantes

É preciso uma placa só para ela, ou um switch e um ponto de acesso que conheçam VLAN.

![O formulário da interface dos visitantes, com a sua VLAN](../screenshots/pt-BR/office-interface.png)

1. A interface *Visitantes*: a placa, **Tag de VLAN** 20, `10.0.20.1/24`. O switch tem de levar a VLAN 20 *com tag* até a porta do firewall.
2. Um servidor DHCP em *Visitantes*, por exemplo de `10.0.20.100` a `10.0.20.199`.
3. *Visitantes (Network)* nas redes permitidas do DNS.
4. Uma regra de mascaramento de *Visitantes (Network)* em *External*.
5. A regra 4 da tabela.

Não há regra entre *Visitantes* e *Internal*, então nenhuma das duas alcança a outra. Celulares, televisões, câmeras e porteiros eletrônicos ficam aqui, ou em mais uma rede do mesmo tipo.

## 7. Testar

De um computador interno:

1. Ele recebeu um endereço da faixa, e `10.0.0.1` como gateway e servidor de nomes.
2. Uma página abre.
3. Um site que mostra o seu endereço mostra o público, e não `10.0.0.x`.

Da rede dos visitantes: uma página abre, e `10.0.0.20` não responde.

De fora, por exemplo de um celular sem o Wi-Fi do escritório: nada responde no endereço público, a não ser o que você publicou.

## Quando não funciona

| O que aparece | O que olhar |
|---|---|
| O computador tem um endereço que começa com `169.254` | o DHCP: está ligado, e na interface certa? O cabo, a VLAN |
| Abre `https://1.1.1.1`, mas nenhum nome | o DNS: a rede está nas permitidas? |
| Nada abre, e o registro mostra descartes do computador | a regra: está **ligada**? o destino é *Internet*? |
| Nada abre, e o registro não mostra nada | o mascaramento: está ligado, e em *External*? O gateway do computador |
| Nem o firewall chega à Internet | *Interfaces*: endereço e gateway de *External* |
| *External* recebeu um endereço como `192.168.1.5` | o roteador do provedor também faz NAT. Para navegar, funciona; para publicar um servidor ou receber VPN, redirecione a porta ali ou peça o modo *bridge* |
| Os visitantes veem a rede interna | uma regra com *Any* no destino |

*Registros e relatórios › Registro do firewall › Ao vivo* mostra tudo enquanto você testa.

## IPv6

O IPv6 não precisa de NAT: cada computador tem o próprio endereço, e as regras acima valem também para ele, inclusive a de que nada entra. Deixe **IPv6** desmarcado no mascaramento. O assistente não
dá IPv6 à rede interna: para isso, é preciso uma rede do seu provedor, um endereço IPv6 estático em *Internal* e, ali, *Anunciar a rede IPv6*.

## O que este firewall não faz

Ele decide por endereço e porta, não pelo conteúdo da página. Ataques conhecidos são reconhecidos pela [prevenção de intrusão](../intrusion-prevention.md)
(em inglês), que se liga à parte. Ele não bloqueia sites por categoria nem procura vírus em downloads: isso cabe a uma proteção nos
computadores, ou a um servidor de nomes com filtro, informado em **Encaminhadores**.

## Depois

- [Publicar um servidor](../first-steps.md#3-publish-a-server) e [conectar uma pessoa](../first-steps.md#4-connect-a-person) (em inglês); [unir outro escritório](site-to-site-openvpn.md).
- Faça um backup e leia [Before you leave](../first-steps.md#5-before-you-leave).
