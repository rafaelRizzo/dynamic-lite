package main

/*
#include <stdlib.h>
#include "native_darwin.h"
*/
import "C"

import (
	"encoding/json"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Calendário via EventKit: só leitura.

type CalendarEvent struct {
	ID       string  `json:"id"` // recorrentes repetem o id: a chave única é id + start
	Title    string  `json:"title"`
	Start    int64   `json:"start"` // epoch ms
	End      int64   `json:"end"`
	AllDay   bool    `json:"allDay"`
	Calendar string  `json:"calendar"`
	Location *string `json:"location"`
}

var calendarAccessNames = []string{"undetermined", "granted", "denied"}

// calendarEvents devolve os eventos do intervalo por início; vazio sem permissão.
func calendarEvents(start, end int64) []CalendarEvent {
	events := []CalendarEvent{}
	raw := C.dlCalendarEvents(C.longlong(start), C.longlong(end))
	if raw == nil {
		return events
	}
	defer C.free(unsafe.Pointer(raw))
	_ = json.Unmarshal([]byte(C.GoString(raw)), &events) // JSON gerado por nós
	return events
}

func (a *App) CalendarAccess() string { return calendarAccessNames[C.dlCalendarAccess()] }

// CalendarRequestAccess mostra o diálogo do macOS e espera a resposta.
func (a *App) CalendarRequestAccess() string {
	// app sem Dock: sem ativar, o diálogo pode nem aparecer
	application.InvokeSync(activateApp)
	C.dlCalendarRequestAccess()
	return a.CalendarAccess()
}

func (a *App) CalendarEvents(start, end int64) []CalendarEvent { return calendarEvents(start, end) }
