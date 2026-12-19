package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/blake2b"
)

// Atualização pelas Releases do GitHub, no mesmo formato do app em Tauri (latest.json + minisign),
// pra quem já tem o app instalado receber a versão em Go.

const (
	updateEndpoint = "https://github.com/rafaelRizzo/dynamic-lite/releases/latest/download/latest.json"
	// chave pública minisign (a mesma do tauri.conf.json)
	updatePublicKey  = "dW50cnVzdGVkIGNvbW1lbnQ6IG1pbmlzaWduIHB1YmxpYyBrZXk6IDdGRTU4QjVDODM0Q0JBNUQKUldSZHVreURYSXZsZjkxaklaamhNVjltU1hMc1hod2hpT296UmpnRnl1SEhkM0NGb3FMWnNWQ1kK"
	firstUpdateCheck = 10 * time.Second // depois de abrir, pra não competir com a inicialização
	updateCheckEvery = 24 * time.Hour
	maxDownload      = 200 << 20
)

type UpdateInfo struct {
	Version        string  `json:"version"`
	CurrentVersion string  `json:"currentVersion"`
	Notes          *string `json:"notes"`
}

type release struct {
	Version   string `json:"version"`
	Notes     string `json:"notes"`
	Platforms map[string]struct {
		Signature string `json:"signature"`
		URL       string `json:"url"`
	} `json:"platforms"`
}

type pendingUpdate struct {
	info           UpdateInfo
	url, signature string
}

type updates struct {
	mu         sync.Mutex
	pending    *pendingUpdate
	installing bool
}

func (u *updates) info() *UpdateInfo {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.pending == nil {
		return nil
	}
	info := u.pending.info
	return &info
}

// updatesEnabled: a versão de teste nunca troca o próprio bundle pela release publicada.
func updatesEnabled() bool { return !strings.HasSuffix(bundleID, ".dev") }

// newer compara versões "a.b.c" (com ou sem "v"); parte inválida conta como não ser mais nova.
func newer(candidate, current string) bool {
	parse := func(v string) []int {
		var out []int
		for _, p := range strings.Split(strings.TrimPrefix(v, "v"), ".") {
			n, err := strconv.Atoi(p)
			if err != nil {
				return nil
			}
			out = append(out, n)
		}
		return out
	}
	a, b := parse(candidate), parse(current)
	return a != nil && b != nil && slices.Compare(a, b) > 0
}

func download(url string) ([]byte, error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, errors.New("endereço de atualização sem HTTPS")
	}
	client := http.Client{Timeout: 5 * time.Minute}
	res, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download falhou: %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxDownload+1))
	if err == nil && len(data) > maxDownload {
		err = errors.New("atualização grande demais")
	}
	return data, err
}

// verifyUpdate confere a assinatura minisign (pré-hash BLAKE2b) e a versão escrita no comentário assinado,
// que impede trocar o pacote por um antigo também assinado. `key` e `signature` como no Tauri: base64 do arquivo.
func verifyUpdate(data []byte, key, signature, version string) error {
	invalid := errors.New("assinatura da atualização inválida")
	lines := func(b64 string) []string {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil
		}
		return strings.Split(strings.ReplaceAll(strings.TrimSpace(string(raw)), "\r", ""), "\n")
	}
	decode := func(line string, size int) []byte {
		raw, err := base64.StdEncoding.DecodeString(line)
		if err != nil || len(raw) != size {
			return nil
		}
		return raw
	}
	keyLines, sigLines := lines(key), lines(signature)
	if len(keyLines) < 2 || len(sigLines) < 4 {
		return invalid
	}
	pub, sig, global := decode(keyLines[1], 42), decode(sigLines[1], 74), decode(sigLines[3], 64)
	comment, ok := strings.CutPrefix(sigLines[2], "trusted comment: ")
	if pub == nil || sig == nil || global == nil || !ok || string(sig[:2]) != "ED" || !bytes.Equal(pub[2:10], sig[2:10]) {
		return invalid
	}
	public, hash := ed25519.PublicKey(pub[10:]), blake2b.Sum512(data)
	if !ed25519.Verify(public, hash[:], sig[10:]) || !ed25519.Verify(public, append(slices.Clone(sig[10:]), comment...), global) {
		return invalid
	}
	if !slices.Contains(strings.Split(comment, "\t"), "version:"+version) {
		return errors.New("a versão assinada não confere com a anunciada")
	}
	return nil
}

func fetchUpdate() (*pendingUpdate, error) {
	raw, err := download(updateEndpoint)
	if err != nil {
		return nil, err
	}
	var r release
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	if !newer(r.Version, version) {
		return nil, nil
	}
	arch := map[string]string{"arm64": "aarch64", "amd64": "x86_64"}[runtime.GOARCH]
	p, ok := r.Platforms["darwin-"+arch]
	if !ok {
		return nil, fmt.Errorf("release sem pacote para darwin-%s", arch)
	}
	info := UpdateInfo{Version: r.Version, CurrentVersion: version}
	if r.Notes != "" {
		info.Notes = &r.Notes
	}
	return &pendingUpdate{info: info, url: p.URL, signature: p.Signature}, nil
}

func (a *App) checkForUpdate() (*UpdateInfo, error) {
	if !updatesEnabled() {
		return nil, nil
	}
	found, err := fetchUpdate()
	if err != nil {
		return nil, err
	}
	a.updates.mu.Lock()
	a.updates.pending = found
	a.updates.mu.Unlock()
	info := a.updates.info()
	// emitido sempre: cada checagem reexibe o aviso dispensado com "Depois"
	a.app.Event.Emit("update://available", info)
	a.refreshUpdateItem(info)
	return info, nil
}

func (a *App) refreshUpdateItem(info *UpdateInfo) {
	for i, item := range a.updateItems {
		if info != nil {
			item.SetLabel("Instalar atualização v" + info.Version + " e reabrir")
		}
		item.SetHidden(info == nil)
		a.menus[i].Update()
	}
}

// runUpdateChecker checa ao abrir e a cada 24h, se a checagem automática estiver ligada.
func (a *App) runUpdateChecker() {
	for wait := firstUpdateCheck; ; wait = updateCheckEvery {
		time.Sleep(wait)
		if a.currentSettings().AutoUpdate {
			if _, err := a.checkForUpdate(); err != nil {
				log.Printf("checar atualização: %v", err)
			}
		}
	}
}

// replaceBundle extrai o pacote ao lado do app e troca um pelo outro; em falha o atual volta.
func replaceBundle(archive []byte, bundle string) error {
	stage, err := os.MkdirTemp(filepath.Dir(bundle), ".update-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	file := filepath.Join(stage, "app.tar.gz")
	if err := os.WriteFile(file, archive, 0o600); err != nil {
		return err
	}
	// o bsdtar recusa caminhos com ".." e links que saiam da pasta
	if out, err := exec.Command("/usr/bin/tar", "-xzf", file, "-C", stage).CombinedOutput(); err != nil {
		return fmt.Errorf("extrair atualização: %v: %s", err, out)
	}
	apps, err := filepath.Glob(filepath.Join(stage, "*.app"))
	if err != nil || len(apps) != 1 {
		return errors.New("pacote de atualização sem o app")
	}
	old := filepath.Join(stage, "old.bundle")
	if err := os.Rename(bundle, old); err != nil {
		return err
	}
	if err := os.Rename(apps[0], bundle); err != nil {
		return errors.Join(err, os.Rename(old, bundle))
	}
	return nil
}

func (a *App) install() error {
	a.updates.mu.Lock()
	p, busy := a.updates.pending, a.updates.installing
	if p != nil && !busy {
		a.updates.installing = true
	}
	a.updates.mu.Unlock()
	if p == nil || busy {
		return errors.New("nenhuma atualização pendente")
	}
	defer func() {
		a.updates.mu.Lock()
		a.updates.installing = false
		a.updates.mu.Unlock()
	}()

	a.app.Event.Emit("update://installing", nil)
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if !strings.HasSuffix(bundle, ".app") {
		return errors.New("o app não está rodando de um pacote .app")
	}
	data, err := download(p.url)
	if err != nil {
		return err
	}
	if err := verifyUpdate(data, updatePublicKey, p.signature, p.info.Version); err != nil {
		return err
	}
	if err := replaceBundle(data, bundle); err != nil {
		return err
	}
	// a instância única recusaria o app novo enquanto este viver: o shell espera e reabre
	relaunch := exec.Command("/bin/sh", "-c", `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; open "$2"`,
		"sh", strconv.Itoa(os.Getpid()), bundle)
	if err := relaunch.Start(); err != nil {
		return err
	}
	a.app.Quit()
	return nil
}

func (a *App) GetUpdate() *UpdateInfo { return a.updates.info() }

func (a *App) CheckUpdate() (*UpdateInfo, error) { return a.checkForUpdate() }

// InstallUpdate baixa, confere, instala e reabre o app.
func (a *App) InstallUpdate() error { return a.install() }
