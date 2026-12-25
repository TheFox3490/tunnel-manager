package main

import "time"

type phase int

const (
	idle phase = iota
	connecting
	checking
	online
	stopping
	recovering
)

var labels = [...]string{"Отключено", "Подключение по SSH…", "Проверка сайта…", "Подключено", "Отключение…", "Восстановление"}

// session ничего не знает о Fyne. В демо переходы запускает таймер.
type session struct {
	phase phase
	since time.Time
}

func (s *session) toggle() {
	if s.phase == idle {
		s.phase = connecting
	} else {
		*s = session{}
	}
}

func (s *session) advance(now time.Time) {
	switch s.phase {
	case connecting:
		s.phase = checking
	case checking:
		s.phase = online
		s.since = now
	}
}
