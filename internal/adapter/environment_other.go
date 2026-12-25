//go:build !darwin || !cgo

package adapter

import "net"

func systemKind(net.Interface) string { return "unknown" }
func systemSettings(*Environment)     {}
