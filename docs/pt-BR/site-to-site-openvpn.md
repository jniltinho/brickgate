# Unir dois escritórios com OpenVPN

[English](../site-to-site-openvpn.md) | **Português**

Dois firewalls BrickGate, um em cada escritório. No fim, os computadores dos dois escritórios se alcançam pelos próprios endereços, e cada
escritório continua usando a sua Internet. Leva uns dez minutos, com os dois consoles abertos.

Para fazer com IPsec, veja [Unir dois escritórios com IPsec](site-to-site-ipsec.md). Entre dois BrickGate, o OpenVPN é o mais simples:
um arquivo une as pontas, só uma porta é usada, e a filial pode ter qualquer endereço.

![Dois escritórios com os seus firewalls, o túnel entre eles e o que vai para onde](../diagrams/pt-BR/site-to-site.png)

## Antes de começar

Preencha com os dados dos seus escritórios. Os endereços aqui são exemplos.

| | Matriz | Filial |
|---|---|---|
| Esta ponta é | **Servidor**: espera | **Cliente**: conecta |
| Rede interna | `10.0.0.0/24` | `10.9.0.0/24` |
| Endereço na Internet | `203.0.113.1`, ou um nome como `vpn.example.com` | qualquer um, mesmo que mude, mesmo atrás de um roteador |

- **As duas redes internas têm de ser diferentes.** Com `192.168.0.0/24` nos dois lados, nenhum computador saberia dizer de qual delas se trata, e
  o console recusa. Mude antes a rede de um dos escritórios.
- O servidor é o escritório que tem um endereço público próprio. Se nenhum tem, leia
  [Atrás do roteador do provedor](#atrás-do-roteador-do-provedor).
- Os dois escritórios já acessam a Internet, com a sua regra de mascaramento ([Primeiros passos](../first-steps.md), em inglês). Nada disso muda.
- Os computadores usam o BrickGate como gateway.

Nas imagens, a interface interna se chama *LAN* e a externa, *Internet*. Depois da instalação, elas se chamam *Internal* e *External*.

![Os sete passos em cada escritório, na ordem](../diagrams/pt-BR/site-to-site-steps.png)

## 1. Dar nome à outra rede, nos dois escritórios

*Definições e usuários › Definições de rede › Nova definição de rede…*, tipo **Rede**.

- Na matriz: `Rede da filial`, `10.9.0.0/24`.
- Na filial: `Rede da matriz`, `10.0.0.0/24`.

![A definição da rede da filial](../screenshots/pt-BR/site-to-site-network.png)

## 2. Matriz: criar a ponta servidor

*VPN site-to-site › OpenVPN › Nova conexão*.

![O formulário da ponta servidor](../screenshots/pt-BR/site-to-site-openvpn-server.png)

| Campo | Valor |
|---|---|
| Nome | `Filial` |
| Esta ponta é | **Servidor** |
| Endereço público | aquele a que a filial se conecta: o nome ou o endereço da matriz na Internet |
| Escutar em | *External (Address)*. A porta abre só ali |
| Protocolo, Porta | UDP, 1195. Uma segunda filial ganha a própria conexão, com outra porta, como 1196 |
| Redes locais | *Internal (Network)* |
| Redes remotas | `Rede da filial` |
| Regra de firewall automática | ligada para começar; veja [As regras](#6-as-regras) |

Salve. **Uma conexão nova nasce desligada: ligue-a na chave da lista.** O console pode então pedir para **Manter a alteração**; sem a
resposta, ele desfaz a mudança, para que um erro não deixe você trancado do lado de fora.

A porta abre sozinha. Não é preciso regra de firewall, regra de NAT nem rota para ela.

## 3. Filial: criar a ponta cliente

A mesma página, no console da filial. A ponta cliente pede menos, porque o arquivo traz o resto.

![O formulário da ponta cliente](../screenshots/pt-BR/site-to-site-openvpn-client.png)

| Campo | Valor |
|---|---|
| Nome | `Matriz` |
| Esta ponta é | **Cliente** |
| Redes locais | *Internal (Network)* |
| Redes remotas | `Rede da matriz` |

Salve e ligue. A lista mostra *Aguarda o arquivo ou a chave*.

## 4. Matriz: gerar o arquivo

*Ações › Arquivo para a outra ponta › Gerar e baixar*. Você recebe `Filial.ovpn`.

![A janela que gera o arquivo](../screenshots/pt-BR/site-to-site-openvpn-file.png)

**Este arquivo é a chave do túnel.** Leve-o à filial por um meio seguro e apague as cópias quando o túnel estiver no ar. Se ele se perder,
gere outro: o anterior deixa de funcionar na mesma hora.

## 5. Filial: importar o arquivo

*Ações › Importar o arquivo*, escolha `Filial.ovpn` e clique em **Usar este arquivo**.

![A janela que importa o arquivo](../screenshots/pt-BR/site-to-site-openvpn-import.png)

Depois de alguns segundos, as duas listas mostram **Ativa**, com o endereço da outra ponta e o tráfego em cada direção.

![A conexão na lista, ativa](../screenshots/pt-BR/site-to-site-openvpn-up.png)

## 6. As regras

Um pacote entre os escritórios passa pelos dois firewalls, e os dois precisam permitir.

![O caminho de um pacote, de um computador da filial até um servidor da matriz](../diagrams/pt-BR/site-to-site-packet.png)

**Regra de firewall automática ligada**: passa tudo entre as duas redes, nas duas direções, também para o endereço do próprio firewall dentro delas.
Boa para começar e para escritórios que confiam totalmente um no outro. Uma regra sua de **Descartar** vem antes, então ainda dá para fechar algo específico.

**Regra de firewall automática desligada**: nada passa sem uma regra. É a escolha mais segura: um vírus na filial não alcança tudo o que há na
matriz. Desligue nas **duas** pontas e escreva as regras em *Proteção de rede › Firewall › Regras*. Para uma filial que só usa
o servidor web e as pastas compartilhadas da matriz:

| No firewall da | Origens | Serviços | Destinos | Ação |
|---|---|---|---|---|
| Filial | *Internal (Network)* | *HTTPS*, *SMB* | `Rede da matriz` | Permitir |
| Matriz | `Rede da filial` | *HTTPS*, *SMB* | o host do servidor | Permitir |

Se a matriz precisa alcançar as impressoras da filial, é outro par, na direção contrária: *Internal (Network)* para `Rede da filial` na
matriz, e `Rede da matriz` para a impressora na filial. As respostas não precisam de regra. Uma regra nova fica desligada até você ligar.

![Uma regra para o que vem da filial](../screenshots/pt-BR/site-to-site-rule.png)

### NAT: nada a fazer

- A regra de mascaramento vale para o que sai por *External*. O que entra no túnel mantém o endereço: o servidor vê
  `10.9.0.50`, e não o firewall, e os registros e as regras distinguem um computador do outro.
- Não crie regra de mascaramento nem *Sem NAT* para o túnel. Se você tem uma regra SNAT ou 1:1 com *Any* no destino, veja
  se ela não pega também o tráfego para o outro escritório.
- Com o túnel fora do ar, os pacotes para o outro escritório são descartados. Eles nunca saem abertos para a Internet.

## 7. Testar

1. **De um computador** de um escritório, abra algo no outro: `ping 10.0.0.20`, uma página, uma pasta compartilhada.
2. Faça o mesmo na outra direção.
3. Abra uma página da Internet nos dois escritórios: ela continua saindo pelo provedor de cada um.

O firewall do Windows recusa *ping* de outras redes até que seja liberado ali. Teste um serviço de verdade antes de procurar o defeito no túnel.

## Nomes do outro escritório

O túnel leva endereços. Para a filial abrir `arquivos.corp.example.com`, diga ao firewall dela quem conhece esse domínio: *Serviços de rede › DNS ›
Encaminhamento por domínio*, domínio `corp.example.com`, servidor `10.0.0.20`, o servidor de nomes da matriz. Os computadores da filial têm de usar o BrickGate
como servidor de nomes. Com a regra automática desligada, a matriz também precisa de uma regra que permita *DNS* da `Rede da filial` para esse servidor.

## Atrás do roteador do provedor

![Qual ponta pode ficar atrás de um roteador, e o que o roteador precisa](../diagrams/pt-BR/site-to-site-nat.png)

- **A filial está atrás de um roteador, ou o endereço dela muda**: nada a fazer. O cliente conecta de dentro para fora.
- **A matriz está atrás de um roteador**: redirecione **UDP 1195** nesse roteador para o endereço externo do BrickGate e escreva o endereço ou nome do
  *roteador* em **Endereço público**. *Escutar em* continua *External (Address)*.
- **Só uma delas consegue redirecionar uma porta**: faça dela o servidor. Qualquer uma das duas pode ser.
- **Nenhuma consegue**: o túnel não sobe. Peça um endereço público a um dos provedores.

O primeiro caso foi testado no nosso laboratório com IPv4 e IPv6. O segundo decorre de como o OpenVPN funciona e ainda não foi testado lá.

## Quando não funciona

| O que aparece | O que olhar |
|---|---|
| *Aguarda o arquivo ou a chave* | o arquivo não foi importado na filial, ou não foi gerado na matriz |
| *Fora do ar*, desde o começo | o **Endereço público**: é o da matriz hoje? UDP 1195 está redirecionada, se há roteador? |
| *Fora do ar* depois de gerar outro arquivo | a filial ainda tem o antigo: importe o novo |
| *Ativa*, e nada passa | as regras nos **dois** firewalls. *Registros e relatórios › Registro do firewall* mostra o que cada um descarta |
| *Ativa*, e passa numa direção só | falta a regra da outra direção, ou o computador de lá tem firewall próprio |
| *Ativa*, o firewall permite, e não há resposta | o gateway do computador: tem de ser o BrickGate |
| *… se sobrepõe a …* ao salvar | os dois escritórios, ou uma VPN de pessoas, usam os mesmos endereços |
| O provedor bloqueia UDP | escolha **TCP** no servidor e gere outro arquivo; é mais lento |

*Suporte › Captura de pacotes* na interface interna mostra se o pacote chega.

## Mais de dois escritórios

Cada filial ganha a própria conexão na matriz, com a própria porta. Para duas filiais se alcançarem passando pela matriz,
acrescente a rede da outra filial às *Redes remotas* em cada filial e às *Redes locais* de cada conexão na matriz, e permita nas regras.
Esta forma de unir filiais não foi testada no nosso laboratório.
