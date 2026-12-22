package main

/*
#include <stdlib.h>
#include "native_darwin.h"
*/
import "C"

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
	"unsafe"
)

// Histórico da área de transferência: texto e imagem, só na memória, nada vai pro disco.

const (
	clipboardMax     = 10
	clipboardTextMax = 2000
	clipboardPoll    = 600 * time.Millisecond
	clipImageMax     = 2400 // lado maior guardado (px): imagens de tela retina não estouram a memória
	clipThumbMax     = 680  // lado maior da miniatura: cartão e prévia de 340 px em tela retina
)

type ClipItem struct {
	ID    int64  `json:"id"`
	Text  string `json:"text"`
	Image string `json:"image,omitempty"` // miniatura como data URL; vazio para texto
}

// clipEntry guarda o item e, para imagem, o PNG completo que volta à área de transferência.
type clipEntry struct {
	ClipItem
	key string
	png []byte
}

type clipboardHistory struct {
	mu     sync.Mutex
	items  []clipEntry
	nextID int64
	skip   atomic.Int64 // contador da cópia feita pelo próprio app: não reentra no histórico
}

// add põe texto no topo; repetido sobe em vez de duplicar. Devolve a lista nova.
func (h *clipboardHistory) add(text string) []ClipItem {
	if utf8.RuneCountInString(text) > clipboardTextMax {
		text = string([]rune(text)[:clipboardTextMax])
	}
	return h.push(clipEntry{ClipItem: ClipItem{Text: text}, key: "t:" + text})
}

func pngDataURL(png []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

func (h *clipboardHistory) addImage(png, thumb []byte) []ClipItem {
	sum := sha256.Sum256(png)
	return h.push(clipEntry{
		ClipItem: ClipItem{Image: pngDataURL(thumb)},
		key:      "i:" + hex.EncodeToString(sum[:]),
		png:      png,
	})
}

func (h *clipboardHistory) push(e clipEntry) []ClipItem {
	h.mu.Lock()
	defer h.mu.Unlock()
	// repetido mantém o ID: a tela move a mesma linha em vez de trocar por outra
	if i := slices.IndexFunc(h.items, func(i clipEntry) bool { return i.key == e.key }); i >= 0 {
		e.ID = h.items[i].ID
		h.items = slices.Delete(h.items, i, i+1)
	} else {
		h.nextID++
		e.ID = h.nextID
	}
	h.items = append([]clipEntry{e}, h.items...)
	if len(h.items) > clipboardMax {
		h.items = h.items[:clipboardMax]
	}
	return h.listLocked()
}

func (h *clipboardHistory) listLocked() []ClipItem {
	out := make([]ClipItem, len(h.items))
	for i, e := range h.items {
		out[i] = e.ClipItem
	}
	return out
}

// list nunca devolve nil: o frontend espera uma lista, e nil vira null no JSON.
func (h *clipboardHistory) list() []ClipItem {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.listLocked()
}

func (h *clipboardHistory) find(id int64) (clipEntry, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	i := slices.IndexFunc(h.items, func(e clipEntry) bool { return e.ID == id })
	if i < 0 {
		return clipEntry{}, false
	}
	return h.items[i], true
}

func (h *clipboardHistory) remove(id int64) []ClipItem {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.items = slices.DeleteFunc(h.items, func(e clipEntry) bool { return e.ID == id })
	return h.listLocked()
}

func (h *clipboardHistory) clear() {
	h.mu.Lock()
	h.items = nil
	h.mu.Unlock()
}

// watchClipboard compara só o contador a cada ciclo e lê o conteúdo quando ele muda. Desligado, esvazia o histórico.
func (a *App) watchClipboard() {
	var last C.longlong = -1
	for range time.Tick(clipboardPoll) {
		if !a.currentSettings().ShowClipboard {
			if last != -1 {
				last = -1
				a.clip.clear()
				a.app.Event.Emit("clipboard://changed", []ClipItem{})
			}
			continue
		}
		count := C.dlClipboardCount()
		if last == -1 {
			last = count // o que já estava copiado antes de ligar não entra
			continue
		}
		if count == last {
			continue
		}
		last = count
		if int64(count) == a.clip.skip.Load() {
			continue
		}
		// texto tem prioridade: copiar de uma página ou planilha traz texto e imagem juntos
		if raw := C.dlClipboardText(); raw != nil {
			text := C.GoString(raw)
			C.free(unsafe.Pointer(raw))
			if strings.TrimSpace(text) != "" {
				a.app.Event.Emit("clipboard://changed", a.clip.add(text))
				continue
			}
		}
		if png, thumb := clipboardImage(); png != nil {
			a.app.Event.Emit("clipboard://changed", a.clip.addImage(png, thumb))
		}
	}
}

// clipboardImage lê a imagem copiada: o PNG completo (reduzido ao limite) e a miniatura.
func clipboardImage() (png, thumb []byte) {
	read := func(maxDim int) []byte {
		var n C.size_t
		p := C.dlClipboardImage(C.int(maxDim), &n)
		if p == nil {
			return nil
		}
		defer C.free(p)
		return C.GoBytes(p, C.int(n))
	}
	if png = read(clipImageMax); png == nil {
		return nil, nil
	}
	return png, read(clipThumbMax)
}

func (a *App) ClipboardList() []ClipItem { return a.clip.list() }

func (a *App) ClipboardCopy(id int64) {
	e, ok := a.clip.find(id)
	switch {
	case !ok:
	case e.png != nil:
		a.clip.skip.Store(int64(C.dlClipboardSetPNG(unsafe.Pointer(&e.png[0]), C.size_t(len(e.png)))))
	default:
		a.app.Clipboard.SetText(e.Text)
	}
}

// ClipboardImage devolve a imagem completa como data URL; vazio se o item saiu do histórico.
func (a *App) ClipboardImage(id int64) string {
	e, ok := a.clip.find(id)
	if !ok || e.png == nil {
		return ""
	}
	return pngDataURL(e.png)
}

func (a *App) ClipboardRemove(id int64) {
	a.app.Event.Emit("clipboard://changed", a.clip.remove(id))
}

func (a *App) ClipboardClear() {
	a.clip.clear()
	a.app.Event.Emit("clipboard://changed", []ClipItem{})
}
