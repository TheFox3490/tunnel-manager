//go:build darwin && cgo

package adapter

/*
#include <SystemConfiguration/SystemConfiguration.h>
#include <net/if.h>


// Compare BSD names internally, never return them to the report.
static int linkKind(unsigned idx){
 char name[IF_NAMESIZE];
 if (!if_indextoname(idx,name)) return 0;
 CFStringRef n=CFStringCreateWithCString(NULL,name,kCFStringEncodingUTF8);
 if (!n) return 0;
 CFArrayRef all=SCNetworkInterfaceCopyAll();
 int k=0;
 if(all){
  for(CFIndex j=0;j<CFArrayGetCount(all);j++){
   SCNetworkInterfaceRef dev=(SCNetworkInterfaceRef)CFArrayGetValueAtIndex(all,j);
   CFStringRef b=SCNetworkInterfaceGetBSDName(dev);
   if(!b || !CFEqual(b,n)) continue;
   CFStringRef type=SCNetworkInterfaceGetInterfaceType(dev);
   if(type && CFEqual(type,kSCNetworkInterfaceTypeIEEE80211)) k=1;
   if(type && CFEqual(type,kSCNetworkInterfaceTypeEthernet)) k=2;
   break;
  }
  CFRelease(all);
 }
 CFRelease(n);
 return k;
}
static int flag(CFDictionaryRef p,CFStringRef key){
 CFNumberRef v=(CFNumberRef)CFDictionaryGetValue(p,key);
 int n=0;
 if(v && CFGetTypeID(v)==CFNumberGetTypeID()) CFNumberGetValue(v,kCFNumberIntType,&n);
 return n!=0;
}
static int proxyFlags(void){
 CFDictionaryRef p=SCDynamicStoreCopyProxies(NULL);
 if(!p) return -1;
 int flags=flag(p,kSCPropNetProxiesHTTPEnable) |
   (flag(p,kSCPropNetProxiesHTTPSEnable)<<1) |
   (flag(p,kSCPropNetProxiesSOCKSEnable)<<2) |
   ((flag(p,kSCPropNetProxiesProxyAutoConfigEnable)||flag(p,kSCPropNetProxiesProxyAutoDiscoveryEnable))<<3);
 CFRelease(p);
 return flags;
}
*/
import "C"

import (
	"net"

	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

func systemKind(i net.Interface) string {
	switch C.linkKind(C.uint(i.Index)) {
	case 1:
		return "wifi"
	case 2:
		return "ethernet"
	}
	return "unknown"
}

func systemSettings(e *Environment) {
	if flags := C.proxyFlags(); flags >= 0 {
		h, s, k, a := flags&1 != 0, flags&2 != 0, flags&4 != 0, flags&8 != 0
		e.Proxy = Proxy{&h, &s, &k, &a}
	}
	rib, err := route.FetchRIB(unix.AF_UNSPEC, route.RIBTypeRoute, 0)
	if err != nil {
		return
	}
	msgs, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		return
	}
	var v4, v6 int
	for _, msg := range msgs {
		m, ok := msg.(*route.RouteMessage)
		if !ok || m.Flags&unix.RTF_UP == 0 || m.Flags&(unix.RTF_HOST|unix.RTF_IFSCOPE|unix.RTF_REJECT|unix.RTF_BLACKHOLE) != 0 {
			continue
		}
		addr := m.Addrs
		if len(addr) <= unix.RTAX_NETMASK {
			continue
		}
		var idx *int
		switch d := addr[unix.RTAX_DST].(type) {
		case *route.Inet4Addr:
			if d.IP == [4]byte{} {
				idx = &v4
			}
		case *route.Inet6Addr:
			if d.IP == [16]byte{} {
				idx = &v6
			}
		}
		if idx == nil {
			continue
		}
		switch mask := addr[unix.RTAX_NETMASK].(type) {
		case *route.Inet4Addr:
			if mask.IP != [4]byte{} {
				continue
			}
		case *route.Inet6Addr:
			if mask.IP != [16]byte{} {
				continue
			}
		case nil:
		default:
			continue
		}
		if *idx != 0 && *idx != m.Index {
			*idx = -1
		} else {
			*idx = m.Index
		}
	}
	if i, err := net.InterfaceByIndex(v4); err == nil {
		e.Default4 = kind(*i)
	}
	if i, err := net.InterfaceByIndex(v6); err == nil {
		e.Default6 = kind(*i)
	}
}
