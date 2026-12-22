# Dynamic Lite para macOS (Go + Wails v3)

Reescrita da versão anterior em Rust e Tauri (no histórico do git, commit `f929226`).

```bash
wails3 dev                  # desenvolvimento, recarrega ao salvar
wails3 package              # gera bin/dynamic-lite.app
go test -tags private_mac_apis ./... && (cd frontend && bun test)
```

Usa o identificador `com.rafael.dynamic-lite.dev` e pasta de ajustes própria, para não tocar no app instalado.

Precisa de `brew install go lame libgsm mpg123` e da CLI `wails3`.

## Portado

Todas as telas e funções do app anterior no macOS. Ainda sem conferência no app rodando: vidro, equalizer ao
vivo, áudio do sistema, arrastar e colar arquivos, conversor, permissão do Calendário, GIF do
equalizer, iniciar com o macOS e a instalação de uma atualização.

Também sem conferência: lembretes repetidos, aba de clima, histórico da área de transferência e avisos de mensagens (WhatsApp e Discord). Essas quatro ainda não existem no `windows/`.

O gesto de 3 dedos para trocar de aba (ADR 0009) saiu desta versão: não pede mais Acessibilidade.

Os builds assinam com o certificado "Dynamic Lite Signing" quando ele está no Keychain, e o macOS mantém as
permissões entre compilações. Sem ele saem ad-hoc.

O atualizador lê o mesmo `latest.json` e a mesma assinatura do app anterior, mas fica desligado enquanto o
identificador terminar em `.dev`.

## Falta

- Trocar o identificador
- Release: o merge na `main` publica `.dmg`, instalador do Windows e `latest.json` assinado (`version:<v>` no
  comentário confiável). Nunca rodou de ponta a ponta: a primeira release é o teste
- Antes de ligar o atualizador: a versão (hoje 0.1.0) precisa continuar a linha do app anterior (acima de
  0.15.3), senão o app em Go oferece "atualizar" de volta pro antigo e o antigo nunca recebe o novo
- A release precisa assinar com `version:<v>` no comentário confiável, como o Tauri faz: sem isso o app recusa
- Compilar a mpg123 (e conferir lame e libgsm) para macOS antigos: a do Homebrew é feita só para o macOS atual
- Definir o macOS mínimo (o Go 1.27 pode exigir o 13; o app declara 12.0)
