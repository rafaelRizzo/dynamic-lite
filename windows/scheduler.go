package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Pomodoro e lembretes: fonte da verdade no Go, em scheduler.json, sobrevivem a reload e reinício (ADR 0007).

const (
	// o relógio monotônico pára com o computador dormindo
	maxWait      = 5 * time.Second
	calendarPoll = 30 * time.Second
)

type Reminder struct {
	ID    int64  `json:"id"`
	Text  string `json:"text"`
	At    int64  `json:"at"` // epoch ms
	Fired bool   `json:"fired"`
	// "", daily, weekly ou weekdays; omitempty mantém o arquivo igual ao do app antigo
	Repeat string `json:"repeat,omitempty"`
}

type schedulerData struct {
	Pomodoro  Pomodoro   `json:"pomodoro"`
	Reminders []Reminder `json:"reminders"`
	NextID    int64      `json:"next_id"` // mesmo nome do arquivo do app em Rust
}

type Alert struct {
	Kind       string  `json:"kind"` // pomodoro, reminder, event
	Title      string  `json:"title"`
	Body       *string `json:"body"`
	Started    bool    `json:"started"`
	ReminderID *int64  `json:"reminderId"`
	Repeats    bool    `json:"repeats"`
	App        string  `json:"app,omitempty"`   // kind message: WhatsApp, Discord
	Count      int     `json:"count,omitempty"` // kind message: mensagens juntadas
}

type scheduler struct {
	mu   sync.Mutex
	data schedulerData
	wake chan struct{}
	// só usados pela goroutine do scheduler
	alerted      map[string]bool
	lastCalendar time.Time
}

func dataPath(name string) (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, bundleID, name), err
}

// writeJSON grava por arquivo temporário: uma queda no meio não corrompe o anterior.
func writeJSON(name string, v any) error {
	path, err := dataPath(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", raw, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func parseScheduler(raw []byte) schedulerData {
	d := schedulerData{Pomodoro: newPomodoro()}
	if json.Unmarshal(raw, &d) != nil {
		d = schedulerData{Pomodoro: newPomodoro()}
	}
	if d.Reminders == nil {
		d.Reminders = []Reminder{}
	}
	return d
}

func newScheduler() *scheduler {
	var raw []byte
	if path, err := dataPath("scheduler.json"); err == nil {
		raw, _ = os.ReadFile(path)
	}
	return &scheduler{data: parseScheduler(raw), wake: make(chan struct{}, 1), alerted: map[string]bool{}}
}

func (s *scheduler) wakeUp() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// save: chamar com o mutex preso.
func (s *scheduler) save() {
	if err := writeJSON("scheduler.json", s.data); err != nil {
		log.Printf("salvar scheduler: %v", err)
	}
}

// mutatePomodoro muda, persiste e avisa as janelas.
func (a *App) mutatePomodoro(f func(*Pomodoro)) Pomodoro {
	a.sched.mu.Lock()
	f(&a.sched.data.Pomodoro)
	a.sched.save()
	state := a.sched.data.Pomodoro
	a.sched.mu.Unlock()
	a.app.Event.Emit("pomodoro://state", state)
	a.sched.wakeUp()
	return state
}

func (a *App) PomodoroState() Pomodoro {
	a.sched.mu.Lock()
	defer a.sched.mu.Unlock()
	return a.sched.data.Pomodoro
}

func (a *App) PomodoroStart() Pomodoro {
	s := a.currentSettings()
	return a.mutatePomodoro(func(p *Pomodoro) { p.start(time.Now().UnixMilli(), s) })
}

func (a *App) PomodoroPause() Pomodoro {
	return a.mutatePomodoro(func(p *Pomodoro) { p.pause(time.Now().UnixMilli()) })
}

func (a *App) PomodoroReset() Pomodoro {
	return a.mutatePomodoro(func(p *Pomodoro) { *p = newPomodoro() })
}

// PomodoroSkip pula a fase atual, sem som.
func (a *App) PomodoroSkip() Pomodoro {
	s := a.currentSettings()
	return a.mutatePomodoro(func(p *Pomodoro) { p.advance(time.Now().UnixMilli(), s) })
}

func (a *App) mutateReminders(f func(*schedulerData)) []Reminder {
	a.sched.mu.Lock()
	f(&a.sched.data)
	slices.SortStableFunc(a.sched.data.Reminders, func(x, y Reminder) int { return int(x.At - y.At) })
	a.sched.save()
	list := slices.Clone(a.sched.data.Reminders)
	a.sched.mu.Unlock()
	a.app.Event.Emit("reminders://changed", list)
	a.sched.wakeUp()
	return list
}

func (a *App) RemindersList() []Reminder {
	a.sched.mu.Lock()
	defer a.sched.mu.Unlock()
	return slices.Clone(a.sched.data.Reminders)
}

func (a *App) RemindersAdd(text string, at int64, repeat string) ([]Reminder, error) {
	if !slices.Contains([]string{"", "daily", "weekly", "weekdays"}, repeat) {
		return nil, errors.New("repetição desconhecida")
	}
	runes := []rune(strings.TrimSpace(text))
	if len(runes) == 0 {
		return nil, errors.New("texto vazio")
	}
	text = string(runes[:min(len(runes), 120)])
	return a.mutateReminders(func(d *schedulerData) {
		d.NextID++
		d.Reminders = append(d.Reminders, Reminder{ID: d.NextID, Text: text, At: at, Repeat: repeat})
	}), nil
}

// RemindersSnooze adia: `minutes` a partir de agora. Lembrete repetido não sai do lugar: o adiamento é uma cópia avulsa.
func (a *App) RemindersSnooze(id, minutes int64) []Reminder {
	at := time.Now().UnixMilli() + min(max(minutes, 1), 24*60)*60_000
	return a.mutateReminders(func(d *schedulerData) {
		for i := range d.Reminders {
			r := &d.Reminders[i]
			if r.ID != id {
				continue
			}
			if r.Repeat == "" {
				r.At, r.Fired = at, false
				return
			}
			d.NextID++
			d.Reminders = append(d.Reminders, Reminder{ID: d.NextID, Text: r.Text, At: at})
			return
		}
	})
}

// RemindersDone: concluir e apagar são a mesma coisa.
func (a *App) RemindersDone(id int64) []Reminder {
	return a.mutateReminders(func(d *schedulerData) {
		d.Reminders = slices.DeleteFunc(d.Reminders, func(r Reminder) bool { return r.ID == id })
	})
}

var phaseLabel = map[string]string{"focus": "foco", "short": "pausa curta", "long": "pausa longa"}

// nextRepeat é a próxima ocorrência depois de `now`, no horário local (respeita horário de verão).
func nextRepeat(at int64, repeat string, now int64) int64 {
	t, n := time.UnixMilli(at).In(time.Local), time.UnixMilli(now)
	for !t.After(n) || (repeat == "weekdays" && (t.Weekday() == time.Saturday || t.Weekday() == time.Sunday)) {
		days := 1
		if repeat == "weekly" {
			days = 7
		}
		t = t.AddDate(0, 0, days)
	}
	return t.UnixMilli()
}

func pomodoroAlert(done, next string, started bool, nextMin int64) Alert {
	title := "Pausa acabou"
	if done == "focus" {
		title = "Foco concluído"
	}
	prefix := "Próximo"
	if started {
		prefix = "Começou"
	}
	body := fmt.Sprintf("%s: %s de %d min", prefix, phaseLabel[next], nextMin)
	return Alert{Kind: "pomodoro", Title: title, Body: &body, Started: started}
}

// eventAlerts avisa dos eventos que começam em até calendarLeadMin.
func (a *App) eventAlerts(s Settings, now time.Time) (alerts []Alert) {
	if !s.ShowAgenda || s.CalendarLeadMin == 0 || now.Sub(a.sched.lastCalendar) < calendarPoll {
		return nil
	}
	a.sched.lastCalendar = now
	ms := now.UnixMilli()
	for _, e := range calendarEvents(ms, ms+int64(s.CalendarLeadMin)*60_000) {
		key := fmt.Sprintf("%s@%d", e.ID, e.Start)
		if e.AllDay || a.sched.alerted[key] {
			continue
		}
		a.sched.alerted[key] = true
		body := "Começa agora"
		if mins := (max(e.Start-ms, 0) + 30_000) / 60_000; mins > 0 {
			body = fmt.Sprintf("Começa em %d min", mins)
		}
		if e.Location != nil {
			body += " · " + *e.Location
		}
		alerts = append(alerts, Alert{Kind: "event", Title: e.Title, Body: &body})
	}
	return alerts
}

// tick verifica o que venceu, toca o SFX e avisa a Island.
func (a *App) tick() {
	now := time.Now()
	ms := now.UnixMilli()
	s := a.currentSettings()
	var alerts []Alert

	a.sched.mu.Lock()
	p := &a.sched.data.Pomodoro
	var pomodoro *Pomodoro
	if p.due(ms) {
		done := p.advance(ms, s)
		alerts = append(alerts, pomodoroAlert(done, p.Phase, p.Status == "running", s.phaseMs(p.Phase)/60_000))
		copied := *p
		pomodoro = &copied
	}
	var reminders []Reminder
	for i := range a.sched.data.Reminders {
		if r := &a.sched.data.Reminders[i]; !r.Fired && r.At <= ms {
			id, body := r.ID, "Lembrete"
			alerts = append(alerts, Alert{Kind: "reminder", Title: r.Text, Body: &body, ReminderID: &id, Repeats: r.Repeat != ""})
			if r.Repeat != "" {
				r.At = nextRepeat(r.At, r.Repeat, ms)
			} else {
				r.Fired = true
			}
			reminders = a.sched.data.Reminders
		}
	}
	reminders = slices.Clone(reminders)
	if pomodoro != nil || reminders != nil {
		a.sched.save()
	}
	a.sched.mu.Unlock()

	if pomodoro != nil {
		a.app.Event.Emit("pomodoro://state", *pomodoro)
	}
	if reminders != nil {
		a.app.Event.Emit("reminders://changed", reminders)
	}
	for _, alert := range append(alerts, a.eventAlerts(s, now)...) {
		playSound(s.Sfx, s.SfxVolume)
		a.app.Event.Emit("alert://fired", alert)
	}
}

// waitTime é quanto dormir até o próximo vencimento, com teto.
func (s *scheduler) waitTime(now int64) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	wait := maxWait
	until := func(at int64) { wait = min(wait, time.Duration(max(at-now, 0))*time.Millisecond) }
	if s.data.Pomodoro.Status == "running" {
		until(s.data.Pomodoro.EndsAt)
	}
	for _, r := range s.data.Reminders {
		if !r.Fired {
			until(r.At)
		}
	}
	return max(wait, 50*time.Millisecond)
}

func (a *App) runScheduler() {
	for {
		a.tick()
		select {
		case <-a.sched.wake:
		case <-time.After(a.sched.waitTime(time.Now().UnixMilli())):
		}
	}
}
