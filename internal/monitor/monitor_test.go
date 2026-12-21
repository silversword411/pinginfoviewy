// SPDX-License-Identifier: GPL-3.0-or-later

package monitor

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/silversword411/pinginfoviewy/internal/arp"
	"github.com/silversword411/pinginfoviewy/internal/config"
	"github.com/silversword411/pinginfoviewy/internal/hosts"
	"github.com/silversword411/pinginfoviewy/internal/ping"
)

func TestApplyStatistics(t *testing.T) {
	var h host
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seq := []struct {
		ok  bool
		rtt time.Duration
	}{{true, 10 * time.Millisecond}, {false, 0}, {false, 0}, {false, 0}, {true, 30 * time.Millisecond}, {false, 0}}
	for i, s := range seq {
		h.apply(Record{Time: t0.Add(time.Duration(i) * 5 * time.Second), OK: s.ok, RTT: s.rtt, TTL: 64, Status: "x"}, RecentLen)
	}
	if h.Succeed != 2 || h.Failed != 4 || h.Total() != 6 {
		t.Errorf("counts %d/%d", h.Succeed, h.Failed)
	}
	if h.ConsecFailed != 1 || h.MaxConsecFailed != 3 {
		t.Errorf("consecutive %d max %d", h.ConsecFailed, h.MaxConsecFailed)
	}
	if h.MaxConsecFailedTime != 10*time.Second {
		t.Errorf("max consecutive time %v", h.MaxConsecFailedTime)
	}
	if h.MinRTT != 10*time.Millisecond || h.MaxRTT != 30*time.Millisecond || h.AvgRTT() != 20*time.Millisecond {
		t.Errorf("rtt min %v max %v avg %v", h.MinRTT, h.MaxRTT, h.AvgRTT())
	}
	if got := Columns[8].Text(&h.Row, Display{}); got != "66.67%" {
		t.Errorf("percent failed %q", got)
	}
	if want := []int32{10000, -1, -1, -1, 30000, -1}; !slices.Equal(h.Recent, want) {
		t.Errorf("recent %v", h.Recent)
	}
	if !h.LastSucceedOn.Equal(t0.Add(20*time.Second)) || !h.LastFailedOn.Equal(t0.Add(25*time.Second)) {
		t.Errorf("timestamps %v %v", h.LastSucceedOn, h.LastFailedOn)
	}
}

func TestConsecutiveKeepsLastValue(t *testing.T) {
	var h host
	for _, ok := range []bool{false, false, true, true} {
		h.apply(Record{Time: time.Now(), OK: ok}, RecentLen)
	}
	if h.ConsecFailed != 2 {
		t.Errorf("consecutive failed count should keep 2 after recovery, got %d", h.ConsecFailed)
	}
}

func TestRecentIsCappedAndNotShared(t *testing.T) {
	var h host
	for i := 0; i < RecentLen+5; i++ {
		h.apply(Record{OK: true, RTT: time.Duration(i) * time.Millisecond}, RecentLen)
	}
	snapshot := h.Recent
	first := snapshot[0]
	h.apply(Record{}, RecentLen)
	if len(h.Recent) != RecentLen || h.Recent[RecentLen-1] != -1 {
		t.Errorf("len %d last %d", len(h.Recent), h.Recent[len(h.Recent)-1])
	}
	if snapshot[0] != first || len(snapshot) != RecentLen {
		t.Errorf("an earlier snapshot was modified")
	}
}

func TestColumnsTable(t *testing.T) {
	if Columns[ColOrder].Title != "Order" {
		t.Fatalf("ColOrder points at %q", Columns[ColOrder].Title)
	}
	rows := []Row{{Order: 1, IP: "10.0.0.10"}, {Order: 2, IP: "10.0.0.9"}, {Order: 3, IP: "10.0.0.100"}}
	Sort(rows, 1, false)
	if rows[0].IP != "10.0.0.9" || rows[2].IP != "10.0.0.100" {
		t.Errorf("IP sort is not numeric: %v", rows)
	}
	Sort(rows, -1, true)
	if rows[0].Order != 1 {
		t.Errorf("default sort is not list order")
	}
	const colDisabled = ColOrder + 1
	if Columns[colDisabled].Title != "Disabled" || Columns[colDisabled+1].Title != "MAC Address" {
		t.Fatalf("Disabled is not between Order and MAC Address: %v", Titles())
	}
	off := Row{Disabled: true}
	if got := Cells(&off, Display{})[colDisabled]; got != "Yes" {
		t.Errorf("Disabled cell = %q, want Yes", got)
	}
	if got := Cells(&Row{}, Display{})[colDisabled]; got != "No" {
		t.Errorf("Disabled cell = %q, want No", got)
	}
	if on, no := Vars(&off, Display{})["Disabled"], Vars(&Row{}, Display{})["Disabled"]; on != "1" || no != "0" {
		t.Errorf("%%Disabled%% = %q and %q, want 1 and 0", on, no)
	}
	rows = []Row{{Order: 1, Disabled: true}, {Order: 2}, {Order: 3, Disabled: true}, {Order: 4}}
	Sort(rows, colDisabled, false)
	if got := []int{rows[0].Order, rows[1].Order, rows[2].Order, rows[3].Order}; !slices.Equal(got, []int{2, 4, 1, 3}) {
		t.Errorf("sort by disabled: order %v", got)
	}
	Sort(rows, colDisabled, true)
	if !rows[0].Disabled || rows[0].Order != 1 || rows[3].Order != 4 {
		t.Errorf("descending sort by disabled: %+v", rows)
	}
}

// TestRunTCP pings a local listener and a closed port.
func TestRunTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer ln.Close()
	open := ln.Addr().(*net.TCPAddr).Port
	ln2, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := ln2.Addr().(*net.TCPAddr).Port
	ln2.Close()

	cfg := config.Default()
	cfg.PingEverySeconds, cfg.ResolveAddresses = 1, false
	cfg.PingTimeout = 4000 // Windows takes about two seconds to refuse a local connection
	m := New(cfg)
	es, errs := hosts.Parse("127.0.0.1:"+strconv.Itoa(open)+" up\n127.0.0.1:"+strconv.Itoa(closed)+" down\n", hosts.Options{DescFormat: true})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	m.SetEntries(es)
	results := make(chan Record, 8)
	m.OnResult = func(_ Row, r Record) { results <- r }
	m.Run(context.Background(), 2)

	rows := m.Rows()
	if rows[0].Succeed != 2 || rows[0].Failed != 0 || rows[0].ReplyIP != "127.0.0.1" {
		t.Errorf("open port: %+v", rows[0])
	}
	if rows[1].Failed != 2 || rows[1].LastStatus != "Connection refused" || rows[1].MaxConsecFailed != 2 {
		t.Errorf("closed port: %+v", rows[1])
	}
	if len(results) != 4 {
		t.Errorf("got %d callbacks", len(results))
	}
	if h := m.History(rows[0].ID, 1); len(h) != 1 || h[0].Seq != 2 {
		t.Errorf("history %+v", h)
	}

	// Keeping statistics across a list update, and resetting them.
	m.SetEntries(es[:1])
	if r := m.Rows(); len(r) != 1 || r[0].Succeed != 2 {
		t.Errorf("after SetEntries: %+v", r)
	}
	m.Reset()
	if r := m.Rows(); r[0].Succeed != 0 || r[0].IP != "127.0.0.1" || len(m.History(r[0].ID, 0)) != 0 {
		t.Errorf("after Reset: %+v", r)
	}
}

// config.SortNone names the Order column without importing this package.
func TestSortNoneIsOrderColumn(t *testing.T) {
	if config.SortNone != ColOrder || Columns[ColOrder].Title != "Order" {
		t.Errorf("config.SortNone is %d, the Order column is %d", config.SortNone, ColOrder)
	}
}

func TestDisplay(t *testing.T) {
	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 2*3600))
	if got := (Display{GMT: true}).Time(ts); got != "2026-01-02 01:04:05" {
		t.Errorf("GMT time %s", got)
	}
	if got := (Display{}).Time(time.Time{}); got != "" {
		t.Errorf("zero time %q", got)
	}
	for format, want := range map[int]string{config.MACDashes: "00-1A-2B-3C-4D-5E", config.MACColons: "00:1a:2b:3c:4d:5e", config.MACPlain: "001A2B3C4D5E"} {
		if got := (Display{MAC: format}).MACAddress("00:1a:2b:3c:4d:5e"); got != want {
			t.Errorf("format %d: %s", format, got)
		}
	}
}

func TestConsecutiveSucceed(t *testing.T) {
	var h host
	for _, ok := range []bool{true, false, false, true, true} {
		h.apply(Record{OK: ok, Time: time.Now()}, RecentLen)
	}
	if h.ConsecSucceed != 2 || h.ConsecFailed != 2 {
		t.Errorf("succeed run %d, failed run %d", h.ConsecSucceed, h.ConsecFailed)
	}
	h.apply(Record{Time: time.Now()}, RecentLen)
	if h.ConsecSucceed != 0 {
		t.Errorf("a failure left the succeed run at %d", h.ConsecSucceed)
	}
}

// The neighbour table gives MAC addresses in capitals; the colon format
// shows them in lower case.
func TestMACColonsIsLowerCase(t *testing.T) {
	if got := (Display{MAC: config.MACColons}).MACAddress("00:1A:2B:3C:4D:5E"); got != "00:1a:2b:3c:4d:5e" {
		t.Errorf("got %s", got)
	}
}

// Two lines naming the same host are two hosts, and both keep their
// statistics when the list is set again.
func TestSetEntriesKeepsDuplicates(t *testing.T) {
	m := New(config.Default())
	es := []hosts.Entry{{Order: 1, Target: "10.0.0.1"}, {Order: 2, Target: "10.0.0.1"}}
	m.SetEntries(es)
	m.hosts[0].Succeed, m.hosts[1].Succeed = 5, 7
	before := m.Rows()
	m.SetEntries(es)
	after := m.Rows()
	for i := range after {
		if after[i].ID != before[i].ID || after[i].Succeed != before[i].Succeed {
			t.Errorf("host %d: was %d/%d, is %d/%d", i, before[i].ID, before[i].Succeed, after[i].ID, after[i].Succeed)
		}
	}
}

// listener returns a host list entry for a local TCP port that accepts.
func listener(t *testing.T) []hosts.Entry {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { ln.Close() })
	return []hosts.Entry{{Order: 1, Target: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port}}
}

// A host enters the neighbour table when it answers, which is after the
// table was read for the pass, so the last pass reads it again.
func TestMACAfterSinglePass(t *testing.T) {
	calls := 0
	neighTable = func() map[string]string {
		if calls++; calls == 1 {
			return nil
		}
		return map[string]string{"127.0.0.1": "00:1A:2B:3C:4D:5E"}
	}
	defer func() { neighTable = arp.Table }()
	cfg := config.Default()
	cfg.ResolveAddresses = false
	m := New(cfg)
	m.SetEntries(listener(t))
	m.Run(context.Background(), 1)
	if r := m.Rows(); r[0].Succeed != 1 || r[0].MAC != "00:1A:2B:3C:4D:5E" {
		t.Errorf("%+v", r[0])
	}
}

// Settings that were never sanitized must not hang or crash the loop.
func TestRunWithoutConcurrencyLimit(t *testing.T) {
	cfg := config.Default()
	cfg.ResolveAddresses, cfg.UpdateMACAddresses, cfg.MaxConcurrentPings = false, false, 0
	m := New(cfg)
	m.SetEntries(listener(t))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m.Run(ctx, 1)
	if r := m.Rows(); r[0].Succeed != 1 {
		t.Errorf("%+v", r[0])
	}
}

// A shorter interval applies at once, not after the old one has run out.
func TestIntervalChangeAppliesAtOnce(t *testing.T) {
	cfg := config.Default()
	cfg.ResolveAddresses, cfg.UpdateMACAddresses, cfg.PingEverySeconds = false, false, 3600
	m := New(cfg)
	m.SetEntries(listener(t))
	results := make(chan Record, 8)
	m.OnResult = func(_ Row, r Record) { results <- r }
	m.Start()
	defer m.Stop()
	wait := func(what string) {
		select {
		case <-results:
		case <-time.After(5 * time.Second):
			t.Fatalf("no %s ping", what)
		}
	}
	wait("first")
	cfg.PingEverySeconds = 1
	m.SetSettings(cfg)
	wait("second")
}

// A ping that outlives Stop (an ICMP ping waits out its timeout) must not
// make the next run skip its host.
func TestRestartPingsHostsStillInFlight(t *testing.T) {
	pingFunc = func(context.Context, netip.Addr, int, ping.Options) ping.Result {
		time.Sleep(300 * time.Millisecond)
		return ping.Result{OK: true, Status: ping.StatusOK}
	}
	defer func() { pingFunc = ping.Ping }()
	cfg := config.Default()
	cfg.ResolveAddresses, cfg.UpdateMACAddresses, cfg.PingEvery = false, false, false
	m := New(cfg)
	m.SetEntries([]hosts.Entry{{Order: 1, Target: "192.0.2.1"}})
	m.Start()
	time.Sleep(50 * time.Millisecond)
	m.Stop()
	m.Start()
	for i := 0; i < 100 && m.Running(); i++ {
		time.Sleep(20 * time.Millisecond)
	}
	if r := m.Rows(); r[0].Succeed != 1 {
		t.Errorf("pinged %d times", r[0].Total())
	}
}

func TestRecentFollowsTheGraph(t *testing.T) {
	m := New(config.Settings{})
	for _, c := range []struct{ set, want int }{{1, RecentLen}, {300, 300}, {1 << 20, maxRecentLen}} {
		if m.SetRecentLen(c.set); m.recent != c.want {
			t.Errorf("SetRecentLen(%d) keeps %d, want %d", c.set, m.recent, c.want)
		}
	}
	var h host
	for i := 0; i < 400; i++ {
		h.apply(Record{OK: true, RTT: time.Duration(i) * time.Millisecond}, 300)
	}
	if len(h.Recent) != 300 || h.Recent[299] != 399000 {
		t.Errorf("wide: len %d last %d", len(h.Recent), h.Recent[len(h.Recent)-1])
	}
	h.apply(Record{}, RecentLen) // the column was narrowed
	if len(h.Recent) != RecentLen || h.Recent[RecentLen-1] != -1 || h.Recent[RecentLen-2] != 399000 {
		t.Errorf("narrowed: len %d tail %v", len(h.Recent), h.Recent[len(h.Recent)-2:])
	}
}
