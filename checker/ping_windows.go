package checker

import (
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"strconv"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi      = windows.NewLazySystemDLL("iphlpapi.dll")
	icmpCreate    = iphlpapi.NewProc("IcmpCreateFile")
	icmp6Create   = iphlpapi.NewProc("Icmp6CreateFile")
	icmpClose     = iphlpapi.NewProc("IcmpCloseHandle")
	icmpSendEcho  = iphlpapi.NewProc("IcmpSendEcho")
	icmp6SendEcho = iphlpapi.NewProc("Icmp6SendEcho2")
)

func echoICMP(address net.IPAddr, timeout time.Duration) (time.Duration, error) {
	ip4 := address.IP.To4()
	create := icmpCreate
	if ip4 == nil {
		create = icmp6Create
	}
	handle, _, err := create.Call()
	if handle == uintptr(windows.InvalidHandle) {
		return 0, err
	}
	defer icmpClose.Call(handle)

	var reply [32]uint32
	payload := [8]byte{'R', 'a', 'y', 'P', 'u', 'l', 's', 'e'}
	var count uintptr
	statusIndex := 1 // ICMP_ECHO_REPLY begins with an IPv4 address.
	wait := uintptr(min(max(timeout.Milliseconds(), 1), math.MaxUint32))
	if ip4 != nil {
		count, _, err = icmpSendEcho.Call(handle, uintptr(binary.LittleEndian.Uint32(ip4)),
			uintptr(unsafe.Pointer(&payload)), uintptr(len(payload)), 0,
			uintptr(unsafe.Pointer(&reply)), unsafe.Sizeof(reply), wait)
	} else {
		src := windows.RawSockaddrInet6{Family: windows.AF_INET6}
		dst := windows.RawSockaddrInet6{Family: windows.AF_INET6, Addr: [16]byte(address.IP.To16())}
		if address.Zone != "" {
			if scope, scopeErr := strconv.ParseUint(address.Zone, 10, 32); scopeErr == nil {
				dst.Scope_id = uint32(scope)
			} else {
				iface, scopeErr := net.InterfaceByName(address.Zone)
				if scopeErr != nil {
					return 0, scopeErr
				}
				dst.Scope_id = uint32(iface.Index)
			}
		}
		statusIndex = 7 // ICMPV6_ECHO_REPLY begins with a 28-byte IPV6_ADDRESS_EX.
		count, _, err = icmp6SendEcho.Call(handle, 0, 0, 0,
			uintptr(unsafe.Pointer(&src)), uintptr(unsafe.Pointer(&dst)),
			uintptr(unsafe.Pointer(&payload)), uintptr(len(payload)), 0,
			uintptr(unsafe.Pointer(&reply)), unsafe.Sizeof(reply), wait)
	}
	if count == 0 {
		return 0, err
	}
	if reply[statusIndex] != 0 {
		return 0, fmt.Errorf("ICMP echo status %d", reply[statusIndex])
	}
	return time.Duration(reply[statusIndex+1]) * time.Millisecond, nil
}
