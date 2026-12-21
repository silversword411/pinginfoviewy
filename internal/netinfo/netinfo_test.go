// SPDX-License-Identifier: GPL-3.0-or-later

package netinfo

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"testing"
)

// procAddr prints an address the way /proc/net/route does.
func procAddr(s string) string {
	a := netip.MustParseAddr(s).As4()
	return fmt.Sprintf("%08X", binary.NativeEndian.Uint32(a[:]))
}

func TestParseProcRoute(t *testing.T) {
	head := "Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n"
	row := func(dst, gw, flags string, metric int, mask string) string {
		return fmt.Sprintf("eth0\t%s\t%s\t%s\t0\t0\t%d\t%s\t0\t0\t0\n", procAddr(dst), procAddr(gw), flags, metric, procAddr(mask))
	}
	text := head +
		row("0.0.0.0", "10.0.0.1", "0003", 600, "0.0.0.0") +
		row("0.0.0.0", "192.168.1.1", "0003", 100, "0.0.0.0") +
		row("0.0.0.0", "192.168.9.9", "0002", 1, "0.0.0.0") + // not up
		row("0.0.0.0", "0.0.0.0", "0001", 0, "0.0.0.0") + // on-link
		row("192.168.1.0", "192.168.1.254", "0003", 0, "255.255.255.0")
	if got := parseProcRoute(text); got != "192.168.1.1" {
		t.Errorf("gateway is %q", got)
	}
	if got := parseProcRoute(head); got != "" {
		t.Errorf("gateway without a default route is %q", got)
	}
}

func TestParseRoutePrint(t *testing.T) {
	text := "IPv4 Route Table\r\n===========\r\nActive Routes:\r\n" +
		"Network Destination        Netmask          Gateway       Interface  Metric\r\n" +
		"          0.0.0.0          0.0.0.0         On-link        10.8.0.2      5\r\n" +
		"          0.0.0.0          0.0.0.0         10.0.0.1       10.0.0.7     50\r\n" +
		"          0.0.0.0          0.0.0.0      192.168.1.1    192.168.1.50     25\r\n" +
		"        127.0.0.0        255.0.0.0         On-link       127.0.0.1    331\r\n"
	if got := parseRoutePrint(text); got != "192.168.1.1" {
		t.Errorf("gateway is %q", got)
	}
}

func TestParseRouteGet(t *testing.T) {
	text := "   route to: default\ndestination: default\n       mask: default\n    gateway: 192.168.1.1\n  interface: en0\n"
	if got := parseRouteGet(text); got != "192.168.1.1" {
		t.Errorf("gateway is %q", got)
	}
	if got := parseRouteGet("route: writing to routing socket: not in table\n"); got != "" {
		t.Errorf("gateway without a default route is %q", got)
	}
}

func TestHostList(t *testing.T) {
	for _, c := range []struct{ local, gw, want string }{
		{"192.168.1.50", "192.168.1.1", "Group: LAN\n# Loopback\n127.0.0.1\n::1\n# This computer\n192.168.1.50\n# Default gateway\n192.168.1.1\nGroup: Internet\n# Cloudflare DNS\n1.1.1.1\n"},
		{"", "", "Group: LAN\n# Loopback\n127.0.0.1\n::1\nGroup: Internet\n# Cloudflare DNS\n1.1.1.1\n"},
		{"1.1.1.1", "1.1.1.1", "Group: LAN\n# Loopback\n127.0.0.1\n::1\n# This computer\n1.1.1.1\n"},
	} {
		if got := hostList(c.local, c.gw); got != c.want {
			t.Errorf("hostList(%q, %q) = %q, want %q", c.local, c.gw, got, c.want)
		}
	}
}
