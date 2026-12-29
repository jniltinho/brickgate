# Unir dois escritórios com IPsec

[English](../site-to-site-ipsec.md) | **Português**

Dois firewalls BrickGate, um em cada escritório, como em [Unir dois escritórios com OpenVPN](site-to-site-openvpn.md), mas com IPsec entre eles. Os
computadores dos dois escritórios se alcançam pelos próprios endereços, e cada escritório continua usando a sua Internet.

Qual usar:

| | OpenVPN | IPsec | [WireGuard](site-to-site-wireguard.md) |
|---|---|---|---|
| Unir as pontas | um arquivo | o mesmo formulário nas duas pontas, e uma chave | uma chave pública copiada em cada direção |
| Na Internet | uma porta, UDP ou TCP | UDP 500 e 4500, e ESP | uma porta, só UDP |
| Filial com endereço que muda | nada a fazer | possível, com identidades | nada a fazer |
| Trabalho para o processador | num programa, um núcleo por túnel | no kernel | no kernel |
| Firewall de outra marca na outra ponta | raramente | quase sempre | algumas |

![Dois escritórios com os seus firewalls, o túnel IPsec entre eles e o que vai para onde](../diagrams/pt-BR/site-to-site-ipsec.png)

## Antes de começar

| | Matriz | Filial |
|---|---|---|
| Tipo de gateway | **Somente responder**: espera | **Iniciar a conexão**: conecta |
| Rede interna | `10.0.0.0/24` | `10.9.0.0/24` |
| Endereço na Internet | `203.0.113.1` | `198.51.100.7`, aqui o do roteador do provedor |
| Identidade | `matriz.example.com` | `filial.example.com` |

- **As duas redes internas têm de ser diferentes.** O console recusa redes que se sobrepõem.
- A **identidade** é o nome com que uma ponta se apresenta. Não precisa existir no DNS. Sem ela, a ponta apresenta o próprio endereço, e
  atrás de um roteador esse não é o endereço que a outra ponta vê: o túnel é recusado. Com nomes, funciona nos dois casos.
- Os dois escritórios já acessam a Internet, e os computadores usam o BrickGate como gateway.

Nas imagens, a interface interna se chama *LAN* e a externa, *Internet*. Depois da instalação, elas se chamam *Internal* e *External*.

![Os sete passos em cada escritório, na ordem](../diagrams/pt-BR/site-to-site-ipsec-steps.png)

## 1. Dar nome à outra ponta, nos dois escritórios

*Definições e usuários › Definições de rede › Nova definição de rede…*, duas em cada escritório:

| Em | Tipo | Nome | Endereço |
|---|---|---|---|
| Matriz | Rede | `Rede da filial` | `10.9.0.0/24` |
| Matriz | Host | `Firewall da filial` | `198.51.100.7` |
| Filial | Rede | `Rede da matriz` | `10.0.0.0/24` |
| Filial | Host | `Firewall da matriz` | `203.0.113.1` |

![A definição da rede da filial](../screenshots/pt-BR/site-to-site-network.png)

## 2. Matriz: a ponta que espera

*VPN site-to-site › IPsec › Nova conexão*. As identidades ficam em *Avançado*.

![O formulário da ponta que espera](../screenshots/pt-BR/site-to-site-ipsec-waits.png)

## 3. Filial: a ponta que conecta

![O formulário da ponta que conecta](../screenshots/pt-BR/site-to-site-ipsec-connects.png)

Os dois formulários lado a lado. O que troca de lugar está em negrito:

| Campo | Matriz | Filial |
|---|---|---|
| Nome | `Filial` | `Matriz` |
| Gateway remoto | **`Firewall da filial`** | **`Firewall da matriz`** |
| Tipo de gateway | **Somente responder** | **Iniciar a conexão** |
| Autenticação | Chave pré-compartilhada | Chave pré-compartilhada |
| Redes remotas | **`Rede da filial`** | **`Rede da matriz`** |
| Interface local | *External* | *External* |
| Redes locais | *Internal (Network)* | *Internal (Network)* |
| Versão | IKEv2 | IKEv2 |
| Política | Forte | Forte |
| Identidade local | **`matriz.example.com`** | **`filial.example.com`** |
| Identidade remota | **`filial.example.com`** | **`matriz.example.com`** |

**Uma conexão nova nasce desligada: ligue-a na chave da lista**, nas duas pontas. O console pode então pedir para **Manter a alteração**; sem a resposta,
ele desfaz a mudança.

UDP 500, UDP 4500 e ESP abrem sozinhos, só para o endereço do gateway remoto. Não é preciso regra de firewall, regra de NAT nem rota para eles.

## 4 e 5. A chave, a mesma nas duas pontas

O console pede a chave depois de salvar; mais tarde, ela fica em *Ações › Definir a chave*.

![A janela da chave](../screenshots/pt-BR/site-to-site-ipsec-key.png)

1. Na matriz, clique em **Gerar**, copie a chave e salve. Ela não é mostrada de novo.
2. Na filial, cole a mesma chave e salve.

Envie-a por um meio seguro, e não na mesma mensagem dos endereços. Se ela se perder, defina outra nas duas pontas. Para não ter um segredo em comum, escolha
*Certificado* em **Autenticação**: cada ponta baixa o seu em *Ações › Certificado desta ponta*, e a outra o recebe no formulário.

Depois de alguns segundos, as duas listas mostram **Ativa**.

![A conexão na lista, ativa](../screenshots/pt-BR/site-to-site-ipsec-up.png)

## 6. As regras

São as mesmas para os dois tipos de túnel: um pacote passa pelos dois firewalls, e os dois precisam permitir.

![O caminho de um pacote, de um computador da filial até um servidor da matriz](../diagrams/pt-BR/site-to-site-packet.png)

- **Regra de firewall automática ligada**: passa tudo entre as duas redes. Uma regra sua de **Descartar** vem antes.
- **Regra de firewall automática desligada**: só o que as suas regras permitem, nos **dois** firewalls. A tabela com um exemplo está
  [no guia de OpenVPN](site-to-site-openvpn.md#6-as-regras).
- **NAT**: nada a fazer. O que entra no túnel mantém o endereço e, com o túnel fora do ar, nada do outro escritório sai aberto para a Internet.

## 7. Testar

De um **computador** de um escritório, abra algo no outro, e depois na outra direção. Uma página da Internet continua saindo pelo provedor de cada escritório.

Para os nomes do outro escritório, veja [Nomes do outro escritório](site-to-site-openvpn.md#nomes-do-outro-escritório): é igual.

## Atrás do roteador do provedor

![Qual ponta pode ficar atrás de um roteador, e o que o roteador precisa](../diagrams/pt-BR/site-to-site-ipsec-nat.png)

- **A filial está atrás de um roteador**: é o caso deste guia. O gateway remoto, na matriz, é o endereço público desse *roteador*, as duas pontas têm as suas
  identidades, e o túnel passa sozinho para UDP 4500.
- **O endereço da filial muda**: na matriz, deixe **Gateway remoto** vazio e escolha *Somente responder*. Ela reconhece a filial pela identidade, e
  as portas ficam abertas para qualquer endereço. Um *Host DNS* como gateway as mantém fechadas para os outros.
- **A matriz está atrás de um roteador**: redirecione **UDP 500 e UDP 4500** para o endereço externo dela e use o endereço do roteador como gateway na filial.
- **Nenhuma consegue redirecionar uma porta**: o túnel não sobe. Peça um endereço público a um dos provedores.

O primeiro caso foi testado no nosso laboratório. O redirecionamento para uma ponta que espera atrás de um roteador ainda não foi testado lá.

## Quando não funciona

| O que aparece | O que olhar |
|---|---|
| *Aguarda o arquivo ou a chave* | falta a chave nesta ponta |
| *o gateway não responde* | o endereço do gateway, e o roteador do provedor na frente dele |
| *Fora do ar* sem motivo, nas duas pontas | uma delas tem de estar em *Iniciar a conexão* |
| *a autenticação falhou: …* | defina de novo a mesma chave nas duas pontas; as identidades têm de estar trocadas, e não iguais |
| *a outra ponta tem outra identidade* | a *Identidade local* de uma ponta é a *Identidade remota* da outra |
| *as duas pontas não têm uma cifra em comum* | *Versão* e *Política*, iguais nas duas pontas |
| *as duas pontas não têm as mesmas redes* | as *Redes locais* de uma ponta são as *Redes remotas* da outra, exatamente |
| *Parcialmente no ar* | as redes: as *Redes locais* de uma ponta são as *Redes remotas* da outra, exatamente |
| *Ativa*, e nada passa | as regras nos **dois** firewalls. *Registros e relatórios › Registro do firewall* mostra o que cada um descarta |
| *Ativa*, o firewall permite, e não há resposta | o gateway do computador: tem de ser o BrickGate |
| *… se sobrepõe a …* ao salvar | os dois escritórios, ou uma VPN de pessoas, usam os mesmos endereços |
