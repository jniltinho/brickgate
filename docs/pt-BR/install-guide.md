# Instalar o BrickGate, com imagens

[English](../install-guide.md) | **Português**

De uma máquina vazia a um firewall que deixa a rede interna navegar: cerca de vinte minutos. O instalador põe o Debian 13 e o BrickGate no disco, e depois
a máquina pede a primeira configuração. Você responde em **um** de dois lugares:

| | [No navegador](#3a-configurar-no-navegador) | [Na tela da máquina](#3b-configurar-na-tela-da-máquina) |
|---|---|---|
| Você precisa de | um segundo computador, num cabo do firewall | só a máquina, com monitor e teclado |
| Idiomas | português, inglês, espanhol | inglês |
| Sem confirmação, é desfeito em | 3 minutos, e a página confirma sozinha | 60 segundos, e quem confirma é você |
| Escolha quando | você está à mesa com um notebook | não há outro computador, ou você usa uma tela remota (IPMI, máquina virtual) |

Os dois perguntam o mesmo e terminam no mesmo firewall.

![Seis passos de uma máquina vazia até o firewall](../diagrams/pt-BR/setup.png)

## Antes de começar

- Uma máquina só para ele (amd64), com 2 GB de memória e um disco de 8 GB ou mais. **Tudo nesse disco é apagado.** Para uma rede de verdade, veja [qual máquina usar](../hardware.md) (em inglês).
- Duas placas de rede: uma para dentro, outra para o cabo do provedor. Com uma só, ele instala, mas nada passa por ele.
- Um pendrive de 1 GB ou mais. Tudo nele também se perde.
- Se o provedor lhe deu um **endereço fixo**: o endereço com a máscara, o gateway e os servidores de nomes, anotados.
- Um endereço para o firewall do lado de dentro, como `192.168.100.1/24`. Se um dia você for unir escritórios por VPN, não use `192.168.0.0/24` nem `192.168.1.0/24`: todo mundo tem essas.

**Ligue os cabos** assim. Até a configuração terminar, a máquina não tem endereço nem porta aberta, então o cabo do provedor pode ficar ligado desde o início.

```text
  modem ou roteador do provedor ──── [placa externa]  BrickGate  [placa interna] ──── switch, ou direto o seu computador
```

## 1. Fazer o pendrive

Baixe o arquivo `brickgate-VERSÃO-amd64.iso` e o `.sha256` dele na [última versão](https://github.com/jniltinho/brickgate/releases/latest). No Linux:

```bash
sha256sum -c brickgate-VERSÃO-amd64.sha256
lsblk -d -o NAME,SIZE,MODEL,TRAN
sudo dd if=brickgate-VERSÃO-amd64.iso of=/dev/sdX bs=4M conv=fsync status=progress
```

`/dev/sdX` é o pendrive na lista do `lsblk`: confira duas vezes, porque o nome errado apaga outro disco. No Windows, um programa como o Rufus ou o balenaEtcher grava o mesmo arquivo;
no Rufus, escolha o modo *Imagem DD*.

**Numa máquina virtual** não há pendrive: ponha o arquivo no leitor de DVD virtual. Dê à máquina duas placas de rede, o tipo Linux / Debian 64 bits e 2 GB de memória.

## 2. Instalar

Inicie a máquina pelo pendrive. Funciona com BIOS e com UEFI, também com Secure Boot.

### O menu

![O menu do instalador, com Graphical install marcado](../screenshots/install-1-menu.png)

*Graphical install* (instalação gráfica) já está marcado: tecle Enter. Se ninguém teclar nada, o instalador começa com voz, para quem não enxerga a tela; sozinho, ele não apaga nada.
Depois use o mouse, ou as setas, *Tab* e Enter.

### Idioma, localização e teclado

![A lista de idiomas](../screenshots/install-2-language.png)

Escolha *Portuguese (Brazil)*, e o instalador continua em português; as imagens daqui estão em inglês, na mesma ordem. As telas do BrickGate na máquina ficam em
inglês, e o console no navegador tem um idioma próprio.

![A lista de países](../screenshots/install-3-location.png)

O país define o fuso horário.

![A lista de teclados](../screenshots/install-4-keyboard.png)

Escolha o teclado que está mesmo na sua frente (*Brazilian*, para o ABNT2): você vai digitar uma senha com ele.

### A senha do root

![A senha do root, digitada duas vezes](../screenshots/install-5-password.png)

É a conta da própria máquina, para a tela e para o [menu](#4-o-menu-na-máquina). **Não** é a do console no navegador, que vem depois.

> **Não deixe em branco**, embora a página diga que pode. Ela fala de outro usuário que teria os direitos, e este instalador não cria nenhum:
> ninguém conseguiria entrar na máquina.

### Fuso horário

![O fuso horário](../screenshots/install-6-time-zone.png)

Só é perguntado para países com mais de um.

### O disco

![A pergunta se pode gravar no disco, com Yes escolhido](../screenshots/install-7-disk.png)

Com mais de um disco, antes é perguntado qual usar. Depois esta página mostra o que será gravado. ***No* (não) vem marcado: escolha *Yes* (sim) e continue.**
**Daqui em diante o disco é apagado**; até aqui nada foi tocado, e você poderia desligar a máquina.

![Os pacotes sendo copiados](../screenshots/install-8-copying.png)

A cópia leva alguns minutos e não precisa de rede.

### Carregador de inicialização (só com BIOS)

![O dispositivo do carregador, com o disco escolhido](../screenshots/install-9-boot-loader.png)

Uma máquina com UEFI não pergunta isto. Com BIOS, vem marcado *Enter device manually* (informar à mão), e não é o que você quer: **escolha o disco**, como `/dev/sda`.

A máquina então reinicia sozinha. Tire o pendrive.

### A primeira pergunta do BrickGate

![Onde você quer configurar, com o navegador escolhido](../screenshots/install-screen-0-browser.png)

Aqui os caminhos se separam: Enter para [o navegador](#3a-configurar-no-navegador), ou seta para baixo e Enter para [esta tela](#3b-configurar-na-tela-da-máquina).

Em máquinas virtuais podem aparecer, no meio dos textos, linhas como `[ 3.744975] vmwgfx ... ERROR` ou `systemd-ssh-generator ... Failed`. São do Debian, e não importam.

## 3a. Configurar no navegador

### Na máquina: a placa e o código

![A placa onde está o computador com o navegador, e o endereço do firewall](../screenshots/install-browser-1-card.png)

Escolha a placa **de dentro**, onde está o seu computador, e o endereço do firewall nela. **A placa marcada é só uma sugestão.** A lista diz quais têm cabo (*cable*). Não sabe
qual é qual? Tire um cabo, tecle *Ctrl+C* para recomeçar e veja qual placa diz *no cable*.

![O endereço, o código de configuração e a impressão digital do certificado](../screenshots/install-browser-2-code.png)

Deixe esta tela ligada. Nela está o que o navegador vai pedir:

- **Address**: abra este endereço no navegador, com `https://`;
- **Setup code**: o código, que vale para um navegador e por uma hora. Enter faz um novo e encerra a sessão do antigo;
- **Certificate**: a impressão digital, para comparar.

Ligue o seu computador a essa placa. Ele recebe um endereço sozinho. Se outra máquina nesse cabo já dá endereços, o BrickGate não dá, e a tela diz de qual rede o seu computador
precisa ter um endereço.

**O navegador avisa que não conhece o certificado.** É o esperado: o firewall acabou de criá-lo. Abra os detalhes do certificado no navegador, compare a impressão digital SHA-256 com a
da tela e só continue se forem iguais.

Nas imagens abaixo, a máquina tem outros nomes de placa e o endereço `10.0.0.1`; a sua mostra os dela.

### Etapa 1: o código

![A primeira página do assistente pede o código](../screenshots/pt-BR/install-web-1-code.png)

Digite o código que está na tela e escolha o idioma.

### Etapa 2: o administrador

![Usuário, senha, nome do firewall e fuso horário](../screenshots/pt-BR/install-web-2-administrator.png)

Esta é a conta do **console**. A senha tem pelo menos 10 caracteres; os botões do campo criam uma, mostram e copiam. Guarde-a no seu gerenciador de senhas.

### Etapa 3: a Internet

![Endereço externo: automático, fixo ou agora não](../screenshots/pt-BR/install-web-3-internet.png)

| Escolha | Quando |
|---|---|
| *Automático (DHCP)* | o cabo vai para um roteador ou modem que dá endereços. É o mais comum |
| *Com endereço fixo* | o provedor lhe deu um endereço, um gateway e servidores de nomes: aparecem os campos para eles |
| *Agora não* | você quer só o lado de dentro por enquanto, e adiciona a placa externa depois no console |

*Placa de rede* é a que tem o cabo do provedor.

### Etapa 4: a rede interna

![DHCP e DNS para os computadores de dentro](../screenshots/pt-BR/install-web-4-inside.png)

- **Dar endereços aos computadores (DHCP)**: deixe ligado se nada mais faz isso. Só pode haver um servidor DHCP numa rede: desligue antes o do roteador antigo.
  Guarde endereços fora da faixa para servidores, impressoras e switches.
- **Responder às consultas de nomes deles (DNS)**: deixe ligado, a não ser que você tenha um servidor de nomes interno.

### Etapa 5: o que pode sair

![Páginas da web, tudo ou nada](../screenshots/pt-BR/install-web-5-access.png)

*Páginas da web* é um bom começo: os computadores navegam, e o resto espera uma regra sua. Seja qual for a escolha, nada **entra** da Internet.

### Etapa 6: a revisão

![Cada resposta, com um link para alterá-la](../screenshots/pt-BR/install-web-6-review.png)

Nada mudou até aqui. Leia, use *Alterar* onde algo estiver errado e clique em **Configurar**.

![A página enquanto o firewall é configurado](../screenshots/pt-BR/install-web-7-applying.png)

Não feche a página. Ela precisa alcançar o firewall de novo e confirmar; se não conseguir em três minutos, tudo é desfeito, a página ou a tela diz o motivo, e você corrige a resposta.

### Pronto

![O firewall está pronto, com o endereço do console](../screenshots/pt-BR/install-web-8-ready.png)

Clique em *Ir para a entrada* e entre com a conta da etapa 2. Continue em [está funcionando?](#5-está-funcionando)

## 3b. Configurar na tela da máquina

![Onde você quer configurar, com esta tela escolhida](../screenshots/install-screen-0-here.png)

Escolha *Here, at this screen*. As etapas ficam à esquerda, e as perguntas, à direita.

| Tecla | Faz |
|---|---|
| setas | escolhem numa lista |
| *Enter* | próximo campo e, depois do último, próxima página |
| *Tab*, *Shift+Tab* | próximo campo, campo anterior |
| *Esc* | página anterior, com o que você digitou ainda lá |
| *Ctrl+C* | recomeça; nada foi alterado |

### 1. Rede interna (*Internal network*)

![A placa de dentro e o endereço dela](../screenshots/install-screen-1-internal.png)

A placa onde estão os seus computadores, e o endereço do firewall nela. **Olhe a placa marcada**: é uma sugestão e, com cabo nas duas, pode ser a do provedor.

### 2. DHCP e DNS

![Os endereços para os computadores, e o DNS](../screenshots/install-screen-2-dhcp.png)

A faixa que o firewall dá aos computadores; `-` não dá nenhum. A segunda pergunta é se ele responde às consultas de nomes (DNS).

Se aparecer esta página no lugar, outro servidor DHCP respondeu naquele cabo:

![Outro servidor já dá endereços ali](../screenshots/install-screen-other-dhcp.png)

Ou é o roteador antigo, que você desliga, ou **você escolheu a placa do provedor como interna**: *Esc*, e escolha a outra.

### 3. Internet

![A placa externa, e como ela recebe o endereço](../screenshots/install-screen-3-internet.png)

*By DHCP* é o mais comum. Com *It is fixed* (é fixo), uma página a mais pede o endereço com a máscara, como `203.0.113.2/24`, e o gateway.

### 4. Servidores de nomes (*Name servers*)

![Os servidores de nomes](../screenshots/install-screen-4-names.png)

`-` usa os que o provedor informa por DHCP. Com endereço fixo, escreva os do provedor, separados por vírgula.

### 5. O que pode sair (*What may go out*)

![Web e DNS, tudo, ou nada](../screenshots/install-screen-5-out.png)

*Web and DNS* é um bom começo; *Everything* é tudo, e *Nothing until there are rules*, nada até haver regras. Nada entra de fora, seja qual for a escolha.

### 6. Acesso (*Access*)

![Quem alcança o console, e o SSH](../screenshots/install-screen-6-access.png)

A rede cujos computadores podem abrir o console: a interna já vem sugerida. O SSH fica fechado com `-`; dá para abrir depois no console.

### 7. Administrador (*Administrator*)

![Nome e senha do administrador](../screenshots/install-screen-7-administrator.png)

A conta do **console** no navegador, não o `root` da máquina. A senha tem pelo menos 10 caracteres.

### 8. Revisão (*Review*)

![Tudo o que será configurado](../screenshots/install-screen-8-review.png)

Nada mudou até aqui. *Esc* volta para corrigir; *Yes, use it* aplica.

![A pergunta se é para manter](../screenshots/install-screen-9-keep.png)

**Digite `yes` em até 60 segundos**, ou tecle Enter, que vale o mesmo. Sem resposta, tudo volta a ser como era, e a configuração recomeça.

### Pronto

![O endereço do console, acima do login](../screenshots/install-screen-10-ready.png)

A tela agora mostra o endereço do console e a impressão digital do certificado. Num computador da rede interna, abra esse endereço, compare o
[certificado](#na-máquina-a-placa-e-o-código) e entre com a conta da página 7.

## 4. O menu na máquina

Entre na tela como `root`, com a senha do instalador:

![O menu da máquina](../screenshots/install-menu.png)

Ele é para o dia em que o navegador não alcança o firewall: **2** muda um endereço, **3** dá uma senha nova, **14** diz quem alcança o console, **4** começa do zero.
Veja [Recuperação](../recovery.md#the-menu-at-the-machine) (em inglês).

## 5. Está funcionando?

Num computador de dentro:

1. Ele recebeu um endereço da faixa, e o gateway dele é o firewall.
2. Uma página da Internet abre.
3. O console abre em `https://ENDEREÇO:4444`, e o painel mostra as duas placas com cabo.

Depois, nesta ordem:

- *Gerenciamento › Atualizações do sistema*: instale o que estiver esperando.
- *Gerenciamento › Backup e restauração*: faça o primeiro backup e guarde-o **fora** do firewall.
- [O firewall de um escritório](office-firewall.md): as regras de costume, visitantes, um servidor publicado.
- [Mensagens por e-mail](../notifications.md) (em inglês): seja avisado quando algo falhar.

## Quando algo não funciona

| Você vê | Faça |
|---|---|
| a máquina não inicia pelo pendrive | escolha o pendrive no menu de inicialização da máquina (em geral F12, F11 ou Esc) e confira a soma do arquivo |
| depois da instalação, o instalador começa de novo | tire o pendrive, ou ponha o disco em primeiro na ordem de inicialização |
| o computador não recebe endereço | confira a placa e o cabo; peça o endereço de novo (tire e ponha o cabo). A tela diz se o BrickGate dá endereços ali |
| o navegador não abre o endereço | digite `https://` e a porta `:4444`; o computador precisa estar no cabo da placa interna |
| o código é recusado | ele vale uma hora e um navegador: Enter na tela faz um novo |
| o endereço externo está dentro da rede interna | o roteador do provedor usa a mesma rede que você escolheu para dentro. Escolha outro endereço interno, como `192.168.100.1/24` |
| tudo voltou a ser como era | o navegador, ou você, não confirmou a tempo. Nada se perdeu: faça de novo |
| faltou energia no meio | antes da confirmação, a configuração é oferecida de novo. Depois dela, o firewall inicia com o que você configurou |
| os computadores têm endereço, mas nenhuma página abre | a placa externa está sem endereço ou sem cabo (*Interfaces e roteamento*), ou a etapa 5 ficou em *Nada* |
| você perdeu a senha do console | o [menu](#4-o-menu-na-máquina), número 3 |

Num Debian 13 que já existe, instale [o pacote](../installation.md) (em inglês) e rode `sudo brickgate setup`: é a mesma configuração [da tela da máquina](#3b-configurar-na-tela-da-máquina).
Como a imagem é feita e testada está em [The installer image](../iso.md) (em inglês).
