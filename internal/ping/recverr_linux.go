// SPDX-License-Identifier: GPL-3.0-or-later

package ping

import (
	"encoding/binary"
	"net"
	"net/netip"
	"syscall"
)

// Where a queued socket error came from (ee_origin).
const (
	eeOriginLocal = 1
	eeOriginICMP  = 2
	eeOriginICMP6 = 3
)

// enableRecvErr asks for the ICMP errors about this socket's packets. An
// unprivileged ICMP socket is handed echo replies only; with this, an
// error fails the read under way and waits in the socket's error queue.
func enableRecvErr(fd int, v6 bool) {
	if v6 {
		syscall.SetsockoptInt(fd, syscall.IPPROTO_IPV6, syscall.IPV6_RECVERR, 1)
	} else {
		syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_RECVERR, 1)
	}
}

// queuedError takes the error waiting in the socket's error queue: what
// it says and who sent it.
func queuedError(c net.PacketConn) (status string, from netip.Addr, ok bool) {
	sc, isConn := c.(syscall.Conn)
	if !isConn {
		return "", netip.Addr{}, false
	}
	rc, err := sc.SyscallConn()
	if err != nil {
		return "", netip.Addr{}, false
	}
	var oob [512]byte
	var n int
	rc.Control(func(fd uintptr) {
		// The data is the packet that failed; only the control message matters.
		_, n, _, _, err = syscall.Recvmsg(int(fd), make([]byte, 1), oob[:], syscall.MSG_ERRQUEUE|syscall.MSG_DONTWAIT)
	})
	if err != nil {
		return "", netip.Addr{}, false
	}
	msgs, err := syscall.ParseSocketControlMessage(oob[:n])
	if err != nil {
		return "", netip.Addr{}, false
	}
	for _, m := range msgs {
		h := m.Header
		if (h.Level == syscall.IPPROTO_IP && h.Type == syscall.IP_RECVERR) ||
			(h.Level == syscall.IPPROTO_IPV6 && h.Type == syscall.IPV6_RECVERR) {
			return extendedError(m.Data)
		}
	}
	return "", netip.Addr{}, false
}

// extendedError reads a sock_extended_err (errno, origin, type, code,
// then two words of details) and the sockaddr of the sender after it.
func extendedError(b []byte) (status string, from netip.Addr, ok bool) {
	if len(b) < 16 {
		return "", netip.Addr{}, false
	}
	errno, origin, typ, code := binary.NativeEndian.Uint32(b), b[4], int(b[5]), int(b[6])
	if sa := b[16:]; len(sa) >= 2 {
		switch family := binary.NativeEndian.Uint16(sa); {
		case family == syscall.AF_INET && len(sa) >= 8:
			from = netip.AddrFrom4([4]byte(sa[4:8]))
		case family == syscall.AF_INET6 && len(sa) >= 24:
			from = netip.AddrFrom16([16]byte(sa[8:24])).Unmap()
		}
	}
	switch origin {
	case eeOriginICMP:
		status = icmpErrorStatus(false, typ, code)
	case eeOriginICMP6:
		status = icmpErrorStatus(true, typ, code)
	}
	if status == "" {
		status = describe(syscall.Errno(errno))
	}
	return status, from, true
}
