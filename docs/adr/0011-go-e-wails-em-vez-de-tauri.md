# Go e Wails v3 em vez de Tauri

Substitui a ADR 0001. O app será reescrito em Go com Wails v3 porque desenvolver com Rust e Tauri ficou pesado: compilação e empacotamento lentos e trabalhosos (a pasta `src-tauri/target` chegou a 3,2 GB). A UI em React é mantida e só a ponte com o código nativo muda. macOS e Windows continuam suportados como apps separados (`mac/` e `windows/`), com o macOS primeiro, e todas as funções são portadas. O código em Rust foi removido em 2026-12-19; para consultar, está no histórico do git (commit `f929226`, pasta `_old/`).

- O ganho esperado é no desenvolvimento, não em memória: o Wails usa a mesma webview do sistema.
- O que depende de API nativa (Process Tap, EventKit, vidro, MultitouchSupport, event tap) passa a ser Objective-C/C chamado por cgo.
- A transparência da webview no macOS exige a opção de compilação `private_mac_apis`.
