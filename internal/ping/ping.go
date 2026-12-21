// SPDX-License-Identifier: GPL-3.0-or-later

// Package ping sends a single ICMP echo request or TCP connection probe.
package ping

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"strings"
	"time"
)

// Options for one probe.
type Options struct {
	Timeout      time.Duration
	Size         int // ICMP payload bytes
	TTL          int // 0 keeps the system default
	DontFragment bool
	Source4      netip.Addr // zero value lets the system choose
	Source6      netip.Addr
}

// Result of one probe.
type Result struct {
	OK      bool
	RTT     time.Duration
	TTL     int // TTL / hop limit of the reply; 0 when unknown (TCP)
	ReplyIP netip.Addr
	Status  string
}

const (
	StatusOK      = "Succeeded"
	StatusTimeout = "Request timed out"
)

// Ping probes dst. With port > 0 it measures a TCP connect, otherwise it
// sends an ICMP echo request.
func Ping(ctx context.Context, dst netip.Addr, port int, o Options) Result {
	dst = dst.Unmap()
	if o.Timeout <= 0 {
		o.Timeout = time.Second
	}
	if port > 0 {
		return tcpPing(ctx, dst, port, o)
	}
	return icmpPing(dst, o)
}

func tcpPing(ctx context.Context, dst netip.Addr, port int, o Options) Result {
	d := net.Dialer{Timeout: o.Timeout}
	src := o.Source4
	if dst.Is6() {
		src = o.Source6
	}
	if src.IsValid() {
		d.LocalAddr = &net.TCPAddr{IP: src.AsSlice(), Zone: src.Zone()}
	}
	start := time.Now()
	c, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(dst, uint16(port)).String())
	rtt := time.Since(start)
	if err != nil {
		return Result{Status: describe(err)}
	}
	c.Close()
	return Result{OK: true, RTT: rtt, ReplyIP: dst, Status: StatusOK}
}

// describe turns a network error into a short status line.
func describe(err error) string {
	switch {
	case errors.Is(err, os.ErrDeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		return StatusTimeout
	case errors.Is(err, context.Canceled):
		return "Cancelled"
	case errors.Is(err, errRefused):
		return "Connection refused"
	case errors.Is(err, errHostUnreach):
		return "Destination host unreachable"
	case errors.Is(err, errNetUnreach):
		return "Destination network unreachable"
	case errors.Is(err, errMsgSize):
		return "Packet needs to be fragmented"
	case errors.Is(err, errAccess), errors.Is(err, errPerm):
		return "Permission denied"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return StatusTimeout
	}
	s := err.Error()
	if i := strings.LastIndex(s, ": "); i >= 0 {
		s = s[i+2:]
	}
	if s != "" {
		s = strings.ToUpper(s[:1]) + s[1:]
	}
	return s
}
