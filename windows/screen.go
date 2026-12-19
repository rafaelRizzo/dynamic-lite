package main

import (
	"fmt"
	"strings"
)

// screenLabel é o nome mostrado nos Ajustes: `\\.\DISPLAY2` vira "Tela 2".
func screenLabel(name string, index int) string {
	if n, ok := strings.CutPrefix(name, `\\.\DISPLAY`); ok && n != "" {
		return "Tela " + n
	}
	if name == "" {
		return fmt.Sprintf("Tela %d", index+1)
	}
	return name
}
