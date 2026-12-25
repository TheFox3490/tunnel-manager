package adapter

import (
	"golang.org/x/sys/windows"
	"math/bits"
)

func displayNames() map[string]string { return nil }

func bind(fd uintptr, network string, index int) error {
	// Winsock IP_UNICAST_IF и IPV6_UNICAST_IF имеют одинаковый номер,
	// но IPv4 требует сетевой порядок байтов, IPv6 — порядок хоста.
	const unicastIF = 31
	if network == "tcp6" {
		return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IPV6, unicastIF, index)
	}
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, unicastIF, int(bits.ReverseBytes32(uint32(index))))
}
