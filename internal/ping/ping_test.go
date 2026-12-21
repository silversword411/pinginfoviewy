// SPDX-License-Identifier: GPL-3.0-or-later

package ping

import (
	"context"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// These tests need permission to open ICMP sockets; they skip without it.
func probe(t *testing.T, addr string, o Options) Result {
	t.Helper()
	r := Ping(context.Background(), netip.MustParseAddr(addr), 0, o)
	if strings.HasPrefix(r.Status, "Cannot open ICMP socket") {
		t.Skip(r.Status)
	}
	return r
}

func TestICMPLoopback(t *testing.T) {
	r := probe(t, "127.0.0.1", Options{Timeout: time.Second, Size: 32})
	if !r.OK || r.ReplyIP.String() != "127.0.0.1" || r.TTL == 0 || r.RTT <= 0 {
		t.Errorf("%+v", r)
	}
	// A payload too small to carry the matching token still works.
	if r := probe(t, "127.0.0.1", Options{Timeout: time.Second, Size: 0}); !r.OK {
		t.Errorf("size 0: %+v", r)
	}
	if r := probe(t, "127.0.0.1", Options{Timeout: time.Second, Size: 1400, DontFragment: true, TTL: 5}); !r.OK {
		t.Errorf("size 1400 DF: %+v", r)
	}
}

func TestICMPv6Loopback(t *testing.T) {
	r := probe(t, "::1", Options{Timeout: time.Second, Size: 32})
	if !r.OK {
		t.Skipf("no IPv6 loopback: %+v", r)
	}
	if r.ReplyIP.String() != "::1" {
		t.Errorf("%+v", r)
	}
}

func TestICMPTimeout(t *testing.T) {
	// 192.0.2.0/24 is reserved for documentation and never answers.
	start := time.Now()
	r := probe(t, "192.0.2.1", Options{Timeout: 200 * time.Millisecond, Size: 32})
	if r.OK || time.Since(start) > 2*time.Second {
		t.Errorf("%+v after %v", r, time.Since(start))
	}
}

// A source address of either family, right or wrong for the target, must
// give a result and never crash.
func TestICMPSourceAddress(t *testing.T) {
	v4, v6 := netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("::1")
	if r := probe(t, "127.0.0.1", Options{Timeout: time.Second, Size: 32, Source4: v4}); !r.OK {
		t.Errorf("IPv4 source: %+v", r)
	}
	if r := probe(t, "127.0.0.1", Options{Timeout: time.Second, Size: 32, Source4: v6}); r.OK {
		t.Errorf("IPv6 source for an IPv4 ping: %+v", r)
	}
	if r := probe(t, "::1", Options{Timeout: time.Second, Size: 32}); !r.OK {
		t.Skipf("no IPv6 loopback: %+v", r)
	}
	if r := probe(t, "::1", Options{Timeout: time.Second, Size: 32, Source6: v6}); !r.OK {
		t.Errorf("IPv6 source: %+v", r)
	}
	if r := probe(t, "::1", Options{Timeout: time.Second, Size: 32, Source6: v4}); r.OK {
		t.Errorf("IPv4 source for an IPv6 ping: %+v", r)
	}
}
