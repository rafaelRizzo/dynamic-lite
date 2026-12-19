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

## Falta

- Conversor de áudio: o macOS decodifica com o `afconvert` (não existe no Windows; a versão anterior usava
  symphonia) e codifica com LAME e libgsm, em C. O botão fica escondido
- Bateria Bluetooth usa outra API que a versão anterior: aparelho LE pareado e desligado não aparece na lista
- Agenda do Calendário: sem API para app sem identidade de pacote, como na versão anterior (só lembretes)
- Trocar o identificador
- A etiqueta `beta-v0.16.0` publica um pré-lançamento de teste, sem atualização automática. Falta a release
  estável: assinar com `version:<v>` no comentário confiável e publicar o `latest.json` com as entradas
  `darwin-aarch64` e `windows-x86_64` (instalador NSIS), e liberar a etiqueta no ambiente `release` do GitHub
- Antes de ligar o atualizador: a versão precisa continuar a linha do app anterior, e o instalador silencioso
  precisa reabrir o app
