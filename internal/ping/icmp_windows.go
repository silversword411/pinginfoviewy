// SPDX-License-Identifier: GPL-3.0-or-later

package ping

import (
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"
)

// Winsock error numbers that describe recognises.
const (
	errRefused     = syscall.Errno(10061) // WSAECONNREFUSED
	errHostUnreach = syscall.Errno(10065) // WSAEHOSTUNREACH
	errNetUnreach  = syscall.Errno(10051) // WSAENETUNREACH
	errMsgSize     = syscall.Errno(10040) // WSAEMSGSIZE
	errAccess      = syscall.Errno(10013) // WSAEACCES
	errPerm        = syscall.Errno(5)     // ERROR_ACCESS_DENIED
)

// Windows sends echo requests through the IP helper library, which needs
// no administrator rights, unlike raw sockets.
var (
	iphlpapi            = syscall.NewLazyDLL("iphlpapi.dll")
	procIcmpCreateFile  = iphlpapi.NewProc("IcmpCreateFile")
	procIcmp6CreateFile = iphlpapi.NewProc("Icmp6CreateFile")
	procIcmpCloseHandle = iphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho2Ex = iphlpapi.NewProc("IcmpSendEcho2Ex")
	procIcmp6SendEcho2  = iphlpapi.NewProc("Icmp6SendEcho2")
)

const (
	invalidHandle = ^uintptr(0)
	ipFlagDF      = 0x2
	ipSuccess     = 0
)

// ipOptions is IP_OPTION_INFORMATION.
type ipOptions struct {
	TTL, TOS, Flags, OptionsSize uint8
	OptionsData                  *byte
}

// echoReply is ICMP_ECHO_REPLY.
type echoReply struct {
	Address  uint32 // bytes in network order
	Status   uint32
	RTT      uint32
	DataSize uint16
	Reserved uint16
	Data     uintptr
	Options  ipOptions
}

// Offsets inside ICMPV6_ECHO_REPLY: a packed 26-byte IPV6_ADDRESS_EX
// (port, flow info, address, scope) followed by the aligned status.
const (
	reply6Addr   = 6
	reply6Status = 28
	reply6Size   = 36
)

func icmpPing(dst netip.Addr, o Options) Result {
	size := min(max(o.Size, 0), 65000)
	data := make([]byte, size+1) // +1 so there is always an address to pass
	for i := range data[:size] {
		data[i] = byte('a' + i%23)
	}
	var opts *ipOptions
	if o.TTL > 0 || o.DontFragment {
		opts = &ipOptions{TTL: 128}
		if o.TTL > 0 {
			opts.TTL = uint8(min(o.TTL, 255))
		}
		if o.DontFragment {
			opts.Flags = ipFlagDF
		}
	}
	timeout := uintptr(max(o.Timeout.Milliseconds(), 1))
	create, replySize := procIcmpCreateFile, int(unsafe.Sizeof(echoReply{}))
	if dst.Is6() {
		create, replySize = procIcmp6CreateFile, reply6Size
	}
	if err := create.Find(); err != nil {
		return Result{Status: "Cannot open ICMP handle: " + err.Error()}
	}
	h, _, err := create.Call()
	if h == invalidHandle || h == 0 {
		return Result{Status: "Cannot open ICMP handle: " + describe(err)}
	}
	defer procIcmpCloseHandle.Call(h)
	// Room for the reply header, the echoed data and an ICMP error message.
	reply := make([]byte, replySize+size+8+128)

	var n uintptr
	start := time.Now()
	if dst.Is6() {
		to := sockaddr6(dst)
		from := sockaddr6(o.Source6) // all zero lets the system choose
		from.Family = syscall.AF_INET6
		n, _, err = procIcmp6SendEcho2.Call(h, 0, 0, 0,
			uintptr(unsafe.Pointer(&from)), uintptr(unsafe.Pointer(&to)),
			uintptr(unsafe.Pointer(&data[0])), uintptr(size), uintptr(unsafe.Pointer(opts)),
			uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), timeout)
		runtime.KeepAlive(&from)
		runtime.KeepAlive(&to)
	} else {
		var src uint32
		if o.Source4.IsValid() {
			if !o.Source4.Unmap().Is4() {
				return Result{Status: "Source address " + o.Source4.String() + " is not an IPv4 address"}
			}
			b := o.Source4.Unmap().As4()
			src = binary.LittleEndian.Uint32(b[:])
		}
		b := dst.As4()
		n, _, err = procIcmpSendEcho2Ex.Call(h, 0, 0, 0,
			uintptr(src), uintptr(binary.LittleEndian.Uint32(b[:])),
			uintptr(unsafe.Pointer(&data[0])), uintptr(size), uintptr(unsafe.Pointer(opts)),
			uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), timeout)
	}
	rtt := time.Since(start)
	runtime.KeepAlive(data)
	runtime.KeepAlive(opts)
	if n == 0 {
		code, _ := err.(syscall.Errno)
		return Result{Status: icmpStatus(uint32(code))}
	}

	if dst.Is6() {
		if status := binary.LittleEndian.Uint32(reply[reply6Status:]); status != ipSuccess {
			return Result{Status: icmpStatus(status)}
		}
		from, _ := netip.AddrFromSlice(reply[reply6Addr : reply6Addr+16])
		// The hop limit of the reply is not reported for IPv6.
		return Result{OK: true, RTT: rtt, ReplyIP: from, Status: StatusOK}
	}
	r := (*echoReply)(unsafe.Pointer(&reply[0]))
	if r.Status != ipSuccess {
		return Result{Status: icmpStatus(r.Status)}
	}
	var a [4]byte
	binary.LittleEndian.PutUint32(a[:], r.Address)
	return Result{OK: true, RTT: rtt, TTL: int(r.Options.TTL), ReplyIP: netip.AddrFrom4(a), Status: StatusOK}
}

// sockaddr6 builds a sockaddr_in6; an invalid address gives the zero value.
func sockaddr6(a netip.Addr) syscall.RawSockaddrInet6 {
	sa := syscall.RawSockaddrInet6{Family: syscall.AF_INET6}
	if !a.IsValid() {
		return sa
	}
	sa.Addr = a.As16()
	if zone := a.Zone(); zone != "" {
		if id, err := strconv.Atoi(zone); err == nil {
			sa.Scope_id = uint32(id)
		} else if ifc, err := net.InterfaceByName(zone); err == nil {
			sa.Scope_id = uint32(ifc.Index)
		}
	}
	return sa
}

// icmpStatus names an IP_STATUS code.
func icmpStatus(code uint32) string {
	switch code {
	case 11010, 0:
		return StatusTimeout
	case 11002:
		return "Destination network unreachable"
	case 11003:
		return "Destination host unreachable"
	case 11004:
		return "Destination protocol unreachable"
	case 11005:
		return "Destination port unreachable"
	case 11009:
		return "Packet needs to be fragmented"
	case 11013, 11014:
		return "TTL expired"
	case 11018:
		return "Bad destination"
	case 11050:
		return "General failure"
	case 5:
		return "Permission denied"
	}
	return fmt.Sprintf("ICMP error %d", code)
}
