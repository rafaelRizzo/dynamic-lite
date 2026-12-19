package main

// Calendário: no Windows um app sem identidade de pacote não consegue ler eventos, então a Agenda mostra
// só os lembretes (o frontend esconde o resto).

type CalendarEvent struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Start    int64   `json:"start"` // epoch ms
	End      int64   `json:"end"`
	AllDay   bool    `json:"allDay"`
	Calendar string  `json:"calendar"`
	Location *string `json:"location"`
}

func calendarEvents(_, _ int64) []CalendarEvent { return []CalendarEvent{} }

func (a *App) CalendarAccess() string        { return "denied" }
func (a *App) CalendarRequestAccess() string { return "denied" }

func (a *App) CalendarEvents(start, end int64) []CalendarEvent { return calendarEvents(start, end) }
