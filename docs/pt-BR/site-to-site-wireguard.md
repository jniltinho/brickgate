# Unir dois escritórios com WireGuard

[English](../site-to-site-wireguard.md) | **Português**

Dois firewalls BrickGate, um em cada escritório, como em [Unir dois escritórios com OpenVPN](site-to-site-openvpn.md), mas com WireGuard entre eles. Os
computadores dos dois escritórios se alcançam pelos próprios endereços, e cada escritório continua usando a sua Internet. Qual dos três tipos usar está
[na tabela do guia de IPsec](site-to-site-ipsec.md).

![Dois escritórios com os seus firewalls, o túnel WireGuard entre eles e o que vai para onde](../diagrams/pt-BR/site-to-site-wireguard.png)

## Antes de começar

| | Matriz | Filial |
|---|---|---|
| O que faz | **escuta**: espera | **tem um gateway**: conecta |
| Rede interna | `10.0.0.0/24` | `10.9.0.0/24` |
| Endereço na Internet | `203.0.113.1` | qualquer um, mesmo que mude |

- **As duas redes internas têm de ser diferentes.** O console recusa redes que se sobrepõem.
- Os dois escritórios já acessam a Internet, e os computadores usam o BrickGate como gateway.
- **Os relógios têm de estar certos**, nas duas pontas: *Serviços de rede › NTP*. Uma ponta cujo relógio voltou no tempo é recusada até ele ficar certo.

Nas imagens, a interface interna se chama *LAN* e a externa, *Internet*. Depois da instalação, elas se chamam *Internal* e *External*.

![Os sete passos em cada escritório, na ordem](../diagrams/pt-BR/site-to-site-wireguard-steps.png)

## 1. Dar nome à outra ponta

*Definições e usuários › Definições de rede › Nova definição de rede…*:

| Em | Tipo | Nome | Endereço |
|---|---|---|---|
| Matriz | Rede | `Rede da filial` | `10.9.0.0/24` |
| Filial | Rede | `Rede da matriz` | `10.0.0.0/24` |
| Filial | Host, ou Host DNS | `Firewall da matriz` | `203.0.113.1`, ou o nome dele |

![A definição da rede da filial](../screenshots/pt-BR/site-to-site-network.png)

## 2. Matriz: a ponta que espera

*VPN site-to-site › WireGuard › Nova conexão*. Deixe vazia a chave pública da outra ponta: ela ainda não existe.

![O formulário da ponta que espera](../screenshots/pt-BR/site-to-site-wireguard-waits.png)

## 3. Filial: a ponta que conecta

![O formulário da ponta que conecta](../screenshots/pt-BR/site-to-site-wireguard-connects.png)

Os dois formulários lado a lado. O que é diferente está em negrito:

| Campo | Matriz | Filial |
|---|---|---|
| Nome | `Filial` | `Matriz` |
| Gateway remoto | **vazio** | **`Firewall da matriz`** |
| Porta do gateway | | **`51821`** |
| Chave pública da outra ponta | **a da filial** | **a da matriz** |
| Redes remotas | **`Rede da filial`** | **`Rede da matriz`** |
| Escutar em | ***External (Address)*** | **vazio** |
| Porta | **`51821`** | |
| Redes locais | *Internal (Network)* | *Internal (Network)* |

**Uma conexão nova nasce desligada: ligue-a na chave da lista**, nas duas pontas. O console então pede para **Manter a alteração**; sem a resposta, ele
desfaz a mudança.

A porta abre sozinha, só no endereço de *Escutar em*. Não é preciso regra de firewall, regra de NAT nem rota para ela. A porta 51820 é da VPN de pessoas, e um segundo escritório
precisa de uma porta própria.

## 4 e 5. As duas chaves públicas

Cada ponta criou o seu par de chaves quando a conexão foi salva. A lista mostra a pública, com um botão que a copia.

![A conexão na lista, com a chave pública desta ponta](../screenshots/pt-BR/site-to-site-wireguard-key.png)

1. Copie a chave na lista da **filial** e cole-a em *Chave pública da outra ponta* na **matriz**.
2. Copie a chave na lista da **matriz** e cole-a em *Chave pública da outra ponta* na **filial**.

Para colar, escolha *Editar* nas ações da conexão. O console pede de novo para **Manter a alteração**, em cada ponta.

Uma chave pública não é segredo e pode ir por e-mail. Mas quem a *trocar* no caminho toma o lugar do outro escritório: leiam a chave **inteira** um para o outro por telefone, ou
copie as duas você mesmo, com os dois consoles abertos. As chaves privadas nunca saem dos seus firewalls, e nada as mostra.

Depois de alguns segundos, as duas listas mostram **Ativa**.

![A conexão na lista, ativa](../screenshots/pt-BR/site-to-site-wireguard-up.png)

## 6. As regras

São as mesmas para todos os tipos de túnel: um pacote passa pelos dois firewalls, e os dois precisam permitir.

![O caminho de um pacote, de um computador da filial até um servidor da matriz](../diagrams/pt-BR/site-to-site-packet.png)

- **Regra de firewall automática ligada**: passa tudo entre as duas redes. Uma regra sua de **Descartar** vem antes.
- **Regra de firewall automática desligada**: só o que as suas regras permitem, nos **dois** firewalls. A tabela com um exemplo está
  [no guia de OpenVPN](site-to-site-openvpn.md#6-as-regras).
- **NAT**: nada a fazer. O que entra no túnel mantém o endereço e, com o túnel fora do ar, nada do outro escritório sai aberto para a Internet.

## 7. Testar

De um **computador** de um escritório, abra algo no outro, e depois na outra direção. Uma página da Internet continua saindo pelo provedor de cada escritório.

Para os nomes do outro escritório, veja [Nomes do outro escritório](site-to-site-openvpn.md#nomes-do-outro-escritório): é igual.

## Atrás do roteador do provedor

![Qual ponta pode ficar atrás de um roteador, e o que o roteador precisa](../diagrams/pt-BR/site-to-site-wireguard-nat.png)

- **A filial está atrás de um roteador, ou o endereço dela muda**: é o caso deste guia, e não há nada a fazer. A filial manda um sinal de vida a cada 25 segundos, que mantém
  aberto o caminho de volta.
- **A matriz está atrás de um roteador**: redirecione **UDP 51821** para o endereço externo dela e use o endereço do roteador como gateway na filial. Se o roteador redirecionar
  outra porta, é ela que vai em *Porta do gateway*.
- **As duas têm endereço público**: preencha *Gateway remoto* e *Escutar em* nas duas pontas. Qualquer uma pode então começar, e cada uma abre a sua porta só para a outra.
- **Nenhuma consegue redirecionar uma porta**: o túnel não sobe. Peça um endereço público a um dos provedores.

Os dois primeiros casos foram testados no nosso laboratório com pacotes reais, também com um endereço que muda, com outra porta no roteador e após 200 segundos de silêncio num roteador que esquece após 40.
Depois de uma mudança de endereço, a filial volta em cerca de 10 segundos. Mudar qualquer conexão de VPN causa uma pausa de um ou dois segundos em todo o tráfego; o que está aberto continua.

## Quando não funciona

O WireGuard não responde a quem não conhece: uma chave errada parece igual a uma porta fechada.

| O que aparece | O que olhar |
|---|---|
| *Aguarda o arquivo ou a chave* | falta, nesta ponta, a chave pública da outra |
| *nada chegou da outra ponta …* | a conexão ligada nas duas pontas; o endereço e a porta do gateway; as duas chaves, inteiras; os relógios; o roteador na frente da matriz |
| *esta é a chave deste firewall …* ao salvar | a chave tem de vir do outro console |
| *o nome do gateway não tem endereço* | o Host DNS, e *Serviços de rede › DNS* |
| *o próprio gateway está nas redes remotas* | as redes remotas: são as internas do outro escritório |
| *Ativa*, e nada passa | as *Redes locais* de uma ponta são as *Redes remotas* da outra, exatamente: o WireGuard não as compara. Depois, as regras nos **dois** firewalls |
| *Ativa*, e o recebido não aumenta | o outro firewall descarta: veja lá *Registros e relatórios › Registro do firewall* |
| *Ativa*, o firewall permite, e não há resposta | o gateway do computador: tem de ser o BrickGate |
| Ainda mostra *Ativa* depois que a linha caiu | espere: isso é percebido em no máximo três minutos |
| *… se sobrepõe a …* ao salvar | os dois escritórios, ou uma VPN de pessoas, usam os mesmos endereços |
