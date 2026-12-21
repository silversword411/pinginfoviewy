// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix && !linux

package ping

import (
	"net"
	"net/netip"
)

// Only Linux keeps ICMP errors in a queue of the socket; elsewhere they
// arrive as packets like the replies.
func enableRecvErr(fd int, v6 bool) {}

func queuedError(c net.PacketConn) (status string, from netip.Addr, ok bool) {
	return "", netip.Addr{}, false
}
