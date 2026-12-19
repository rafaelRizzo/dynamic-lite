package main

/*
#include <stdlib.h>
#include "native_darwin.h"
*/
import "C"

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Prateleira: o que entra na aba Arquivos fica copiado numa pasta do app até ser removido.

type stored struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Stored  string  `json:"stored"` // nome do arquivo dentro da prateleira
	Size    int64   `json:"size"`
	Kind    string  `json:"kind"` // audio, image, file
	AddedAt int64   `json:"addedAt"`
	Origin  *string `json:"origin"`
}

type ShelfItem struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Path    string  `json:"path"`
	Size    int64   `json:"size"`
	Kind    string  `json:"kind"`
	AddedAt int64   `json:"addedAt"`
	OutDir  *string `json:"outDir"` // pasta do original, se ainda existe
}

var (
	shelfMu sync.Mutex
	shelfID atomic.Uint32
)

func kindOf(name string) string {
	switch strings.ToLower(strings.TrimPrefix(filepath.Ext(name), ".")) {
	case "mp3", "wav", "wave", "flac", "ogg", "oga", "m4a", "aac", "mp4", "gsm", "wav49", "mka":
		return "audio"
	case "png", "jpg", "jpeg", "gif", "webp", "bmp":
		return "image"
	}
	return "file"
}

func shelfDir() (string, error) {
	dir, err := dataPath("shelf")
	if err != nil {
		return "", err
	}
	return dir, os.MkdirAll(dir, 0o755)
}

// shelfItems: os que ainda têm o arquivo guardado, do mais novo pro mais antigo.
func shelfItems(dir string) []stored {
	var all []stored
	if raw, err := os.ReadFile(filepath.Join(dir, "index.json")); err == nil {
		_ = json.Unmarshal(raw, &all) // índice inválido = prateleira vazia
	}
	all = slices.DeleteFunc(all, func(s stored) bool {
		info, err := os.Stat(filepath.Join(dir, filepath.Base(s.Stored)))
		return err != nil || info.IsDir()
	})
	slices.SortStableFunc(all, func(a, b stored) int { return cmp.Compare(b.AddedAt, a.AddedAt) })
	return all
}

func shelfViews(dir string, all []stored) []ShelfItem {
	out := make([]ShelfItem, 0, len(all))
	for _, s := range all {
		item := ShelfItem{ID: s.ID, Name: s.Name, Path: filepath.Join(dir, s.Stored), Size: s.Size, Kind: s.Kind, AddedAt: s.AddedAt}
		if s.Origin != nil {
			if parent := filepath.Dir(*s.Origin); isDir(parent) {
				item.OutDir = &parent
			}
		}
		out = append(out, item)
	}
	return out
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// editShelf aplica f ao índice e devolve a prateleira inteira.
func editShelf(f func(dir string, all []stored) ([]stored, error)) ([]ShelfItem, error) {
	shelfMu.Lock()
	defer shelfMu.Unlock()
	dir, err := shelfDir()
	if err != nil {
		return nil, err
	}
	all, failure := f(dir, shelfItems(dir))
	slices.SortStableFunc(all, func(a, b stored) int { return cmp.Compare(b.AddedAt, a.AddedAt) })
	raw, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "index.json"), raw, 0o600); err != nil {
		return nil, err
	}
	return shelfViews(dir, all), failure
}

func newShelfEntry(name string) stored {
	now := time.Now().UnixMilli()
	id := fmt.Sprintf("%x%x", now, shelfID.Add(1))
	return stored{ID: id, Name: name, Stored: id + "-" + name, Kind: kindOf(name), AddedAt: now}
}

func copyFile(src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	return n, errors.Join(err, out.Close())
}

var shelfPrefix = regexp.MustCompile(`^(?:[0-9a-f]{8,}-)+(.)`)

func trimShelfID(name string) string { return shelfPrefix.ReplaceAllString(name, "$1") }

// addPaths copia os arquivos (pastas são ignoradas).
func addPaths(paths []string) ([]ShelfItem, error) {
	return editShelf(func(dir string, all []stored) ([]stored, error) {
		var failures []error
		for _, path := range paths {
			if info, err := os.Stat(path); err != nil || info.IsDir() {
				continue
			}
			name := filepath.Base(path)
			if filepath.Dir(path) == dir {
				name = trimShelfID(name)
			}
			item := newShelfEntry(name)
			size, err := copyFile(path, filepath.Join(dir, item.Stored))
			if err != nil {
				failures = append(failures, err)
				continue
			}
			item.Size, item.Origin = size, &path
			all = append(all, item)
		}
		return all, errors.Join(failures...)
	})
}

func (a *App) ShelfList() ([]ShelfItem, error) {
	shelfMu.Lock()
	defer shelfMu.Unlock()
	dir, err := shelfDir()
	if err != nil {
		return nil, err
	}
	return shelfViews(dir, shelfItems(dir)), nil
}

func (a *App) ShelfAdd(paths []string) ([]ShelfItem, error) { return addPaths(paths) }

// dropped recebe arquivos soltos na Island.
func (a *App) dropped(paths []string) {
	list, err := addPaths(paths)
	if err != nil {
		a.app.Event.Emit("shelf://error", err.Error())
	}
	if list != nil {
		a.app.Event.Emit("shelf://changed", list)
	}
}

// ShelfPick abre o seletor de arquivos, começando em Downloads.
func (a *App) ShelfPick() ([]ShelfItem, error) {
	application.InvokeSync(activateApp)
	home, _ := os.UserHomeDir()
	paths, err := a.app.Dialog.OpenFile().SetTitle("Adicionar à prateleira").CanChooseFiles(true).
		SetDirectory(filepath.Join(home, "Downloads")).PromptForMultipleSelection()
	if err != nil || len(paths) == 0 {
		return a.ShelfList()
	}
	return addPaths(paths)
}

// ShelfPasteImage cola arquivos copiados no Finder ou uma imagem (um print) como PNG.
func (a *App) ShelfPasteImage() ([]ShelfItem, error) {
	var files string
	application.InvokeSync(func() {
		raw := C.dlClipboardFiles()
		defer C.free(unsafe.Pointer(raw))
		files = C.GoString(raw)
	})
	if files != "" {
		return addPaths(strings.Split(files, "\n"))
	}
	return editShelf(func(dir string, all []stored) ([]stored, error) {
		item := newShelfEntry("print-" + time.Now().Format("20060102-150405") + ".png")
		path := filepath.Join(dir, item.Stored)
		target := C.CString(path)
		defer C.free(unsafe.Pointer(target))
		var ok bool
		application.InvokeSync(func() { ok = bool(C.dlClipboardPNG(target)) })
		info, err := os.Stat(path)
		if !ok || err != nil {
			return all, errors.New("Não há arquivo nem imagem na área de transferência")
		}
		item.Size = info.Size()
		return append(all, item), nil
	})
}

func (a *App) ShelfRemove(id string) ([]ShelfItem, error) {
	return editShelf(func(dir string, all []stored) ([]stored, error) {
		return slices.DeleteFunc(all, func(s stored) bool {
			if s.ID == id {
				_ = os.Remove(filepath.Join(dir, filepath.Base(s.Stored)))
			}
			return s.ID == id
		}), nil
	})
}

func (a *App) ShelfClear() ([]ShelfItem, error) {
	return editShelf(func(dir string, all []stored) ([]stored, error) {
		for _, s := range all {
			_ = os.Remove(filepath.Join(dir, filepath.Base(s.Stored)))
		}
		return []stored{}, nil
	})
}

func (a *App) openShelfItem(id string, args ...string) error {
	list, err := a.ShelfList()
	if err != nil {
		return err
	}
	for _, item := range list {
		if item.ID == id {
			return exec.Command("open", append(args, item.Path)...).Run()
		}
	}
	return errors.New("Item não encontrado")
}

func (a *App) ShelfOpen(id string) error   { return a.openShelfItem(id) }
func (a *App) ShelfReveal(id string) error { return a.openShelfItem(id, "-R") }

// RevealFile mostra um arquivo na pasta (o resultado de uma conversão).
func (a *App) RevealFile(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("caminho inválido")
	}
	if _, err := os.Stat(path); err != nil {
		return errors.New("O arquivo não existe mais")
	}
	return exec.Command("open", "-R", path).Run()
}
