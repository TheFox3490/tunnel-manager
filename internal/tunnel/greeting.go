package tunnel

import (
	"net"
	"time"
)

type algorithms struct {
	Exchange string `json:"key_exchange"`
	HostKey  string `json:"host_key"`
	Read     string `json:"cipher_read"`
	Write    string `json:"cipher_write"`
}

func sinceMS(start time.Time) *int64 {
	ms := time.Since(start).Milliseconds()
	return &ms
}

// SSH permits introductory lines. Observe the first complete SSH- line
// without retaining server text or changing bytes passed to x/crypto.
type greetingConn struct {
	net.Conn
	trace   *Trace
	start   time.Time
	matched int
	done    bool
}

func (c *greetingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if c.done {
		return n, err
	}
	const prefix = "SSH-"
	for _, b := range p[:n] {
		if b == '\n' {
			if c.matched == len(prefix) {
				c.done = true
				c.trace.record(Event{Stage: "server_greeting", Code: "OK", Elapsed: sinceMS(c.start)})
				break
			}
			c.matched = 0
		} else if c.matched >= 0 && c.matched < len(prefix) {
			if b == prefix[c.matched] {
				c.matched++
			} else {
				c.matched = -1
			}
		}
	}
	return n, err
}
