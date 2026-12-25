//go:build darwin && cgo

package adapter

import (
	"errors"
	"golang.org/x/sys/unix"
	"net"
	"testing"
	"time"
)

func TestBound(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	devices, err := List()
	if err != nil {
		t.Fatal(err)
	}
	var lo Device
	for _, d := range devices {
		if d.Name == "lo0" {
			lo = d
		}
	}
	if lo.Name == "" {
		t.Fatal("no loopback")
	}
	d := lo.Dialer()
	d.Timeout = time.Second
	conn, err := d.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	raw, _ := conn.(*net.TCPConn).SyscallConn()
	if err = raw.Control(func(fd uintptr) {
		got, err := unix.GetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF)
		if err != nil || got != lo.Index {
			t.Error("wrong interface", err)
		}
	}); err != nil {
		t.Fatal(err)
	}
	lo.Index++
	if _, err := lo.Dialer().Dial("tcp", l.Addr().String()); !errors.Is(err, ErrUnavailable) {
		t.Fatal("silent fallback", err)
	}
}
