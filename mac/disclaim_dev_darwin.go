//go:build !production

package main

/*
#include <mach-o/dyld.h>
#include <crt_externs.h>
#include <spawn.h>
#include <stdint.h>
#include <stdlib.h>

extern int responsibility_spawnattrs_setdisclaim(posix_spawnattr_t *attrs, int disclaim);

// Aberto pelo terminal, o macOS cobra as permissões (Acessibilidade, Calendário...) do editor. Reexecuta o
// próprio binário, no mesmo processo, como responsável por si. API privada: só no build de desenvolvimento.
static void dlOwnPermissions(void) {
	char path[4096];
	uint32_t size = sizeof(path);
	if (getenv("DL_DISCLAIMED") || _NSGetExecutablePath(path, &size) != 0) return;
	setenv("DL_DISCLAIMED", "1", 1);
	posix_spawnattr_t attrs;
	if (posix_spawnattr_init(&attrs) != 0) return;
	if (posix_spawnattr_setflags(&attrs, POSIX_SPAWN_SETEXEC) == 0 &&
	    responsibility_spawnattrs_setdisclaim(&attrs, 1) == 0) {
		posix_spawn(NULL, path, NULL, &attrs, *_NSGetArgv(), *_NSGetEnviron());
	}
	posix_spawnattr_destroy(&attrs); // só chega aqui se falhar: segue sem reexecutar
}
*/
import "C"

func init() { C.dlOwnPermissions() }
