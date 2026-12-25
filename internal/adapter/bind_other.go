//go:build !windows && (!darwin || !cgo)

package adapter

func displayNames() map[string]string                  { return nil }
func bind(fd uintptr, network string, index int) error { return ErrUnavailable }
