package tunnel

import (
	"context"
	"crypto/ed25519"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"tunnel-manager/internal/adapter"
	"tunnel-manager/internal/config"
)

func listen(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

func makeKey(t *testing.T) (ed25519.PrivateKey, ssh.Signer) {
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return priv, signer
}

const phrase = "temporary-test-only"

func fixture(t *testing.T, hostName string, accepted ...chan net.Conn) (string, config.Profile, ssh.Signer, *atomic.Int32, *atomic.Int32) {
	dir := t.TempDir()
	priv, user := makeKey(t)
	_, host := makeKey(t)
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte(phrase))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "test.key"), pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}

	var p config.Profile
	local := listen(t)
	p.Forward.ListenPort = local.Addr().(*net.TCPAddr).Port
	p.ID = "loopback"
	p.Name = "Локальный SSH"
	local.Close()
	origin := address(hostName, p.Forward.ListenPort)
	p.Web.URL = "http://" + origin + "/projects"
	p.Web.Health.Path = "/projects"
	p.Web.Health.Status = 200
	p.Web.Health.BodyContains = "demo-ready"
	var hits atomic.Int32
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != origin || r.URL.Path != "/projects" {
			http.Error(w, "bad host", 400)
			return
		}
		hits.Add(1)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><meta charset="utf-8"><title>Tunnel Manager</title><style>body{background:#f1f5fa;color:#18324a;font:19px system-ui;max-width:640px;margin:15vh auto;padding:24px}b{color:#00765c}</style><b>Tunnel Manager · Локальная проверка</b><h1>SSH-туннель работает</h1><p>Браузер получил страницу через зашифрованный канал на этом Mac.</p><p>Отключите туннель и обновите страницу. Она должна стать недоступной.</p><!--demo-ready-->`)
	}))
	t.Cleanup(web.Close)
	p.Forward.TargetHost = "127.0.0.1"
	p.Forward.TargetPort = web.Listener.Addr().(*net.TCPAddr).Port

	server := listen(t)
	p.SSH.Host = "127.0.0.1"
	p.SSH.Port = server.Addr().(*net.TCPAddr).Port
	p.SSH.User = "tester"
	p.SSH.HostKeySHA256 = ssh.FingerprintSHA256(host.PublicKey())
	p.SSH.IdentityFile = "test.key"
	var auth atomic.Int32
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(meta ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		auth.Add(1)
		if meta.User() != "tester" || ssh.FingerprintSHA256(k) != ssh.FingerprintSHA256(user.PublicKey()) {
			return nil, errors.New("rejected")
		}
		return nil, nil
	}}
	cfg.AddHostKey(host)
	go func() {
		for {
			c, err := server.Accept()
			if err != nil {
				return
			}
			if len(accepted) > 0 {
				accepted[0] <- c
			}
			go serve(c, cfg, web.Listener.Addr().String())
		}
	}()
	return dir, p, user, &auth, &hits
}

func TestTunnel(t *testing.T) {
	dir, p, user, auth, hits := fixture(t, "demo.localhost")
	addr := address("127.0.0.1", p.Forward.ListenPort)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	noop := func(Stage) {}
	bad := p
	bad.SSH.HostKeySHA256 = ssh.FingerprintSHA256(user.PublicKey())
	if err := Run(ctx, dir, bad, []byte(phrase), noop); !errors.Is(err, ErrPin) || auth.Load() != 0 {
		t.Fatal("host verification", err, auth.Load())
	}
	if err := Run(ctx, dir, p, []byte("wrong"), noop); err != ErrKey {
		t.Fatal("bad phrase", err)
	}
	bad = p
	bad.SSH.User = "denied"
	if err := Run(ctx, dir, bad, []byte(phrase), noop); err != ErrRejected {
		t.Fatal("rejected user", err)
	}

	stages := make(chan Stage, 2)
	done := make(chan error, 1)
	go func() { done <- Run(ctx, dir, p, []byte(phrase), func(s Stage) { stages <- s }) }()
	for _, want := range []Stage{Checking, Ready} {
		select {
		case got := <-stages:
			if got != want {
				t.Fatal(got)
			}
		case err := <-done:
			t.Fatal(err)
		case <-ctx.Done():
			t.Fatal("timeout")
		}
	}
	if err := Run(ctx, dir, p, []byte(phrase), noop); err != ErrPort {
		t.Fatal("port conflict", err)
	}
	var parallel sync.WaitGroup
	for range 5 {
		parallel.Go(func() {
			if !check(ctx, p, addr) {
				t.Error("parallel request failed")
			}
		})
	}
	parallel.Wait()
	if hits.Load() != 6 {
		t.Fatal("unexpected hits", hits.Load())
	}
	bad = p
	bad.Web.Health.BodyContains = "different"
	if check(ctx, bad, addr) {
		t.Fatal("wrong marker accepted")
	}
	active, err := net.Dial("tcp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer active.Close()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown timeout")
	}
	active.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := active.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("socket still open")
	}
	free, err := net.Listen("tcp4", addr)
	if err != nil {
		t.Fatal(err)
	}
	free.Close()
}

// Сервер теста допускает только direct-tcpip к единственной локальной заглушке.
func serve(raw net.Conn, cfg *ssh.ServerConfig, target string) {
	defer raw.Close()
	c, chans, requests, err := ssh.NewServerConn(raw, cfg)
	if err != nil {
		return
	}
	defer c.Close()
	go ssh.DiscardRequests(requests)
	for ch := range chans {
		var d struct {
			Host       string
			Port       uint32
			Origin     string
			OriginPort uint32
		}
		if ch.ChannelType() != "direct-tcpip" || ssh.Unmarshal(ch.ExtraData(), &d) != nil || address(d.Host, int(d.Port)) != target {
			ch.Reject(ssh.Prohibited, "denied")
			continue
		}
		go func() {
			dst, err := net.Dial("tcp4", target)
			if err != nil {
				ch.Reject(ssh.ConnectionFailed, "unavailable")
				return
			}
			defer dst.Close()
			src, reqs, err := ch.Accept()
			if err != nil {
				return
			}
			defer src.Close()
			go ssh.DiscardRequests(reqs)
			go func() { io.Copy(dst, src); dst.(*net.TCPConn).CloseWrite() }()
			io.Copy(src, dst)
		}()
	}
}

func TestCancelDuringHandshake(t *testing.T) {
	server := listen(t)
	var p config.Profile
	p.SSH.Host = "127.0.0.1"
	p.SSH.Port = server.Addr().(*net.TCPAddr).Port
	_, key := makeKey(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); connect(ctx, p, key, adapter.Device{}) }()
	server.(*net.TCPListener).SetDeadline(time.Now().Add(3 * time.Second))
	c, err := server.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("handshake not cancelled")
	}
}

func TestValidation(t *testing.T) {
	dir, p, _, _, _ := fixture(t, "demo.localhost")
	for _, path := range []string{"//outside.invalid", "http://outside.invalid", "/\\outside.invalid", "projects"} {
		invalid := p
		invalid.Web.Health.Path = path
		if Validate(invalid) == nil {
			t.Errorf("accepted %q", path)
		}
	}
	bad := p
	bad.Network.Mode = "interface"
	if Validate(bad) == nil {
		t.Fatal("silent interface fallback")
	}
	bad = p
	bad.Web.URL = "http://demo.localhost.example:4444/"
	if Validate(bad) == nil {
		t.Fatal("external address allowed")
	}
	if err := os.Symlink("test.key", filepath.Join(dir, "link.key")); err == nil {
		if _, err := loadKey(dir, "link.key", []byte(phrase), PlainKey{}); err != ErrKey {
			t.Fatal("symlink accepted")
		}
	}
}

func TestHealthFailure(t *testing.T) {
	var p config.Profile
	p.Web.URL = "http://demo.localhost:8443/projects"
	p.Web.Health.Path = "/projects"
	p.Web.Health.Status = 200
	p.Web.Health.BodyContains = "ok"
	for _, status := range []int{503, 302, 200} {
		web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/redirected" {
				fmt.Fprint(w, "ok")
				return
			}
			w.Header().Set("Location", "/redirected")
			w.WriteHeader(status)
			if status == 200 {
				w.Write(make([]byte, 1<<20))
			}
			fmt.Fprint(w, "ok")
		}))
		if check(t.Context(), p, web.Listener.Addr().String()) {
			t.Errorf("accepted %d", status)
		}
		web.Close()
	}
}

func TestRestore(t *testing.T) {
	sockets := make(chan net.Conn, 4)
	dir, p, _, _, _ := fixture(t, "demo.localhost", sockets)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	retry := make(chan struct{}, 1)
	var waits, ready int
	opts := Options{Trace: NewTrace(runtime.GOOS == "darwin"), RetryNow: retry, Waiting: func(attempt, left int, reason error) {
		if attempt != 1 || left != 2 || reason != ErrLost {
			t.Errorf("unexpected retry %d %d %v", attempt, left, reason)
		}
		waits++
		retry <- struct{}{}
	}}
	if runtime.GOOS == "darwin" {
		devices, err := adapter.List()
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range devices {
			if d.Name == "lo0" {
				opts.Device = d
			}
		}
		p.Network.Mode = "interface"
	}
	err := Maintain(ctx, dir, p, []byte(phrase), opts, func(s Stage) {
		if s != Ready {
			return
		}
		ready++
		if ready == 1 {
			(<-sockets).Close()
		} else {
			cancel()
		}
	})
	report := opts.Trace.Snapshot()
	seen := map[string]bool{}
	for _, event := range report.Events {
		seen[event.Stage+"/"+event.Code] = true
		switch event.Stage + "/" + event.Code {
		case "attempt/START":
			if event.Environment == nil {
				t.Fatal("missing environment")
			}
		case "tcp/OK":
			if event.Socket == nil || event.Socket.IPVersion != 4 || event.Socket.Interface != "loopback" || event.Elapsed == nil {
				t.Fatalf("socket: %+v", event.Socket)
			}
		case "server_greeting/OK":
			if event.Elapsed == nil {
				t.Fatal("missing greeting time")
			}
		case "ssh_handshake/OK":
			if event.Algorithms == nil || event.Algorithms.HostKey != "ssh-ed25519" || event.Algorithms.Exchange == "" || event.Algorithms.Read == "" || event.Algorithms.Write == "" {
				t.Fatalf("algorithms: %+v", event.Algorithms)
			}
		}
	}
	for _, stage := range []string{"tcp/OK", "server_greeting/OK", "host_key/OK", "ssh_handshake/OK", "http/OK", "retry/SSH_LOST", "site/READY"} {
		if report.Attempts != 2 || !seen[stage] {
			t.Fatalf("missing %s: %+v", stage, report)
		}
	}
	if ready != 2 || waits != 1 || !errors.Is(err, context.Canceled) {
		t.Fatal(ready, waits, err)
	}
}

func TestNoRetry(t *testing.T) {
	for _, err := range []error{ErrPin, ErrRejected, ErrKey, ErrPort, ErrConfig, adapter.ErrUnavailable} {
		if transient(err) {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	if waitRetry(ctx, Options{Waiting: func(n, left int, err error) {
		if left != 30 {
			t.Fatal(left)
		}
		cancel()
	}}, 9, ErrLost) {
		t.Fatal("retry after cancel")
	}
}

func TestPlainKey(t *testing.T) {
	dir, p, _, auth, _ := fixture(t, "demo.localhost")
	name := p.SSH.IdentityFile
	keyPath := filepath.Join(dir, name)
	encrypted, err := InspectKey(dir, name)
	if err != nil || encrypted.Present() {
		t.Fatal("encrypted key misclassified", err)
	}
	data, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := ssh.ParseRawPrivateKeyWithPassphrase(data, []byte(phrase))
	if err != nil {
		t.Fatal(err)
	}
	writeKey := func(key any) {
		block, err := ssh.MarshalPrivateKey(key, "")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(keyPath, pem.EncodeToMemory(block), 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeKey(raw)
	p.SSH.HostKeyAlgorithm = ssh.KeyAlgoED25519
	approved, err := InspectKey(dir, name)
	if err != nil || !approved.Present() {
		t.Fatal("plain key not detected", err)
	}
	if _, err = loadKey(dir, name, nil, PlainKey{}); err != ErrKey {
		t.Fatal("unconfirmed key accepted")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	ready := false
	err = Maintain(ctx, dir, p, nil, Options{ApprovedPlainKey: approved}, func(s Stage) {
		if s == Ready {
			ready = true
			cancel()
		}
	})
	if !ready || auth.Load() == 0 || !errors.Is(err, context.Canceled) {
		t.Fatal("plain key tunnel", err)
	}
	other, _ := makeKey(t)
	writeKey(other)
	if _, err = loadKey(dir, name, nil, approved); err != ErrKey {
		t.Fatal("changed key accepted")
	}
	if runtime.GOOS != "windows" {
		if err = os.Chmod(keyPath, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err = InspectKey(dir, name); err == nil {
			t.Fatal("unsafe permissions accepted")
		}
	}
}
