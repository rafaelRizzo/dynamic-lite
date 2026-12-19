#include <stdbool.h>
#include <stdint.h>

// bundle ids dos processos (fora o próprio app) com saída de áudio aberta, um por linha; NULL se nenhum
char *dlOutputBundles(void);
char *dlAppName(const char *bundleID); // NULL se desconhecido; liberar com free

// Process Tap (macOS 14.2+): Spotify ou a mixagem do sistema. NULL sem suporte, permissão ou processo.
void *dlTapStart(bool system);
void dlTapStop(void *tap);
// 4 bandas 0-1 em `out`; devolve quantos blocos com som já chegaram
uint32_t dlTapLevels(void *tap, float out[4]);
