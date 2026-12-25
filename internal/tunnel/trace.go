package tunnel

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"syscall"
	"time"

	"tunnel-manager/internal/adapter"
)

// Only fixed codes and numbers cross the boundary into the support report.
type Event struct {
	Attempt     int                  `json:"attempt"`
	Offset      int64                `json:"offset_ms"`
	Stage       string               `json:"stage"`
	Code        string               `json:"code"`
	HTTP        int                  `json:"http_status,omitempty"`
	AutoRetry   *bool                `json:"auto_retry,omitempty"`
	Environment *adapter.Environment `json:"network_environment,omitempty"`
	Socket      *adapter.Socket      `json:"socket,omitempty"`
	Algorithms  *algorithms          `json:"algorithms,omitempty"`
	Elapsed     *int64               `json:"elapsed_ms,omitempty"`
}

type Snapshot struct {
	Network  string    `json:"network"`
	Started  time.Time `json:"started_utc"`
	Duration int64     `json:"duration_ms"`
	Attempts int       `json:"attempts"`
	Events   []Event   `json:"events"`
}

type Trace struct {
	// Set before the worker starts. Called after releasing mu.
	OnChange func()
	mu       sync.Mutex
	start    time.Time
	data     Snapshot
}

func NewTrace(bound bool) *Trace {
	mode := "system"
	if bound {
		mode = "interface"
	}
	now := time.Now()
	return &Trace{start: now, data: Snapshot{Network: mode, Started: now.UTC()}}
}

func (t *Trace) Snapshot() Snapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.data
	if len(s.Events) > 0 && s.Events[len(s.Events)-1].Stage != "session" {
		s.Duration = time.Since(t.start).Milliseconds()
	}
	s.Events = append([]Event(nil), s.Events...)
	return s
}

func (t *Trace) add(stage, code string, status int) {
	t.record(Event{Stage: stage, Code: code, HTTP: status})
}
func (t *Trace) record(e Event) {
	if t == nil {
		return
	}
	t.mu.Lock()
	d := &t.data
	if e.Stage == "attempt" {
		d.Attempts++
	}
	d.Duration = time.Since(t.start).Milliseconds()
	if len(d.Events) >= 48 {
		d.Events = d.Events[1:]
	}
	e.Attempt, e.Offset = d.Attempts, d.Duration
	d.Events = append(d.Events, e)
	t.mu.Unlock()
	if t.OnChange != nil {
		t.OnChange()
	}
}

func (t *Trace) Finish(err error) { t.add("session", errorCode(err), 0) }

func (t *Trace) BrowserFailed() { t.add("browser", "BROWSER_FAILED", 0) }

type traceKey struct{}

func traceFrom(ctx context.Context) *Trace {
	t, _ := ctx.Value(traceKey{}).(*Trace)
	return t
}

func errorCode(err error) string {
	switch err {
	case nil:
		return "OK"
	case ErrConfig:
		return "CONFIG_INVALID"
	case ErrKey:
		return "KEY_INVALID"
	case ErrPin:
		return "HOST_KEY_MISMATCH"
	case ErrPort:
		return "PORT_BUSY"
	case ErrRejected:
		return "KEY_REJECTED"
	case ErrSite:
		return "APP_UNAVAILABLE"
	case ErrLost:
		return "SSH_LOST"
	case ErrSSH:
		return "SSH_FAILED"
	case ErrTimeout:
		return "SSH_TIMEOUT"
	case adapter.ErrUnavailable:
		return "ADAPTER_UNAVAILABLE"
	}
	var dns *net.DNSError
	var n net.Error
	switch {
	case errors.As(err, &dns):
		if dns.IsTimeout {
			return "DNS_TIMEOUT"
		}
		if dns.IsNotFound {
			return "DNS_NOT_FOUND"
		}
		return "DNS_FAILED"
	case errors.Is(err, context.Canceled):
		return "CANCELLED"
	case errors.As(err, &n) && n.Timeout():
		return "TIMEOUT"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "CONNECTION_REFUSED"
	case errors.Is(err, syscall.ECONNRESET):
		return "CONNECTION_RESET"
	case errors.Is(err, syscall.ENETUNREACH):
		return "NETWORK_UNREACHABLE"
	case errors.Is(err, syscall.EHOSTUNREACH):
		return "HOST_UNREACHABLE"
	case errors.Is(err, syscall.EADDRNOTAVAIL):
		return "ADDRESS_UNAVAILABLE"
	case errors.Is(err, syscall.ENETDOWN):
		return "NETWORK_DOWN"
	case errors.Is(err, syscall.ECONNABORTED):
		return "CONNECTION_ABORTED"
	case errors.Is(err, syscall.EPIPE):
		return "BROKEN_PIPE"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "UNEXPECTED_EOF"
	case errors.Is(err, syscall.EPERM):
		return "OPERATION_NOT_PERMITTED"
	case errors.Is(err, syscall.EACCES):
		return "ACCESS_DENIED"
	case errors.Is(err, syscall.EADDRINUSE):
		return "ADDRESS_IN_USE"
	case errors.Is(err, io.EOF):
		return "EOF"
	}
	return "FAILED"
}
