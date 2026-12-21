// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package ping

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"os"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// Error numbers that describe recognises.
const (
	errRefused     = syscall.ECONNREFUSED
	errHostUnreach = syscall.EHOSTUNREACH
	errNetUnreach  = syscall.ENETUNREACH
	errMsgSize     = syscall.EMSGSIZE
	errAccess      = syscall.EACCES
	errPerm        = syscall.EPERM
)

var sequence atomic.Uint32

// openICMP opens an ICMP socket. It prefers the unprivileged datagram kind
// (Linux ping sockets, macOS) and falls back to a raw socket, which needs
// root or CAP_NET_RAW.
func openICMP(v6 bool, src netip.Addr, dontFragment bool) (c net.PacketConn, dgram bool, err error) {
	if src = src.Unmap(); src.IsValid() && src.Is6() != v6 {
		return nil, false, errors.New("the source address is of the other IP version")
	}
	family, proto := syscall.AF_INET, syscall.IPPROTO_ICMP
	if v6 {
		family, proto = syscall.AF_INET6, syscall.IPPROTO_ICMPV6
	}
	dgram = true
	fd, err := syscall.Socket(family, syscall.SOCK_DGRAM, proto)
	if err != nil {
		dgram = false
		var err2 error
		if fd, err2 = syscall.Socket(family, syscall.SOCK_RAW, proto); err2 != nil {
			return nil, false, err // the first error explains the usual cause
		}
	}
	syscall.CloseOnExec(fd)
	if dgram {
		enableRecvErr(fd, v6)
	}
	if dontFragment {
		setDontFragment(fd, v6) // best effort
	}
	if src.IsValid() {
		var sa syscall.Sockaddr
		if v6 {
			sa = &syscall.SockaddrInet6{Addr: src.As16()}
		} else {
			sa = &syscall.SockaddrInet4{Addr: src.As4()}
		}
		if err := syscall.Bind(fd, sa); err != nil {
			syscall.Close(fd)
			return nil, false, err
		}
	}
	f := os.NewFile(uintptr(fd), "icmp")
	defer f.Close() // FilePacketConn duplicates the descriptor
	c, err = net.FilePacketConn(f)
	return c, dgram, err
}

func icmpPing(dst netip.Addr, o Options) Result {
	v6 := dst.Is6()
	src := o.Source4
	if v6 {
		src = o.Source6
	}
	c, dgram, err := openICMP(v6, src, o.DontFragment)
	if err != nil {
		return Result{Status: "Cannot open ICMP socket: " + describe(err)}
	}
	defer c.Close()

	// Linux rewrites the echo ID of unprivileged ICMP sockets and only
	// delivers that socket's own replies, so the ID cannot be compared there.
	matchID := !(dgram && runtime.GOOS == "linux")

	size := min(max(o.Size, 0), 65000)
	data := make([]byte, size)
	for i := range data {
		data[i] = byte('a' + i%23)
	}
	var rnd [10]byte
	rand.Read(rnd[:])
	id := int(binary.BigEndian.Uint16(rnd[8:]))
	token := rnd[:8]
	if size >= len(token) {
		copy(data, token)
	}
	seq := int(sequence.Add(1) & 0xffff)

	var typ icmp.Type = ipv4.ICMPTypeEcho
	var reply icmp.Type = ipv4.ICMPTypeEchoReply
	proto := 1
	if v6 {
		typ, reply, proto = ipv6.ICMPTypeEchoRequest, ipv6.ICMPTypeEchoReply, 58
	}
	pkt, err := (&icmp.Message{Type: typ, Body: &icmp.Echo{ID: id, Seq: seq, Data: data}}).Marshal(nil)
	if err != nil {
		return Result{Status: describe(err)}
	}

	// read returns the next datagram with the TTL of its IP header.
	var read func(b []byte) (n, ttl int, from net.Addr, err error)
	if v6 {
		p := ipv6.NewPacketConn(c)
		p.SetControlMessage(ipv6.FlagHopLimit, true)
		if o.TTL > 0 {
			p.SetHopLimit(o.TTL)
		}
		read = func(b []byte) (int, int, net.Addr, error) {
			n, cm, from, err := p.ReadFrom(b)
			if cm != nil {
				return n, cm.HopLimit, from, err
			}
			return n, 0, from, err
		}
	} else {
		p := ipv4.NewPacketConn(c)
		p.SetControlMessage(ipv4.FlagTTL, true)
		if o.TTL > 0 {
			p.SetTTL(o.TTL)
		}
		read = func(b []byte) (int, int, net.Addr, error) {
			n, cm, from, err := p.ReadFrom(b)
			if cm != nil {
				return n, cm.TTL, from, err
			}
			return n, 0, from, err
		}
	}

	var to net.Addr = &net.IPAddr{IP: dst.AsSlice(), Zone: dst.Zone()}
	if dgram {
		to = &net.UDPAddr{IP: dst.AsSlice(), Zone: dst.Zone()}
	}
	start := time.Now()
	c.SetDeadline(start.Add(o.Timeout))
	if _, err := c.WriteTo(pkt, to); err != nil {
		return Result{Status: describe(err)}
	}

	buf := make([]byte, size+256)
	for {
		n, ttl, from, err := read(buf)
		rtt := time.Since(start)
		if err != nil {
			// A router or the system itself said why the ping cannot arrive.
			if status, from, ok := queuedError(c); ok {
				return Result{Status: status, ReplyIP: from}
			}
			return Result{Status: describe(err)}
		}
		b := buf[:n]
		// Raw IPv4 sockets (and some systems' datagram ones) hand back the
		// IP header too. An ICMP echo reply starts with 0, a header with 0x4_.
		if !v6 && len(b) >= 20 && b[0]>>4 == 4 {
			if hl := int(b[0]&0x0f) * 4; len(b) >= hl {
				ttl, b = int(b[8]), b[hl:]
			}
		}
		m, err := icmp.ParseMessage(proto, b)
		if err != nil {
			continue
		}
		if m.Type != reply {
			if status := errorStatus(v6, m, dst, id, seq, matchID); status != "" {
				return Result{Status: status, ReplyIP: addrOf(from)}
			}
			continue
		}
		e, ok := m.Body.(*icmp.Echo)
		if !ok || e.Seq != seq || (matchID && e.ID != id) {
			continue
		}
		if size >= len(token) && (len(e.Data) < len(token) || !bytes.Equal(e.Data[:len(token)], token)) {
			continue
		}
		return Result{OK: true, RTT: rtt, TTL: ttl, ReplyIP: addrOf(from), Status: StatusOK}
	}
}

// errorStatus names the ICMP error m when it is about this ping's echo
// request, and returns "" for anything else.
func errorStatus(v6 bool, m *icmp.Message, dst netip.Addr, id, seq int, matchID bool) string {
	var quoted []byte
	switch body := m.Body.(type) {
	case *icmp.DstUnreach:
		quoted = body.Data
	case *icmp.TimeExceeded:
		quoted = body.Data
	case *icmp.PacketTooBig:
		quoted = body.Data
	case *icmp.ParamProb:
		quoted = body.Data
	default:
		return ""
	}
	if !quotesEcho(v6, quoted, dst, id, seq, matchID) {
		return ""
	}
	switch t := m.Type.(type) {
	case ipv4.ICMPType:
		return icmpErrorStatus(false, int(t), m.Code)
	case ipv6.ICMPType:
		return icmpErrorStatus(true, int(t), m.Code)
	}
	return ""
}

// quotesEcho reports whether b, the start of a packet as an ICMP error
// quotes it (the IP header, then at least eight bytes), is the echo
// request with this ID and sequence number sent to dst.
func quotesEcho(v6 bool, b []byte, dst netip.Addr, id, seq int, matchID bool) bool {
	echo := byte(ipv4.ICMPTypeEcho)
	if v6 {
		if len(b) < 48 || b[6] != 58 || netip.AddrFrom16([16]byte(b[24:40])) != dst.WithZone("") {
			return false
		}
		b, echo = b[40:], byte(ipv6.ICMPTypeEchoRequest)
	} else {
		if len(b) < 20 {
			return false
		}
		hl := int(b[0]&0x0f) * 4
		if hl < 20 || len(b) < hl+8 || b[9] != 1 || netip.AddrFrom4([4]byte(b[16:20])) != dst {
			return false
		}
		b = b[hl:]
	}
	return b[0] == echo && int(binary.BigEndian.Uint16(b[6:])) == seq &&
		(!matchID || int(binary.BigEndian.Uint16(b[4:])) == id)
}

// icmpErrorStatus names an ICMP error by its type and code, in the words
// the Windows build uses; "" when it is not an error about a packet.
func icmpErrorStatus(v6 bool, typ, code int) string {
	if v6 {
		switch typ {
		case 1: // destination unreachable
			switch code {
			case 0, 2, 7:
				return "Destination network unreachable"
			case 1, 5, 6:
				return "Communication prohibited"
			case 3:
				return "Destination host unreachable"
			case 4:
				return "Destination port unreachable"
			}
			return "Destination unreachable"
		case 2:
			return "Packet needs to be fragmented"
		case 3:
			return "TTL expired"
		case 4:
			return "Parameter problem"
		}
		return ""
	}
	switch typ {
	case 3: // destination unreachable
		switch code {
		case 0, 6, 11:
			return "Destination network unreachable"
		case 1, 7, 12:
			return "Destination host unreachable"
		case 2:
			return "Destination protocol unreachable"
		case 3:
			return "Destination port unreachable"
		case 4:
			return "Packet needs to be fragmented"
		case 9, 10, 13:
			return "Communication prohibited"
		}
		return "Destination unreachable"
	case 11:
		return "TTL expired"
	case 12:
		return "Parameter problem"
	}
	return ""
}

func addrOf(a net.Addr) netip.Addr {
	var ip net.IP
	switch a := a.(type) {
	case *net.UDPAddr:
		ip = a.IP
	case *net.IPAddr:
		ip = a.IP
	}
	out, _ := netip.AddrFromSlice(ip)
	return out.Unmap()
}
