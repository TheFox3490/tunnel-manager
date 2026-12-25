package instance

import (
	"os"
	"testing"
	"time"
)

func TestForwardRestart(t *testing.T) {
	dir, err := os.MkdirTemp("", "tm")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	s, err := Start(dir, Request{})
	if err != nil || s == nil {
		t.Fatal(err)
	}
	for _, req := range []Request{{}, {Explicit: "/пример/config.json"}, {Portable: "/demo/config.json"}} {
		second, err := Start(dir, req)
		if second != nil || err != nil {
			t.Fatal("second process", err)
		}
		select {
		case got := <-s.Requests:
			if got != req {
				t.Fatal(got)
			}
		case <-time.After(time.Second):
			t.Fatal("no request")
		}
	}
	s.Close()
	s, err = Start(dir, Request{})
	if err != nil || s == nil {
		t.Fatal("restart", err)
	}
	s.Close()
}
