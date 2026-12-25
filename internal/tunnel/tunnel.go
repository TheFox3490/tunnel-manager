// Package tunnel поддерживает один локальный порт поверх одной сессии SSH.
package tunnel

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"tunnel-manager/internal/adapter"
	"tunnel-manager/internal/config"
)

var (
	ErrPort     = errors.New("PORT_BUSY · Локальный порт недоступен. Проверьте, не занят ли он.")
	ErrSSH      = errors.New("SSH_FAILED · Не удалось подключиться к SSH. Проверьте сервер и сеть.")
	ErrTimeout  = errors.New("SSH_TIMEOUT · Сервер SSH не ответил за 10 секунд.")
	ErrRejected = errors.New("KEY_REJECTED · Сервер отклонил вход. Проверьте логин и доступ по ключу.")
	ErrLost     = errors.New("SSH_LOST · Соединение с сервером потеряно.")
	ErrSite     = errors.New("APP_UNAVAILABLE · SSH подключён, но сайт не прошёл проверку. Туннель закрыт.")
)

type Stage int

const (
	Checking Stage = iota
	Ready
	Reconnecting
)

// Run блокирует только рабочую горутину. К моменту возврата порт и каналы освобождены.
func Run(parent context.Context, dir string, p config.Profile, pass []byte, notify func(Stage)) error {
	return Maintain(parent, dir, p, pass, Options{}, notify)
}

type Options struct {
	Trace            *Trace
	ApprovedPlainKey PlainKey
	Device           adapter.Device
	RetryNow         <-chan struct{}
	Waiting          func(attempt, seconds int, reason error)
}

func Maintain(parent context.Context, dir string, p config.Profile, pass []byte, opts Options, notify func(Stage)) error {
	defer clear(pass)
	if opts.Trace != nil {
		parent = context.WithValue(parent, traceKey{}, opts.Trace)
	}
	if err := ValidateRoute(p, opts.Device.Name); err != nil {
		return err
	}
	if !opts.Device.Available() {
		return adapter.ErrUnavailable
	}
	key, err := loadKey(dir, p.SSH.IdentityFile, pass, opts.ApprovedPlainKey)
	opts.Trace.add("key", errorCode(err), 0)
	if err != nil {
		return err
	}
	autoRetry := opts.Waiting != nil && (p.AutoReconnect == nil || *p.AutoReconnect)
	attempts := 0
	for {
		if parent.Err() != nil {
			return parent.Err()
		}
		if !opts.Device.Available() {
			return adapter.ErrUnavailable
		}
		if opts.Trace != nil {
			env := adapter.Inspect()
			opts.Trace.record(Event{Stage: "attempt", Code: "START", Environment: &env, AutoRetry: &autoRetry})
		}
		err = attempt(parent, p, key, opts.Device, func(stage Stage) {
			if stage == Ready {
				opts.Trace.add("site", "READY", 0)
				attempts = 0
			}
			notify(stage)
		})
		if parent.Err() != nil {
			return parent.Err()
		}
		if !opts.Device.Available() {
			return adapter.ErrUnavailable
		}
		if !autoRetry || !transient(err) {
			return err
		}
		opts.Trace.add("retry", errorCode(err), 0)
		attempts++
		if !waitRetry(parent, opts, attempts, err) {
			return parent.Err()
		}
		notify(Reconnecting)
	}
}

func attempt(parent context.Context, p config.Profile, key ssh.Signer, dev adapter.Device, notify func(Stage)) error {
	local := address("127.0.0.1", p.Forward.ListenPort)
	listener, err := net.Listen("tcp4", local)
	traceFrom(parent).add("listen", errorCode(err), 0)
	if err != nil {
		return ErrPort
	}
	defer listener.Close()
	client, err := connect(parent, p, key, dev)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(parent)
	var wg sync.WaitGroup
	defer func() {
		cancel(context.Canceled)
		listener.Close()
		client.Close()
		wg.Wait()
	}()
	wg.Go(func() { client.Wait(); cancel(ErrLost) })
	if dev.Name != "" {
		wg.Go(func() {
			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if !dev.Available() {
						cancel(adapter.ErrUnavailable)
						return
					}
				}
			}
		})
	}
	wg.Go(func() { keepAlive(ctx, client, cancel) })
	target := address(p.Forward.TargetHost, p.Forward.TargetPort)
	wg.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				cancel(ErrPort)
				return
			}
			wg.Go(func() { forward(ctx, client, conn, target) })
		}
	})
	notify(Checking)
	if !waitSite(ctx, p, local) {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		return ErrSite
	}
	if ctx.Err() == nil {
		notify(Ready)
	}
	<-ctx.Done()
	return context.Cause(ctx)
}

func connect(ctx context.Context, p config.Profile, key ssh.Signer, dev adapter.Device) (*ssh.Client, error) {
	endpoint := address(p.SSH.Host, p.SSH.Port)
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	trace := traceFrom(ctx)
	trace.add("tcp", "START", 0)
	tcpStart := time.Now()
	raw, err := dev.Dialer().DialContext(dialCtx, "tcp", endpoint)
	if trace != nil {
		event := Event{Stage: "tcp", Code: errorCode(err), Elapsed: sinceMS(tcpStart)}
		if err == nil {
			socket := adapter.InspectSocket(raw, dev)
			event.Socket = &socket
		}
		trace.record(event)
	}
	if err != nil {
		if errors.Is(err, adapter.ErrUnavailable) {
			return nil, adapter.ErrUnavailable
		}
		if errors.Is(dialCtx.Err(), context.DeadlineExceeded) {
			return nil, ErrTimeout
		}
		return nil, ErrSSH
	}
	// DialContext ограничивает только TCP. Прерываем и зависший SSH handshake.
	stop := context.AfterFunc(dialCtx, func() { raw.Close() })
	cfg := &ssh.ClientConfig{
		User: p.SSH.User, Auth: []ssh.AuthMethod{ssh.PublicKeys(key)},
		HostKeyCallback: func(_ string, _ net.Addr, pub ssh.PublicKey) error {
			if ssh.FingerprintSHA256(pub) != p.SSH.HostKeySHA256 {
				trace.add("host_key", "HOST_KEY_MISMATCH", 0)
				return ErrPin
			}
			trace.add("host_key", "OK", 0)
			return nil
		},
	}
	if p.SSH.HostKeyAlgorithm != "" {
		cfg.HostKeyAlgorithms = []string{p.SSH.HostKeyAlgorithm}
	}
	trace.add("ssh_handshake", "START", 0)
	start := time.Now()
	var transport net.Conn = raw
	if trace != nil {
		transport = &greetingConn{Conn: raw, trace: trace, start: start}
	}
	conn, chans, requests, err := ssh.NewClientConn(transport, endpoint, cfg)
	if !stop() || err != nil {
		raw.Close()
		switch {
		case errors.Is(err, ErrPin):
			return nil, ErrPin
		case errors.Is(dialCtx.Err(), context.DeadlineExceeded):
			trace.add("ssh_handshake", "SSH_TIMEOUT", 0)
			return nil, ErrTimeout
		case err != nil && strings.Contains(err.Error(), "unable to authenticate"):
			trace.add("authentication", "KEY_REJECTED", 0)
			return nil, ErrRejected
		default:
			trace.add("ssh_handshake", errorCode(err), 0)
			return nil, ErrSSH
		}
	}
	if trace != nil {
		event := Event{Stage: "ssh_handshake", Code: "OK", Elapsed: sinceMS(start)}
		if meta, ok := conn.(ssh.AlgorithmsConnMetadata); ok {
			a := meta.Algorithms()
			event.Algorithms = &algorithms{a.KeyExchange, a.HostKey, a.Read.Cipher, a.Write.Cipher}
		}
		trace.record(event)
	}
	return ssh.NewClient(conn, chans, requests), nil
}

func keepAlive(ctx context.Context, c *ssh.Client, cancel context.CancelCauseFunc) {
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			// Даже отказ на неизвестный запрос подтверждает, что сервер отвечает.
			timeout := time.AfterFunc(60*time.Second, func() { cancel(ErrLost) })
			_, _, err := c.SendRequest("keepalive@openssh.com", true, nil)
			timeout.Stop()
			if err != nil {
				cancel(ErrLost)
				return
			}
		}
	}
}

func forward(ctx context.Context, c *ssh.Client, local net.Conn, target string) {
	defer local.Close()
	stop := context.AfterFunc(ctx, func() { local.Close() })
	defer stop()
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	remote, err := c.DialContext(dialCtx, "tcp", target)
	if err != nil && ctx.Err() == nil {
		traceFrom(ctx).add("direct_tcpip", errorCode(err), 0)
	}
	cancel()
	if err != nil {
		return
	}
	defer remote.Close()
	// EOF от браузера завершает только отправку запроса. Ответ ещё может идти.
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, err := io.Copy(remote, local)
		if half, ok := remote.(interface{ CloseWrite() error }); ok && err == nil {
			half.CloseWrite()
		} else {
			remote.Close()
		}
	}()
	io.Copy(local, remote)
	local.Close()
	remote.Close()
	<-done
}
