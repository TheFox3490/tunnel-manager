// Package adapter limits interface selection to the SSH socket.
package adapter

import (
	"errors"
	"net"
	"syscall"
)

var ErrUnavailable = errors.New("Адаптер недоступен. Проверьте сеть или выберите другой адаптер.")

type Device struct {
	Name, Label string
	Index       int
}

func List() ([]Device, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	names := displayNames()
	var result []Device
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		var ip string
		for _, addr := range addrs {
			a, _, err := net.ParseCIDR(addr.String())
			if err != nil || !(a.IsGlobalUnicast() || a.IsLoopback()) {
				continue
			}
			if a.To4() != nil {
				ip = a.String()
				break
			}
			ip = "IPv6"
		}
		if ip == "" {
			continue
		}
		label := names[iface.Name]
		if iface.Flags&net.FlagLoopback != 0 {
			label = "Локальный"
		}
		if label != "" && label != iface.Name {
			label += " · "
		} else {
			label = ""
		}
		result = append(result, Device{iface.Name, label + iface.Name + " · " + ip, iface.Index})
	}
	return result, nil
}

func (d Device) Available() bool {
	if d.Name == "" {
		return true
	}
	iface, err := net.InterfaceByName(d.Name)
	if err != nil || iface.Index != d.Index || iface.Flags&net.FlagUp == 0 {
		return false
	}
	addrs, err := iface.Addrs()
	if err != nil {
		return false
	}
	for _, addr := range addrs {
		ip, _, err := net.ParseCIDR(addr.String())
		if err == nil && (ip.IsGlobalUnicast() || ip.IsLoopback()) {
			return true
		}
	}
	return false
}

func (d Device) Dialer() *net.Dialer {
	dialer := new(net.Dialer)
	if d.Name != "" {
		dialer.Control = func(network, _ string, raw syscall.RawConn) error {
			if !d.Available() {
				return ErrUnavailable
			}
			var bindErr error
			if err := raw.Control(func(fd uintptr) { bindErr = bind(fd, network, d.Index) }); err != nil || bindErr != nil {
				return ErrUnavailable
			}
			return nil
		}
	}
	return dialer
}
