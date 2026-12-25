//go:build darwin && cgo

package adapter

/*
#cgo LDFLAGS: -framework SystemConfiguration -framework CoreFoundation
#include <stdlib.h>
#include <string.h>
#include <SystemConfiguration/SystemConfiguration.h>
static void deviceName(CFArrayRef all, const char* name, char *out, int size) {
 for (CFIndex i=0; i<CFArrayGetCount(all); i++) {
  SCNetworkInterfaceRef dev=(SCNetworkInterfaceRef)CFArrayGetValueAtIndex(all,i);
  CFStringRef bsd=SCNetworkInterfaceGetBSDName(dev);
  char buf[64];
  if (!bsd || !CFStringGetCString(bsd,buf,sizeof(buf),kCFStringEncodingUTF8) || strcmp(name,buf)) continue;
  CFStringRef label=SCNetworkInterfaceGetLocalizedDisplayName(dev);
  if(label) CFStringGetCString(label,out,size,kCFStringEncodingUTF8);
  return;
 }
}
*/
import "C"

import (
	"golang.org/x/sys/unix"
	"net"
	"unsafe"
)

func displayNames() map[string]string {
	names := map[string]string{}
	all := C.SCNetworkInterfaceCopyAll()
	if all == 0 {
		return names
	}
	defer C.CFRelease(C.CFTypeRef(all))
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		name := C.CString(iface.Name)
		var buf [512]C.char
		C.deviceName(all, name, &buf[0], 512)
		C.free(unsafe.Pointer(name))
		names[iface.Name] = C.GoString(&buf[0])
	}
	return names
}

func bind(fd uintptr, network string, index int) error {
	if network == "tcp6" {
		return unix.SetsockoptInt(int(fd), unix.IPPROTO_IPV6, unix.IPV6_BOUND_IF, index)
	}
	return unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, index)
}
