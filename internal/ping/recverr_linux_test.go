// SPDX-License-Identifier: GPL-3.0-or-later

package ping

import (
	"encoding/binary"
	"syscall"
	"testing"
)

func TestExtendedError(t *testing.T) {
	ne := binary.NativeEndian
	// sock_extended_err followed by the sockaddr of the sender.
	e4 := make([]byte, 32)
	ne.PutUint32(e4, uint32(syscall.EHOSTUNREACH))
	e4[4], e4[5] = eeOriginICMP, 11
	ne.PutUint16(e4[16:], syscall.AF_INET)
	copy(e4[20:], []byte{10, 0, 8, 1})
	if st, from, ok := extendedError(e4); !ok || st != "TTL expired" || from.String() != "10.0.8.1" {
		t.Errorf("IPv4: %q %v %v", st, from, ok)
	}
	e6 := make([]byte, 16+28)
	e6[4], e6[5], e6[6] = eeOriginICMP6, 1, 3
	ne.PutUint16(e6[16:], syscall.AF_INET6)
	e6[24], e6[25], e6[39] = 0x20, 0x01, 1
	if st, from, ok := extendedError(e6); !ok || st != "Destination host unreachable" || from.String() != "2001::1" {
		t.Errorf("IPv6: %q %v %v", st, from, ok)
	}
	local := make([]byte, 16)
	ne.PutUint32(local, uint32(syscall.EMSGSIZE))
	local[4] = eeOriginLocal
	if st, from, ok := extendedError(local); !ok || st != "Packet needs to be fragmented" || from.IsValid() {
		t.Errorf("local: %q %v %v", st, from, ok)
	}
	if _, _, ok := extendedError(local[:8]); ok {
		t.Error("a short message was accepted")
	}
}
