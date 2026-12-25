// Package instance forwards a launch to the user's existing desktop process.
package instance

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

type Request struct {
	Explicit string
	Portable string
}

type Server struct {
	listener net.Listener
	lock     *os.File
	Requests chan Request
	stop     chan struct{}
}

func Start(dir string, r Request) (*Server, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := checkDir(dir); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "instance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "app.sock")
	for range 40 {
		if err = tryLock(lock); err == nil {
			// Only the lock owner may clean up a socket left by a crash.
			if fi, e := os.Lstat(path); e == nil && fi.Mode()&os.ModeSocket != 0 {
				os.Remove(path)
			}
			l, e := net.Listen("unix", path)
			if e != nil {
				lock.Close()
				return nil, e
			}
			s := &Server{l, lock, make(chan Request, 8), make(chan struct{})}
			go s.serve()
			return s, nil
		}
		c, e := net.DialTimeout("unix", path, 250*time.Millisecond)
		if e == nil {
			defer c.Close()
			defer lock.Close()
			c.SetDeadline(time.Now().Add(2 * time.Second))
			if err = json.NewEncoder(c).Encode(r); err != nil {
				return nil, err
			}
			var ack [1]byte
			if _, err = io.ReadFull(c, ack[:]); err != nil || ack[0] != 1 {
				return nil, errors.New("приложение не подтвердило запуск")
			}
			return nil, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	lock.Close()
	return nil, err
}

func (s *Server) serve() {
	defer close(s.Requests)
	for {
		c, err := s.listener.Accept()
		if err != nil {
			return
		}
		c.SetDeadline(time.Now().Add(time.Second))
		var r Request
		if json.NewDecoder(io.LimitReader(c, 16384)).Decode(&r) == nil {
			select {
			case s.Requests <- r:
				c.Write([]byte{1})
			case <-s.stop:
				c.Close()
				return
			default:
			}
		}
		c.Close()
	}
}

func (s *Server) Close() {
	close(s.stop)
	s.listener.Close()
	s.lock.Close()
}
