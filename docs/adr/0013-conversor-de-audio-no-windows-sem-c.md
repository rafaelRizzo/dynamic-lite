# Conversor de áudio no Windows sem C

No macOS o conversor usa `afconvert`, LAME e libgsm. No Windows o build roda sem C (`CGO_ENABLED=0`), o que permite gerar o `.exe` de qualquer máquina.

- **Decodificar e gravar MP3**: Media Foundation do Windows, chamado direto (COM). Lê MP3, M4A, AAC, FLAC, OGG e MKA conforme os codecs instalados. O Windows "N" precisa do Media Feature Pack.
- **GSM**: porte em Go da libgsm (`windows/gsm.go`). Conferido byte a byte com a original, na codificação e na decodificação.
- **WAV PCM, µ-law, A-law, mixagem e reamostragem**: Go.
- **MP3 só em 32, 44,1 e 48 kHz**: é o que o codificador do Windows aceita. Origem com taxa menor sobe para 32 kHz.
- **Taxa de bits**: o codificador recusa algumas combinações (192k em mono). O app usa a maior taxa aceita abaixo da pedida.
- **Descartado**: `braheezy/shine-mp3` (Go puro) gerou arquivo corrompido em cerca de metade das combinações de taxa e canais testadas.
- **Limite**: o código do Media Foundation só roda no Windows; o teste dele (`convert_windows_test.go`) roda no CI.
