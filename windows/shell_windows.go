package main

import (
	"os/exec"
	"runtime"
	"slices"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	openClipboard  = user32.NewProc("OpenClipboard")
	closeClipboard = user32.NewProc("CloseClipboard")
	getClipboard   = user32.NewProc("GetClipboardData")
	registerFormat = user32.NewProc("RegisterClipboardFormatW")
	dragQueryFile  = windows.NewLazySystemDLL("shell32.dll").NewProc("DragQueryFileW")
	kernel32       = windows.NewLazySystemDLL("kernel32.dll")
	globalLock     = kernel32.NewProc("GlobalLock")
	globalUnlock   = kernel32.NewProc("GlobalUnlock")
	globalSize     = kernel32.NewProc("GlobalSize")
	moveMemory     = kernel32.NewProc("RtlMoveMemory")
)

const (
	cfDIB   = 8
	cfHDrop = 15
)

// reveal abre o Explorer com o arquivo selecionado. A linha de comando é montada à mão porque o Explorer
// não aceita as aspas em volta de "/select,"; caminhos do Windows não podem conter aspas.
func reveal(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }() // o Explorer devolve código 1 mesmo quando dá certo
	return nil
}

// globalBytes copia o conteúdo de um HGLOBAL.
func globalBytes(handle uintptr) []byte {
	size, _, _ := globalSize.Call(handle)
	if size == 0 || size > 256<<20 {
		return nil
	}
	p, _, _ := globalLock.Call(handle)
	if p == 0 {
		return nil
	}
	defer globalUnlock.Call(handle)
	out := make([]byte, size)
	moveMemory.Call(uintptr(unsafe.Pointer(&out[0])), p, size)
	return out
}

// readClipboard devolve os arquivos copiados ou, sem eles, a imagem como PNG.
func readClipboard() (files []string, image []byte) {
	// a área de transferência pertence à thread que a abriu
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, _ := openClipboard.Call(0); ok == 0 {
		return nil, nil
	}
	defer closeClipboard.Call()
	if drop, _, _ := getClipboard.Call(cfHDrop); drop != 0 {
		n, _, _ := dragQueryFile.Call(drop, 0xffffffff, 0, 0)
		for i := range n {
			var name [32768]uint16
			dragQueryFile.Call(drop, i, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
			files = append(files, windows.UTF16ToString(name[:]))
		}
		return slices.DeleteFunc(files, func(f string) bool { return f == "" }), nil
	}
	// navegadores e a Ferramenta de Captura já publicam PNG, com transparência
	pngName, _ := windows.UTF16PtrFromString("PNG")
	if format, _, _ := registerFormat.Call(uintptr(unsafe.Pointer(pngName))); format != 0 {
		if h, _, _ := getClipboard.Call(format); h != 0 {
			return nil, globalBytes(h)
		}
	}
	if h, _, _ := getClipboard.Call(cfDIB); h != 0 {
		return nil, dibToPNG(globalBytes(h))
	}
	return nil, nil
}
