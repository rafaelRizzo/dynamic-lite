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

var (
	clipboardSequence = user32.NewProc("GetClipboardSequenceNumber")
	emptyClipboard    = user32.NewProc("EmptyClipboard")
	setClipboardData  = user32.NewProc("SetClipboardData")
	formatAvailable   = user32.NewProc("IsClipboardFormatAvailable")
	globalAlloc       = kernel32.NewProc("GlobalAlloc")
	globalFree        = kernel32.NewProc("GlobalFree")
)

func clipboardCount() int64 {
	n, _, _ := clipboardSequence.Call()
	return int64(n)
}

func clipboardFormat(name string) uintptr {
	p, _ := windows.UTF16PtrFromString(name)
	id, _, _ := registerFormat.Call(uintptr(unsafe.Pointer(p)))
	return id
}

// clipboardContent devolve o texto copiado ou a imagem como PNG. Vazio se o app de origem marcou a cópia
// como fora de históricos (gerenciadores de senha).
// ok = false: outro programa está com a área de transferência aberta, tentar de novo.
func clipboardContent() (text string, image []byte, ok bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if opened, _, _ := openClipboard.Call(0); opened == 0 {
		return "", nil, false
	}
	defer closeClipboard.Call()
	if has, _, _ := formatAvailable.Call(clipboardFormat("ExcludeClipboardContentFromMonitorProcessing")); has != 0 {
		return "", nil, true
	}
	if h, _, _ := getClipboard.Call(clipboardFormat("CanIncludeInClipboardHistory")); h != 0 {
		if v := globalBytes(h); len(v) >= 4 && v[0]|v[1]|v[2]|v[3] == 0 {
			return "", nil, true
		}
	}
	if h, _, _ := getClipboard.Call(cfUnicodeText); h != 0 {
		raw := globalBytes(h)
		u := make([]uint16, len(raw)/2)
		for i := range u {
			u[i] = uint16(raw[2*i]) | uint16(raw[2*i+1])<<8
		}
		return windows.UTF16ToString(u), nil, true
	}
	if h, _, _ := getClipboard.Call(clipboardFormat("PNG")); h != 0 {
		return "", globalBytes(h), true
	}
	if h, _, _ := getClipboard.Call(cfDIB); h != 0 {
		return "", dibToPNG(globalBytes(h)), true
	}
	return "", nil, true
}

func putClipboard(format uintptr, data []byte) {
	if len(data) == 0 {
		return
	}
	const gmemMoveable = 2
	h, _, _ := globalAlloc.Call(gmemMoveable, uintptr(len(data)))
	if h == 0 {
		return
	}
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		globalFree.Call(h)
		return
	}
	moveMemory.Call(p, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	globalUnlock.Call(h)
	// aceito, o bloco passa a ser do Windows
	if ok, _, _ := setClipboardData.Call(format, h); ok == 0 {
		globalFree.Call(h)
	}
}

// setClipboardPNG copia a imagem (PNG e DIB) e devolve o contador da área de transferência depois da cópia.
func setClipboardPNG(png []byte) int64 {
	dib := pngToDIB(png)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// EmptyClipboard exige uma janela dona: sem ela o SetClipboardData falha
	owner := windows.GetForegroundWindow()
	if ok, _, _ := openClipboard.Call(uintptr(owner)); ok == 0 {
		return -1
	}
	emptyClipboard.Call()
	putClipboard(clipboardFormat("PNG"), png)
	putClipboard(cfDIB, dib)
	closeClipboard.Call()
	return clipboardCount()
}

const (
	cfDIB         = 8
	cfUnicodeText = 13
	cfHDrop       = 15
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
