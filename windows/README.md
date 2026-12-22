# Dynamic Lite para Windows (Go + Wails v3)

Reescrita da versão anterior em Rust e Tauri (no histórico do git, commit `f929226`).

```bash
wails3 dev                                      # desenvolvimento, no Windows
wails3 task windows:build ARCH=amd64            # bin/dynamic-lite.exe (também compila no macOS)
wails3 task windows:package ARCH=amd64          # instalador NSIS
go test -tags private_mac_apis ./... && (cd frontend && bun test)
GOOS=windows go vet ./...                       # checa o código nativo fora do Windows
```

Usa o identificador `com.rafael.dynamic-lite.windows.dev` e pasta de ajustes própria, para não tocar no app
instalado. Não usa C (`CGO_ENABLED=0`).

## Portado, mas ainda não rodou num Windows

Nada foi executado num Windows: o código compila e a lógica portátil tem teste. Conferir no app aberto:

- janela: posição, fundo transparente, mouse atravessando fora da Island, fora da barra de tarefas e Alt+Tab
- várias telas, DPI diferente de 100% e "Tamanho da Island" acima e abaixo de 100%
- Spotify (faixa, capa, posição, controles, volume) e mídia de navegador
- equalizer (áudio do sistema e troca de dispositivo de saída)
- bateria Bluetooth, sons, arrastar e colar arquivos, uso do Claude, bandeja, iniciar com o Windows
- conversor de áudio (ADR 0013): abrir MP3, M4A, OGG e gravar MP3 usam o Media Foundation; o teste roda no CI
- histórico da área de transferência (copiar texto e imagem, e colar de volta a imagem), clima e lembretes repetidos

## Falta

- Avisos de mensagens (WhatsApp, Discord): o Windows só entrega notificações a app com identidade de pacote
- Clima: botão "Usar minha localização" (a cidade é escolhida pela busca)
- Estilo Vidro (Liquid Glass é do macOS)
- Bateria Bluetooth usa outra API que a versão anterior: aparelho LE pareado e desligado não aparece na lista
- Agenda do Calendário: sem API para app sem identidade de pacote, como na versão anterior (só lembretes)
- Trocar o identificador
- Release: o merge na `main` publica `.dmg`, instalador do Windows e `latest.json` assinado (`version:<v>` no
  comentário confiável). Nunca rodou de ponta a ponta: a primeira release é o teste
- Antes de ligar o atualizador: a versão precisa continuar a linha do app anterior, e o instalador silencioso
  precisa reabrir o app
