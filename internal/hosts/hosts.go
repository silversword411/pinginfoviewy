// SPDX-License-Identifier: GPL-3.0-or-later

// Package hosts parses the host list typed into the Ping Options dialog or
// loaded from a file.
package hosts

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// MaxExpand is the largest number of addresses a single range or CIDR block
// may expand to.
const MaxExpand = 65536

// Entry is one target to ping.
type Entry struct {
	Order       int    // 1-based position in the list as typed
	Target      string // host name or IP address literal
	Port        int    // TCP port; 0 means ICMP
	Description string
	Group       string
}

// Key identifies an entry independently of its description and position.
func (e Entry) Key() string {
	return strings.ToLower(e.Target) + "|" + strconv.Itoa(e.Port)
}

// Label is the target as the user would type it.
func (e Entry) Label() string {
	if e.Port == 0 {
		return e.Target
	}
	if strings.Contains(e.Target, ":") {
		return "[" + e.Target + "]:" + strconv.Itoa(e.Port)
	}
	return e.Target + ":" + strconv.Itoa(e.Port)
}

// Options control how the list is interpreted.
type Options struct {
	// DescFormat treats each line as "target description...". When false,
	// every whitespace/comma separated token on a line is a target.
	DescFormat bool
	// SkipFirst and SkipLast drop the network and broadcast addresses of
	// a CIDR block.
	SkipFirst, SkipLast bool
}

// Parse reads a host list. Lines that cannot be understood are reported in
// errs and skipped; the remaining entries are still returned.
func Parse(text string, o Options) (entries []Entry, errs []error) {
	text = strings.TrimPrefix(text, "\ufeff")
	group := ""
	add := func(target string, port int, desc string) {
		entries = append(entries, Entry{
			Order: len(entries) + 1, Target: target, Port: port,
			Description: desc, Group: group,
		})
	}
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if len(line) >= 6 && strings.EqualFold(line[:6], "group:") {
			group = strings.TrimSpace(line[6:])
			continue
		}
		var tokens []string
		desc := ""
		if o.DescFormat {
			tok, rest, _ := strings.Cut(strings.ReplaceAll(line, "\t", " "), " ")
			tokens, desc = []string{tok}, strings.TrimSpace(rest)
		} else {
			tokens = strings.FieldsFunc(line, func(r rune) bool {
				return r == ' ' || r == '\t' || r == ',' || r == ';'
			})
		}
		for _, tok := range tokens {
			targets, port, err := expand(tok, o)
			if err != nil {
				errs = append(errs, fmt.Errorf("line %d: %w", n+1, err))
				continue
			}
			for _, t := range targets {
				add(t, port, desc)
			}
		}
	}
	return entries, errs
}

// expand turns one token into its targets and optional TCP port.
func expand(tok string, o Options) ([]string, int, error) {
	host, port, err := splitPort(tok)
	if err != nil {
		return nil, 0, err
	}
	if host == "" {
		return nil, 0, fmt.Errorf("%q: missing host", tok)
	}
	if a, b, ok := strings.Cut(host, "-"); ok {
		from, err1 := netip.ParseAddr(a)
		to, err2 := netip.ParseAddr(b)
		if err1 == nil && err2 == nil && from.Is4() && to.Is4() {
			lo, hi := v4(from), v4(to)
			if hi < lo {
				return nil, 0, fmt.Errorf("%q: range end is before its start", tok)
			}
			if hi-lo >= MaxExpand {
				return nil, 0, fmt.Errorf("%q: range is larger than %d addresses", tok, MaxExpand)
			}
			return v4list(lo, hi), port, nil
		}
		// Otherwise it is a host name that happens to contain a dash.
	}
	if strings.Contains(host, "/") {
		p, err := netip.ParsePrefix(host)
		if err != nil {
			return nil, 0, fmt.Errorf("%q: invalid CIDR block", tok)
		}
		if !p.Addr().Is4() {
			return nil, 0, fmt.Errorf("%q: only IPv4 CIDR blocks are supported", tok)
		}
		if p.Bits() < 16 {
			return nil, 0, fmt.Errorf("%q: block is larger than %d addresses", tok, MaxExpand)
		}
		lo := v4(p.Masked().Addr())
		hi := lo + (uint32(1)<<(32-p.Bits()) - 1)
		if p.Bits() < 31 { // /31 and /32 have no network/broadcast address
			if o.SkipFirst {
				lo++
			}
			if o.SkipLast {
				hi--
			}
		}
		return v4list(lo, hi), port, nil
	}
	if a, err := netip.ParseAddr(host); err == nil {
		host = a.String()
	}
	return []string{host}, port, nil
}

// splitPort separates "host:port", "[v6]:port" and bare IPv6 literals.
func splitPort(tok string) (host string, port int, err error) {
	if strings.HasPrefix(tok, "[") {
		end := strings.Index(tok, "]")
		if end < 0 {
			return "", 0, fmt.Errorf("%q: missing ]", tok)
		}
		host = tok[1:end]
		rest := tok[end+1:]
		if rest == "" {
			return host, 0, nil
		}
		if !strings.HasPrefix(rest, ":") {
			return "", 0, fmt.Errorf("%q: unexpected text after ]", tok)
		}
		port, err = parsePort(tok, rest[1:])
		return host, port, err
	}
	if strings.Count(tok, ":") != 1 {
		return tok, 0, nil // no port, or a bare IPv6 address
	}
	h, p, _ := strings.Cut(tok, ":")
	port, err = parsePort(tok, p)
	return h, port, err
}

func parsePort(tok, s string) (int, error) {
	p, err := strconv.Atoi(s)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("%q: invalid port", tok)
	}
	return p, nil
}

func v4(a netip.Addr) uint32 {
	b := a.As4()
	return binary.BigEndian.Uint32(b[:])
}

func v4list(lo, hi uint32) []string {
	var out []string
	for i := uint64(lo); i <= uint64(hi); i++ {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(i))
		out = append(out, netip.AddrFrom4(b).String())
	}
	return out
}
