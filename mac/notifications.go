package main

/*
#include <stdlib.h>
#include "native_darwin.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

// Mensagens de WhatsApp e Discord vindas das notificações do macOS (ADR 0012). Só lê o banco do sistema,
// só em memória: o texto nunca é gravado nem logado. Precisa de Acesso Total ao Disco.

const (
	notificationsPoll = time.Second
	// sem permissão ou sem entender o banco, tenta de novo só de vez em quando
	notificationsRetry = 30 * time.Second
)

// só estes apps: o app vira ponte de mensagens, não de qualquer notificação
var messageApps = map[string]string{
	"net.whatsapp.WhatsApp": "WhatsApp",
	"com.hnc.Discord":       "Discord",
}

// messageAppName acha o app pelo identificador sem diferenciar maiúsculas: o banco do macOS guarda em minúsculas.
func messageAppName(id string) (string, bool) {
	for known, name := range messageApps {
		if strings.EqualFold(known, id) {
			return name, true
		}
	}
	return "", false
}

type notification struct {
	ID    int64  `json:"id"`
	App   string `json:"app"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

type notificationBatch struct {
	Max   int64          `json:"max"`
	Items []notification `json:"items"`
}

// notificationsStatus: "off", "ok", "needs-access" (falta Acesso Total ao Disco) ou "unreadable" (formato do banco desconhecido).
var notificationsStatus atomic.Value

func (a *App) NotificationsStatus() string {
	if s, ok := notificationsStatus.Load().(string); ok {
		return s
	}
	return "off"
}

// notificationsDB acha o banco: pasta de grupo (macOS 14 em diante) ou a pasta temporária do usuário (anteriores).
func notificationsDB() string {
	home, _ := os.UserHomeDir()
	paths := []string{filepath.Join(home, "Library/Group Containers/group.com.apple.usernoted/db2/db")}
	if out, err := exec.Command("getconf", "DARWIN_USER_DIR").Output(); err == nil {
		paths = append(paths, filepath.Join(strings.TrimSpace(string(out)), "com.apple.notificationcenter/db2/db"))
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil || errors.Is(err, fs.ErrPermission) {
			return p
		}
	}
	return paths[0]
}

func openErr(path string) error {
	f, err := os.Open(path)
	if err == nil {
		f.Close()
	}
	return err
}

func readNotifications(path string, after int64) (notificationBatch, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	raw := C.dlNotifications(cPath, C.longlong(after))
	if raw == nil {
		return notificationBatch{}, errors.New("não abriu o banco de notificações")
	}
	defer C.free(unsafe.Pointer(raw))
	var batch notificationBatch
	return batch, json.Unmarshal([]byte(C.GoString(raw)), &batch)
}

// fingerprint muda quando o banco ou o log (WAL) mudou: evita consultar à toa.
func fingerprint(path string) (sig [2]int64) {
	for i, p := range []string{path, path + "-wal"} {
		if info, err := os.Stat(p); err == nil {
			sig[i] = info.ModTime().UnixNano() + info.Size()
		}
	}
	return sig
}

func messageAlert(n notification, s Settings) (Alert, bool) {
	name, ok := messageAppName(n.App)
	if !ok || (name == "WhatsApp" && !s.NotifyWhatsApp) || (name == "Discord" && !s.NotifyDiscord) {
		return Alert{}, false
	}
	title, body := n.Title, n.Body
	if title == "" {
		title = name
	}
	// conversa direta: o macOS manda o nome do app como subtítulo; em grupo o subtítulo é quem escreveu
	body = strings.TrimPrefix(body, name+": ")
	if s.NotifyHideText {
		body = "Nova mensagem"
	}
	return Alert{Kind: "message", Title: title, Body: &body, App: name, Count: 1}, true
}

// OpenMessageApp abre o app do aviso. Só os apps da lista: o nome vem do frontend.
func (a *App) OpenMessageApp(name string) {
	for id, n := range messageApps {
		if n == name {
			_ = exec.Command("open", "-b", id).Run()
			return
		}
	}
}

// watchNotifications compara o conteúdo das linhas do banco, não o número delas: o macOS apaga as linhas ao
// dispensar avisos e reaproveita os números, então "número maior que o último" perde mensagens novas.
func (a *App) watchNotifications() {
	var (
		seen map[int64]string // linha -> conteúdo, da última leitura; nil = ainda sem referência
		sig  [2]int64
		path = notificationsDB()
	)
	for {
		wait := notificationsPoll
		if st := a.NotificationsStatus(); st == "needs-access" || st == "unreadable" {
			wait = notificationsRetry
		}
		time.Sleep(wait)
		s := a.currentSettings()
		if !s.ShowNotifications || !(s.NotifyWhatsApp || s.NotifyDiscord) {
			seen = nil
			notificationsStatus.Store("off")
			continue
		}
		cur := fingerprint(path)
		if seen != nil && cur == sig {
			continue
		}
		sig = cur
		batch, err := readNotifications(path, 0)
		debugf("leitura err=%v linhas=%d", err, len(batch.Items)) // DEBUGTMP
		if err != nil {
			seen = nil
			// sem permissão pede o acesso; com permissão e leitura falhando, o formato do banco não é o esperado
			if errors.Is(openErr(path), fs.ErrPermission) {
				notificationsStatus.Store("needs-access")
			} else {
				if a.NotificationsStatus() != "unreadable" {
					log.Printf("notificações: %v", err)
				}
				notificationsStatus.Store("unreadable")
			}
			continue
		}
		notificationsStatus.Store("ok")
		now := make(map[int64]string, len(batch.Items))
		for _, n := range batch.Items {
			key := n.App + "\x00" + n.Title + "\x00" + n.Body
			now[n.ID] = key
			// primeira leitura: o que já estava lá antes não conta
			if seen != nil && seen[n.ID] != key {
				alert, ok := messageAlert(n, s)
				debugf("novo id=%d app=%q ok=%v", n.ID, n.App, ok) // DEBUGTMP
				if ok {
					a.app.Event.Emit("alert://fired", alert)
				}
			}
		}
		seen = now
	}
}

// DEBUGTMP: remover depois do diagnóstico
func debugf(format string, a ...any) {
	f, err := os.OpenFile("/private/tmp/claude-501/s/460225724754/scratchpad/notif.log", os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, a...))
}
