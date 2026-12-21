// SPDX-License-Identifier: GPL-3.0-or-later

// Package netinfo finds this machine's own address and default gateway,
// for the host list offered on the first launch. It never sends packets.
package netinfo

import (
	"bufio"
	"encoding/binary"
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// PublicDNS is the well-known outside address in the first host list.
const PublicDNS = "1.1.1.1"

// DefaultHosts is the host list for a first launch: a LAN group with
// the loopback addresses, this machine and its default gateway, then an
// Internet group with PublicDNS. An address that cannot be found is
// left out.
func DefaultHosts() string { return hostList(LocalIP(), Gateway()) }

func hostList(local, gateway string) string {
	var b strings.Builder
	seen := map[string]bool{"": true}
	group := ""
	add := func(what string, addrs ...string) {
		header := false
		for _, addr := range addrs {
			if seen[addr] {
				continue
			}
			seen[addr] = true
			if group != "" {
				b.WriteString("Group: " + group + "\n")
				group = ""
			}
			if !header {
				b.WriteString("# " + what + "\n")
				header = true
			}
			b.WriteString(addr + "\n")
		}
	}
	group = "LAN"
	add("Loopback", "127.0.0.1", "::1")
	add("This computer", local)
	add("Default gateway", gateway)
	group = "Internet"
	add("Cloudflare DNS", PublicDNS)
	return b.String()
}

// LocalIP is the IPv4 address this machine uses to reach the internet,
// or failing that its first address on a network; "" when it has none.
func LocalIP() string {
	// Connecting a UDP socket only picks the route; nothing is sent.
	if c, err := net.Dial("udp4", PublicDNS+":53"); err == nil {
		defer c.Close()
		if a, ok := c.LocalAddr().(*net.UDPAddr); ok && usable(a.IP) {
			return a.IP.String()
		}
	}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && usable(n.IP) {
			return n.IP.String()
		}
	}
	return ""
}

func usable(ip net.IP) bool {
	return !ip.IsUnspecified() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast()
}

// Gateway is the IPv4 default gateway, or "" when there is none.
func Gateway() string { return gateway() }

// parseProcRoute reads Linux's /proc/net/route:
//
//	Iface  Destination  Gateway   Flags  RefCnt  Use  Metric  Mask ...
//	wlan0  00000000     0101A8C0  0003   0       0    600     00000000 ...
//
// The addresses are the kernel's network-order words printed as native
// integers.
func parseProcRoute(text string) string {
	const rtfUp, rtfGateway = 0x1, 0x2
	best := newBest()
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		flags, err1 := strconv.ParseUint(f[3], 16, 32)
		gw, err2 := strconv.ParseUint(f[2], 16, 32)
		metric, err3 := strconv.Atoi(f[6])
		if err1 != nil || err2 != nil || err3 != nil || flags&rtfUp == 0 || flags&rtfGateway == 0 {
			continue
		}
		var b [4]byte
		binary.NativeEndian.PutUint32(b[:], uint32(gw))
		best.offer(netip.AddrFrom4(b), metric)
	}
	return best.String()
}

// parseRoutePrint reads the output of Windows's "route print -4":
//
//	Network Destination        Netmask          Gateway       Interface  Metric
//	          0.0.0.0          0.0.0.0      192.168.1.1    192.168.1.50     25
//
// A directly connected default route has "On-link" as its gateway.
func parseRoutePrint(text string) string {
	best := newBest()
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[0] != "0.0.0.0" || f[1] != "0.0.0.0" {
			continue
		}
		gw, err1 := netip.ParseAddr(f[2])
		metric, err2 := strconv.Atoi(f[4])
		if err1 == nil && err2 == nil {
			best.offer(gw, metric)
		}
	}
	return best.String()
}

// parseRouteGet reads the output of macOS's "route -n get default":
//
//	 route to: default
//	  gateway: 192.168.1.1
//	interface: en0
func parseRouteGet(text string) string {
	best := newBest()
	for _, line := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "gateway" {
			if gw, err := netip.ParseAddr(strings.TrimSpace(v)); err == nil {
				best.offer(gw, 0)
			}
		}
	}
	return best.String()
}

// bestRoute keeps the usable gateway with the lowest metric; the first
// one wins a tie.
type bestRoute struct {
	addr   netip.Addr
	metric int
}

func newBest() *bestRoute { return &bestRoute{} }

func (b *bestRoute) offer(gw netip.Addr, metric int) {
	if !gw.Is4() || gw.IsUnspecified() {
		return
	}
	if !b.addr.IsValid() || metric < b.metric {
		b.addr, b.metric = gw, metric
	}
}

func (b *bestRoute) String() string {
	if !b.addr.IsValid() {
		return ""
	}
	return b.addr.String()
}
