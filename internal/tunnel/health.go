package tunnel

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"tunnel-manager/internal/config"
)

func waitSite(parent context.Context, p config.Profile, local string) bool {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	for {
		if check(ctx, p, local) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(2 * time.Second):
		}
	}
}

func check(ctx context.Context, p config.Profile, local string) bool {
	base, _ := url.Parse(p.Web.URL)
	health := p.Web.Health
	// Сохраняем Host и имя TLS, но подключаемся только к собственному слушателю.
	req, err := http.NewRequestWithContext(ctx, "GET", base.Scheme+"://"+base.Host+health.Path, nil)
	if err != nil {
		return false
	}
	transport := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 1 << 20,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp4", local)
		}}
	client := http.Client{Transport: transport, Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	trace := traceFrom(ctx)
	res, err := client.Do(req)
	if err != nil {
		trace.add("http", errorCode(err), 0)
		return false
	}
	defer res.Body.Close()
	if res.StatusCode != health.Status {
		trace.add("http", "STATUS_MISMATCH", res.StatusCode)
		return false
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	code := errorCode(err)
	if err == nil && !bytes.Contains(data, []byte(health.BodyContains)) {
		code = "MARKER_MISSING"
	}
	trace.add("http", code, res.StatusCode)
	return code == "OK"
}

// Recheck uses the same loopback-only transport and readiness rules as startup.
func Recheck(ctx context.Context, p config.Profile) bool {
	return check(ctx, p, address("127.0.0.1", p.Forward.ListenPort))
}
