package tunnel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"syscall"
	"testing"
	"time"
)

func TestCodesAndBoundedSnapshot(t *testing.T) {
	for err, want := range map[error]string{
		&net.DNSError{Name: "private", IsNotFound: true}: "DNS_NOT_FOUND",
		&net.OpError{Err: syscall.ECONNREFUSED}:          "CONNECTION_REFUSED",
		fmt.Errorf("private: %w", syscall.ENETUNREACH):   "NETWORK_UNREACHABLE",
		ErrRejected: "KEY_REJECTED", ErrPin: "HOST_KEY_MISMATCH", ErrTimeout: "SSH_TIMEOUT",
	} {
		if got := errorCode(err); got != want {
			t.Errorf("%s != %s", got, want)
		}
	}
	tr := NewTrace(false)
	for range 100 {
		tr.add("attempt", "START", 0)
	}
	s := tr.Snapshot()
	if len(s.Events) != 48 || s.Attempts != 100 || s.Events[0].Attempt != 53 {
		t.Fatal(s)
	}
}

func TestGreetingPrivacy(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	tr := NewTrace(false)
	c := greetingConn{Conn: a, start: time.Now(), trace: tr}
	const data = "private host\r\nSSH-2.0-private\r\nSSH-ignored\n"
	go func() { defer b.Close(); io.WriteString(b, data) }()
	var got bytes.Buffer
	buf := make([]byte, 2)
	for {
		n, err := c.Read(buf)
		got.Write(buf[:n])
		if err != nil {
			break
		}
	}
	snapshot := tr.Snapshot()
	report, _ := json.Marshal(snapshot)
	if got.String() != data || len(snapshot.Events) != 1 || snapshot.Events[0].Stage != "server_greeting" || bytes.Contains(report, []byte("private")) {
		t.Fatal("unexpected greeting observation")
	}
}
