package main

// Máquina de estados do Pomodoro. Pura: o relógio entra por parâmetro (epoch ms).

type Pomodoro struct {
	Status      string `json:"status"` // idle, running, paused
	Phase       string `json:"phase"`  // focus, short, long
	EndsAt      int64  `json:"endsAt"`
	RemainingMs int64  `json:"remainingMs"`
	Cycle       int    `json:"cycle"` // focos desde a última pausa longa
}

func newPomodoro() Pomodoro { return Pomodoro{Status: "idle", Phase: "focus"} }

// phaseMs é a duração da fase em ms.
func (s Settings) phaseMs(phase string) int64 {
	minutes := s.FocusMin
	switch phase {
	case "short":
		minutes = s.ShortBreakMin
	case "long":
		minutes = s.LongBreakMin
	}
	return int64(minutes) * 60_000
}

// start: idle começa a fase atual do zero, pausado continua de onde parou.
func (p *Pomodoro) start(now int64, s Settings) {
	switch p.Status {
	case "paused":
		p.EndsAt, p.Status = now+p.RemainingMs, "running"
	case "idle":
		p.EndsAt, p.Status = now+s.phaseMs(p.Phase), "running"
	}
}

func (p *Pomodoro) pause(now int64) {
	if p.Status == "running" {
		p.RemainingMs, p.Status = max(p.EndsAt-now, 0), "paused"
	}
}

func (p *Pomodoro) due(now int64) bool { return p.Status == "running" && now >= p.EndsAt }

// advance encerra a fase atual, escolhe a próxima e devolve a que acabou.
func (p *Pomodoro) advance(now int64, s Settings) string {
	done := p.Phase
	p.Phase = "focus"
	if done == "focus" {
		p.Cycle++
		p.Phase = "short"
		if p.Cycle >= s.LongEvery {
			p.Cycle, p.Phase = 0, "long"
		}
	}
	p.RemainingMs = 0
	if s.AutoStartNext {
		p.EndsAt, p.Status = now+s.phaseMs(p.Phase), "running"
	} else {
		p.EndsAt, p.Status = 0, "idle"
	}
	return done
}
