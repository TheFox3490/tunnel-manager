package adapter

import (
	"net"
	"strings"
)

// Only coarse types are exported. Interface names and addresses stay local.
type Environment struct {
	Tunnel   *bool  `json:"tunnel_interfaces_present"`
	Default4 string `json:"default_ipv4"`
	Default6 string `json:"default_ipv6"`
	Proxy    Proxy  `json:"system_proxy"`
}
type Proxy struct {
	HTTP  *bool `json:"http"`
	HTTPS *bool `json:"https"`
	SOCKS *bool `json:"socks"`
	PAC   *bool `json:"automatic"`
}
type Socket struct {
	IPVersion int    `json:"ip_version"`
	Interface string `json:"interface_type"`
	Evidence  string `json:"source"`
}

func kind(i net.Interface) string {
	if i.Flags&net.FlagLoopback != 0 {
		return "loopback"
	}
	if tunnelName(i.Name) {
		return "tunnel"
	}
	return systemKind(i)
}
func tunnelName(name string) bool {
	for _, prefix := range []string{"utun", "tun", "tap", "wg", "ipsec", "ppp", "tailscale"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func Inspect() Environment {
	e := Environment{Default4: "unknown", Default6: "unknown"}
	if list, err := net.Interfaces(); err == nil {
		found := false
		for _, i := range list {
			if i.Flags&net.FlagUp != 0 && tunnelName(i.Name) {
				found = true
				break
			}
		}
		e.Tunnel = &found
	}
	systemSettings(&e)
	return e
}

func InspectSocket(c net.Conn, dev Device) Socket {
	s := Socket{Interface: "unknown", Evidence: "unknown"}
	local, ok := c.LocalAddr().(*net.TCPAddr)
	if !ok {
		return s
	}
	s.IPVersion = 6
	if local.IP.To4() != nil {
		s.IPVersion = 4
	}
	if dev.Name != "" {
		if i, err := net.InterfaceByIndex(dev.Index); err == nil && i.Name == dev.Name {
			s.Interface = kind(*i)
			s.Evidence = "bound"
		}
		return s
	}
	// A unique source address is evidence of interface ownership, not the full route.
	list, err := net.Interfaces()
	if err != nil {
		return s
	}
	var owner *net.Interface
	for _, i := range list {
		if i.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			return s
		}
		for _, addr := range addrs {
			if a, ok := addr.(*net.IPNet); ok && a.IP.Equal(local.IP) {
				if owner != nil {
					return s
				}
				owner = &i
				break
			}
		}
	}
	if owner != nil {
		s.Interface = kind(*owner)
		s.Evidence = "local_address"
	}
	return s
}
