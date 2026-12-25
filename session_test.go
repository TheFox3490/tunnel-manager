package main

import (
	"testing"
	"time"
)

func TestSession(t *testing.T) {
	var s session
	now := time.Now()
	for _, want := range []phase{connecting, checking, online} {
		s.toggle()
		for i := connecting; i < want; i++ {
			s.advance(now)
		}
		if s.phase != want || (s.since == now) != (want == online) {
			t.Fatal(s)
		}
		s.toggle()
		s.advance(now)
		if s != (session{}) {
			t.Fatal("session survived cancellation", s)
		}
	}
}
