<p align="center"><img src="mac/build/appicon.png" width="128" alt="Ícone do Dynamic Lite"></p>

# Dynamic Lite

[![Release](https://img.shields.io/github/v/release/rafaelRizzo/dynamic-lite?style=flat-square&label=release&color=2EA44F&labelColor=2EA44F&logo=github&logoColor=white)](https://github.com/rafaelRizzo/dynamic-lite/releases/latest)
![macOS 12+](https://img.shields.io/badge/macOS_12%2B-000000?style=flat-square&logo=apple&logoColor=white)
![Liquid Glass](https://img.shields.io/badge/Liquid_Glass_macOS_26%2B-8E8E93?style=flat-square&logo=apple&logoColor=white)

![Go](https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white)
![Wails 3](https://img.shields.io/badge/Wails_3-DF0000?style=flat-square&logo=wails&logoColor=white)
![React 19](https://img.shields.io/badge/React_19-61DAFB?style=flat-square&logo=react&logoColor=black)
![TypeScript 7](https://img.shields.io/badge/TypeScript_7-3178C6?style=flat-square&logo=typescript&logoColor=white)
![Vite 8](https://img.shields.io/badge/Vite_8-646CFF?style=flat-square&logo=vite&logoColor=white)
![Bun](https://img.shields.io/badge/Bun-000000?style=flat-square&logo=bun&logoColor=white)
![Spotify](https://img.shields.io/badge/Spotify-1DB954?style=flat-square&logo=spotify&logoColor=white)
[![Licença MIT](https://img.shields.io/badge/Licen%C3%A7a-MIT-F7DF1E?style=flat-square&logoColor=black)](LICENSE)

Dynamic Island para macOS: uma forma "líquida" que vive no notch e vira player do Spotify.

> Inspirado no **Alcove**. Este é um projeto independente e open source, feito como uma alternativa livre. Não tem relação com o Alcove nem com seus criadores e não tem nenhuma intenção de prejudicá-los.

**Compacta**: tocando, capa à esquerda e equalizer à direita do notch.

![Island compacta no notch, com capa à esquerda e equalizer à direita](docs/screenshots/compact.png)

**Aberta**: mouse em cima, com progresso, controles e volume.

![Island aberta com capa, faixa, progresso, controles e volume](docs/screenshots/expanded.png)

## Instalar

Baixe o instalador da versão mais recente em [Releases](https://github.com/rafaelRizzo/dynamic-lite/releases/latest). Os apps instalados recebem as atualizações pelo próprio app. Precisa do Spotify desktop instalado.

### macOS

1. Baixe o `.dmg`. Só Apple Silicon (M1 ou mais novo), macOS 12 ou mais novo.
2. Abra o `.dmg` e arraste **Dynamic Lite** pra **Aplicativos**. Não abra o app de dentro do `.dmg`: copie antes.
3. O app não é assinado pela Apple. Na primeira vez, rode no Terminal:
   ```bash
   xattr -cr "/Applications/Dynamic Lite.app"
   ```
   Ou tente abrir uma vez, vá em Ajustes do Sistema → Privacidade e Segurança e clique **Abrir Mesmo Assim** no aviso do Dynamic Lite.
4. Abra o app e aceite o pedido de **Automação → Spotify**.
5. Ao dar play, aceite o pedido de **gravação de áudio do sistema** (macOS 14.2+): o equalizer passa a seguir a música. Negando, ele só anima em loop.

### Windows

1. Baixe o `-setup.exe` (Windows 10 ou 11, 64 bits) e execute.
2. O instalador não é assinado: se o SmartScreen avisar, clique em **Mais informações** e **Executar assim mesmo**.

No Windows não há avisos de mensagens, Agenda do Calendário, localização no clima nem o estilo Vidro (ver [`windows/`](windows/README.md)).

## Permissões

O macOS pergunta cada uma na hora em que o recurso é usado. Só a de Automação é necessária pra música; as outras liberam recursos opcionais, e negar uma só desliga o recurso dela.

| Permissão | Pra quê | Obrigatória | Onde ajustar |
|---|---|---|---|
| Automação → Spotify | Ler e controlar a música tocando | Sim | Privacidade e Segurança → Automação |
| Gravação de áudio do sistema (macOS 14.2+) | Equalizer seguir a música; negando, ele anima em loop | Não | Privacidade e Segurança → Gravação de Tela e Áudio do Sistema |
| Calendários | Aba da agenda e aviso antes dos eventos | Não | Privacidade e Segurança → Calendários |
| Acesso Total ao Disco | Ler as notificações do WhatsApp e do Discord pra avisar mensagens na Island. Desligado por padrão | Não | Privacidade e Segurança → Acesso Total ao Disco |
| Serviços de Localização | Só no botão "Usar minha localização" do clima; dá pra buscar a cidade pelo nome | Não | Privacidade e Segurança → Serviços de Localização |
| Keychain | Ler o token do Claude Code pra consultar o limite do plano; negando, o app lê o arquivo do statusline | Não | Diálogo do Keychain (**Sempre Permitir** evita perguntar de novo) |

Também usa a internet: GitHub (atualizações), `api.anthropic.com` (limite do Claude Code, desligável nos Ajustes) e `open-meteo.com` (clima, só com a aba ligada; vai só a posição aproximada da cidade). O app é assinado com um certificado próprio, não pela Apple, então as permissões sobrevivem às atualizações (ver [Assinatura](#assinatura)). Na primeira atualização depois dessa mudança o macOS ainda pede tudo uma última vez.

## Usar

| Estado | Quando | Mostra |
|---|---|---|
| Parada | nada tocando | só o notch, invisível |
| Compacta | Spotify tocando | capa à esquerda, equalizer à direita |
| Compacta | outro app tocando (opção **Seguir o áudio do sistema**, Spotify parado) | nota musical à esquerda, equalizer à direita |
| Aberta | mouse sobre a Island | capa, faixa, progresso, controles, aleatório, repetir e volume |

- **Clique na capa** (aberta): abre a faixa no Spotify.
- **Volume**: o botão ao lado do tempo abre um painel com mute.
- **Repetir**: um clique repete a playlist, outro repete só a faixa.
- **Pausado**: a Island volta ao tamanho do notch, mas abre no hover pra dar play.
- **Mac sem notch**: simula um notch no topo central da tela (ou some sem música, configurável).
- **Clique direito na Island** ou no ícone da menu bar: **Ajustes…** e **Sair**. Não tem ícone no Dock.
- Roda uma instância só: abrir o app de novo traz os Ajustes.

## Ajustes

Clique direito na Island → **Ajustes…**. Tudo vale na hora, sem reiniciar.

| Grupo | Ajuste | Opções |
|---|---|---|
| Aparência | Estilo do painel aberto | Preto, Translúcido (opacidade 60-100%), Vidro (Liquid Glass, macOS 26+), Capa |
| | Cor de destaque | Da capa, Branca |
| | Estilo do equalizer | Barras, ou um GIF seu (até 50 MB, tamanho 16-32 px, limitado à altura da Island). O GIF roda igual tocando ou pausado e fica em `equalizer.gif` na pasta de configuração |
| Áudio | Seguir o áudio do sistema | Desligado por padrão. Com o Spotify parado, qualquer app tocando (YouTube, Apple Music...) mostra equalizer e uma aba "Áudio"; em navegador (Chrome, Edge, Brave, Arc, Safari...) lê o título da aba de YouTube e afins, com miniatura no YouTube (pede Automação do navegador). Mantém o indicador de gravação de áudio enquanto algum app tiver áudio aberto |
| Comportamento | Abrir com | Passar o mouse (com atraso ajustável), Clique |
| | Toque no trackpad | Clique leve sentido no dedo ao abrir e fechar |
| Tela | Mostrar em | Automática (tela com notch), Principal, ou uma tela pelo nome |
| | Mesas | Todas, ou só a atual |
| | Esconder no Mission Control | Não cobre a barra de mesas no topo |
| | Esconder sem música | Só em telas sem notch |
| Abas extras | Clima | Cidade à sua escolha, temperatura e próximas 6 horas |
| | Área de transferência | Últimos 10 textos e imagens copiados, com prévia da imagem e opção de apagar, só na memória |
| | Mensagens | WhatsApp e Discord avisam na Island (precisa de Acesso Total ao Disco); dá pra esconder o texto |
| Atualizações | Verificar automaticamente | Ao abrir e uma vez por dia; botão "Verificar agora" |
| Sistema | Iniciar com o macOS | |
| | Ícone na menu bar | Sem ele, o acesso é pelo clique direito |

Sobre os estilos:

- A Island compacta é preta, pra fundir com o notch (exceto no estilo Capa).
- **Vidro**: o painel aberto vira Liquid Glass saindo do notch. Em macOS sem suporte, cai pro Translúcido.
- **Capa**: a Island compacta e o painel aberto ficam na cor da capa da música, com texto e controles claros ou escuros conforme o contraste.

Os ajustes ficam em `~/Library/Application Support/com.rafael.dynamic-lite/settings.json`. Pra voltar ao padrão, apague o arquivo e reabra o app.

## Atualizações

O app procura versão nova ao abrir, uma vez por dia e sempre que você abre os Ajustes. Quando encontra:

- Os Ajustes mostram **Atualizar pra X.Y.Z** no topo.
- O clique direito e o menu da menu bar ganham **Instalar atualização e reabrir**.
- Sem música tocando, a Island mostra um aviso com **Depois** e **Instalar e reabrir**.

A instalação baixa, substitui o app e reabre sozinha.

## Gerar o app você mesmo

O código fica em [`mac/`](mac/README.md) e [`windows/`](windows/README.md), cada um com seus requisitos e o que falta.

Requisitos no macOS: Xcode Command Line Tools, [Go](https://go.dev), [Bun](https://bun.sh), a CLI do Wails 3 (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`) e `brew install lame libgsm mpg123`.

```bash
git clone https://github.com/rafaelRizzo/dynamic-lite.git
cd dynamic-lite/mac
wails3 package   # gera bin/dynamic-lite.app
```

Para o Windows (compila também no macOS, sem as bibliotecas do brew):

```bash
cd dynamic-lite/windows
wails3 task windows:build ARCH=amd64   # gera bin/dynamic-lite.exe
```

## Assinatura

O macOS amarra cada permissão à identidade de assinatura do app. Com assinatura ad-hoc essa identidade é o hash do binário, que muda a cada build, e toda atualização pedia tudo de novo. A release usa um certificado autoassinado fixo (`Dynamic Lite Signing`): a identidade vira bundle id + certificado, igual em todo build. Não é Developer ID e não há notarização, então o `xattr -cr` da instalação continua necessário.

Pra assinar a release no seu fork (uma vez):

```bash
D=~/.dynamic-lite-signing && mkdir -p $D && cd $D
printf '[req]\ndistinguished_name=dn\nx509_extensions=v3\nprompt=no\n[dn]\nCN=Dynamic Lite Signing\n[v3]\nbasicConstraints=critical,CA:false\nkeyUsage=critical,digitalSignature\nextendedKeyUsage=critical,codeSigning\n' > openssl.cnf
/usr/bin/openssl req -x509 -newkey rsa:2048 -nodes -keyout key.pem -out cert.pem -days 3650 -config openssl.cnf
/usr/bin/openssl rand -base64 24 | tr -d '\n' > password.txt
/usr/bin/openssl pkcs12 -export -inkey key.pem -in cert.pem -out signing.p12 -passout file:password.txt
base64 -i signing.p12 | gh secret set SIGNING_CERT_P12 --env release
gh secret set SIGNING_CERT_PASSWORD --env release < password.txt
```

O build local (`wails3 package`) usa esse certificado quando ele está no Keychain. Para importar uma vez:

```bash
security import ~/.dynamic-lite-signing/signing.p12 -k ~/Library/Keychains/login.keychain-db -P "$(cat ~/.dynamic-lite-signing/password.txt)" -T /usr/bin/codesign
```

Guarde o `.p12` e a senha em lugar seguro: com outro certificado a identidade muda, e as permissões são pedidas de novo uma vez. Use o `/usr/bin/openssl` (LibreSSL); o OpenSSL 3 gera um `.p12` que o `security import` do macOS não lê.

## Problemas comuns

| Sintoma | Solução |
|---|---|
| Island não mostra a música | Ajustes do Sistema → Privacidade e Segurança → Automação → Dynamic Lite → ative **Spotify** |
| Negou a permissão sem querer | `tccutil reset AppleEvents com.rafael.dynamic-lite` e abra o app de novo |
| Agenda sem eventos | Ajustes do Sistema → Privacidade e Segurança → Calendários → ative **Dynamic Lite** |
| Equalizer não segue a música | Ajustes do Sistema → Privacidade e Segurança → Gravação de Tela e Áudio do Sistema → ative **Dynamic Lite** (ou `tccutil reset AudioCapture com.rafael.dynamic-lite`) |
| "não pode ser aberto" / "está danificado" | `xattr -cr "/Applications/Dynamic Lite.app"` |
| "não é compatível com este Mac" | Mac Intel: as Releases são só Apple Silicon, compile no próprio Mac (ver acima) |
| Island na tela errada | Ajustes → Tela → **Mostrar em** |
| Island cobrindo a barra de mesas | Ajustes → Tela → **Esconder no Mission Control** |

## Limitações

- Só Spotify. Outros players exigiriam uma API do sistema bloqueada pra apps de terceiros desde o macOS 15.4.
- Não dá pra curtir faixas: o Spotify não expõe isso pro app.
- Mensagens: só aparece o que o app (WhatsApp, Discord) manda como notificação, e não dá pra responder pela Island (o WhatsApp não aceita envio por outro app). Use **Esconder o texto** se não quiser o conteúdo na tela.
- Na Island compacta, ela pode cobrir itens da menu bar colados no notch.

## Licença

[MIT](LICENSE). Pode usar, modificar e distribuir, inclusive comercialmente, mantendo o aviso de copyright.
