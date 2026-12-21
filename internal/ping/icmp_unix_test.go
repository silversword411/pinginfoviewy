// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package ping

import (
	"net/netip"
	"testing"
	"time"
)

func TestICMPErrorStatus(t *testing.T) {
	for _, c := range []struct {
		v6        bool
		typ, code int
		want      string
	}{
		{false, 3, 0, "Destination network unreachable"},
		{false, 3, 1, "Destination host unreachable"},
		{false, 3, 2, "Destination protocol unreachable"},
		{false, 3, 3, "Destination port unreachable"},
		{false, 3, 4, "Packet needs to be fragmented"},
		{false, 3, 13, "Communication prohibited"},
		{false, 11, 0, "TTL expired"},
		{false, 12, 0, "Parameter problem"},
		{true, 1, 0, "Destination network unreachable"},
		{true, 1, 1, "Communication prohibited"},
		{true, 1, 3, "Destination host unreachable"},
		{true, 1, 4, "Destination port unreachable"},
		{true, 2, 0, "Packet needs to be fragmented"},
		{true, 3, 0, "TTL expired"},
		{false, 8, 0, ""}, // not an error
	} {
		if got := icmpErrorStatus(c.v6, c.typ, c.code); got != c.want {
			t.Errorf("v6=%v type %d code %d: got %q, want %q", c.v6, c.typ, c.code, got, c.want)
		}
	}
}

// An ICMP error quotes the start of the packet it is about; only one
// that quotes this ping's echo request counts.
func TestQuotesEcho(t *testing.T) {
	dst4 := netip.MustParseAddr("192.0.2.7")
	q4 := make([]byte, 28)
	q4[0], q4[9] = 0x45, 1
	copy(q4[16:], dst4.AsSlice())
	q4[20] = 8                  // echo request
	q4[24], q4[25] = 0x12, 0x34 // id
	q4[26], q4[27] = 0x00, 0x09 // seq
	if !quotesEcho(false, q4, dst4, 0x1234, 9, true) {
		t.Error("IPv4: own echo request not recognised")
	}
	if quotesEcho(false, q4, dst4, 0x1234, 10, true) || quotesEcho(false, q4, dst4, 1, 9, true) ||
		quotesEcho(false, q4, netip.MustParseAddr("192.0.2.8"), 0x1234, 9, true) || quotesEcho(false, q4[:27], dst4, 0x1234, 9, true) {
		t.Error("IPv4: another packet was taken for this ping")
	}
	if !quotesEcho(false, q4, dst4, 1, 9, false) {
		t.Error("IPv4: the ID was compared although it cannot be")
	}

	dst6 := netip.MustParseAddr("2001:db8::7")
	q6 := make([]byte, 48)
	q6[0], q6[6] = 0x60, 58
	copy(q6[24:], dst6.AsSlice())
	q6[40] = 128
	q6[44], q6[45] = 0x12, 0x34
	q6[46], q6[47] = 0x00, 0x09
	if !quotesEcho(true, q6, dst6.WithZone("eth0"), 0x1234, 9, true) {
		t.Error("IPv6: own echo request not recognised")
	}
	if quotesEcho(true, q6, dst6, 0x1234, 8, true) {
		t.Error("IPv6: another packet was taken for this ping")
	}
}

// A hop limit of one ends at the first router, which says so.
func TestICMPTTLExpired(t *testing.T) {
	r := probe(t, "1.1.1.1", Options{Timeout: 2 * time.Second, Size: 32, TTL: 1})
	if r.Status == StatusTimeout || r.OK {
		t.Skipf("no router answered: %+v", r)
	}
	if r.Status != "TTL expired" || !r.ReplyIP.IsValid() {
		t.Errorf("%+v", r)
	}
}
