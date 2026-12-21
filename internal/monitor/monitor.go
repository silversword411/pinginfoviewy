// SPDX-License-Identifier: GPL-3.0-or-later

// Package monitor pings a list of hosts on a schedule and keeps their
// statistics.
package monitor

import (
	"context"
	"fmt"
	"math"
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/silversword411/pinginfoviewy/internal/arp"
	"github.com/silversword411/pinginfoviewy/internal/config"
	"github.com/silversword411/pinginfoviewy/internal/hosts"
	"github.com/silversword411/pinginfoviewy/internal/ping"
)

// neighTable reads the system neighbour table; tests replace it.
var neighTable = arp.Table

// pingFunc sends one ping; tests replace it.
var pingFunc = ping.Ping

// Record is the outcome of one ping.
type Record struct {
	Seq     uint64 // increases by one per ping of the same host
	Time    time.Time
	OK      bool
	RTT     time.Duration
	TTL     int
	ReplyIP string
	Status  string
	// Recovered marks a succeeded ping that follows a failed one.
	Recovered bool
}

// Row is the state of one host, as shown in the table.
type Row struct {
	ID          uint64 // stable for the life of the host in the list
	Order       int
	Target      string
	Port        int
	Description string
	Group       string
	Disabled    bool

	HostName string
	IP       string
	ReplyIP  string
	MAC      string

	Succeed, Failed        int
	ConsecFailed           int
	ConsecSucceed          int // succeeded pings since the last failed one
	MaxConsecFailed        int
	MaxConsecFailedTime    time.Duration
	HasLast, LastOK        bool
	LastStatus             string
	LastRTT                time.Duration
	LastTTL                int
	SumRTT, MinRTT, MaxRTT time.Duration
	LastSucceedOn          time.Time
	LastFailedOn           time.Time

	// Recent holds the latest pings, oldest first, for the graph: the
	// round-trip time in microseconds, or -1 for a failed ping. The slice
	// is replaced, never modified, so snapshots can share it.
	Recent []int32
}

// RecentLen is the least number of pings kept in Row.Recent, and the
// number kept until SetRecentLen asks for more.
const RecentLen = 120

// maxRecentLen bounds Row.Recent: every ping copies the slice.
const maxRecentLen = 4096

// Total is the number of pings sent.
func (r *Row) Total() int { return r.Succeed + r.Failed }

// PercentFailed is the share of failed pings, 0-100.
func (r *Row) PercentFailed() float64 {
	if r.Total() == 0 {
		return 0
	}
	return float64(r.Failed) * 100 / float64(r.Total())
}

// AvgRTT is the mean round-trip time of the succeeded pings.
func (r *Row) AvgRTT() time.Duration {
	if r.Succeed == 0 {
		return 0
	}
	return r.SumRTT / time.Duration(r.Succeed)
}

// Address is the IP address with the TCP port, when there is one.
func (r *Row) Address() string {
	if r.Port == 0 || r.IP == "" {
		return r.IP
	}
	return netip.AddrPortFrom(netip.MustParseAddr(r.IP), uint16(r.Port)).String()
}

type host struct {
	Row
	isName      bool // Target is a host name, not an IP literal
	addr        netip.Addr
	nameLooked  bool
	consecStart time.Time
	history     []Record
	seq         uint64
	flight      uint64 // the run whose ping of this host is under way, or 0
	started     time.Time
}

// Monitor owns the host list. All methods are safe for concurrent use.
type Monitor struct {
	// OnResult, when set before Start, is called from a ping goroutine
	// after every ping with the host's updated row.
	OnResult func(Row, Record)

	mu      sync.Mutex
	cfg     config.Settings
	hosts   []*host
	recent  int // pings kept in Row.Recent
	nextID  uint64
	neigh   map[string]string
	cancel  context.CancelFunc
	gen     uint64
	runs    uint64 // number of the latest Run
	sem     chan struct{}
	changed chan struct{} // tells a waiting Run that the settings changed
	running atomic.Bool
	active  atomic.Int32
	version atomic.Uint64
}

// New creates a stopped monitor.
func New(cfg config.Settings) *Monitor {
	return &Monitor{cfg: cfg, recent: RecentLen, changed: make(chan struct{}, 1)}
}

// SetRecentLen sets how many pings Row.Recent keeps: as many as the
// graph can show, within RecentLen and a sane maximum. A host follows
// from its next ping.
func (m *Monitor) SetRecentLen(n int) {
	m.mu.Lock()
	m.recent = min(max(n, RecentLen), maxRecentLen)
	m.mu.Unlock()
}

// SetSettings changes the settings; they apply from the next ping.
func (m *Monitor) SetSettings(cfg config.Settings) {
	m.mu.Lock()
	m.cfg = cfg
	m.mu.Unlock()
	select {
	case m.changed <- struct{}{}: // a new interval applies to the wait under way
	default:
	}
}

// SetEntries replaces the host list. Hosts that are also in the new list
// keep their statistics.
func (m *Monitor) SetEntries(entries []hosts.Entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// A host listed more than once is as many hosts, matched in order.
	old := map[string][]*host{}
	for _, h := range m.hosts {
		k := hosts.Entry{Target: h.Target, Port: h.Port}.Key()
		old[k] = append(old[k], h)
	}
	m.hosts = m.hosts[:0:0]
	for _, e := range entries {
		var h *host
		if same := old[e.Key()]; len(same) > 0 {
			h, old[e.Key()] = same[0], same[1:]
		} else {
			m.nextID++
			h = &host{Row: Row{ID: m.nextID, Target: e.Target, Port: e.Port}}
			if a, err := netip.ParseAddr(e.Target); err == nil {
				h.addr, h.IP = a, a.String()
			} else {
				h.isName, h.HostName = true, e.Target
			}
		}
		h.Order, h.Description, h.Group = e.Order, e.Description, e.Group
		m.hosts = append(m.hosts, h)
	}
	m.version.Add(1)
}

// Reset clears every statistic and the ping history.
func (m *Monitor) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, h := range m.hosts {
		r := Row{ID: h.ID, Order: h.Order, Target: h.Target, Port: h.Port,
			Description: h.Description, Group: h.Group, Disabled: h.Disabled,
			HostName: h.HostName, IP: h.IP, MAC: h.MAC}
		h.Row, h.history, h.consecStart = r, nil, time.Time{}
	}
	m.version.Add(1)
}

// SetDisabled enables or disables hosts by ID.
func (m *Monitor) SetDisabled(ids []uint64, disabled bool) {
	set := map[uint64]bool{}
	for _, id := range ids {
		set[id] = true
	}
	m.mu.Lock()
	for _, h := range m.hosts {
		if set[h.ID] {
			h.Disabled = disabled
		}
	}
	m.mu.Unlock()
	m.version.Add(1)
}

// Rows returns a snapshot of every host in list order.
func (m *Monitor) Rows() []Row {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Row, len(m.hosts))
	for i, h := range m.hosts {
		out[i] = h.Row
	}
	return out
}

// HistoryLimit is the number of ping records kept for each of hosts
// hosts: an even share of the accumulated pings limit, at least 100, or
// 0 when there is no limit.
func HistoryLimit(cfg *config.Settings, hosts int) int {
	if !cfg.LimitAccumulatedPings {
		return 0
	}
	return max(100, cfg.MaxAccumulatedPings/max(1, hosts))
}

// History returns the retained ping records of a host with Seq > after.
func (m *Monitor) History(id uint64, after uint64) []Record {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, h := range m.hosts {
		if h.ID == id {
			i := sort.Search(len(h.history), func(i int) bool { return h.history[i].Seq > after })
			return append([]Record(nil), h.history[i:]...)
		}
	}
	return nil
}

// Version changes whenever any row may have changed.
func (m *Monitor) Version() uint64 { return m.version.Load() }

// Running reports whether the ping loop is active.
func (m *Monitor) Running() bool { return m.running.Load() }

// Active is the number of pings currently in flight.
func (m *Monitor) Active() int { return int(m.active.Load()) }

// Report describes the pings in flight, for troubleshooting.
func (m *Monitor) Report() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var b strings.Builder
	n := 0
	for _, h := range m.hosts {
		if h.flight != 0 {
			n++
			fmt.Fprintf(&b, "%-40s in flight for %s\n", hosts.Entry{Target: h.Target, Port: h.Port}.Label(),
				time.Since(h.started).Round(time.Millisecond))
		}
	}
	return fmt.Sprintf("%d hosts, running=%v, %d pings in flight (timeout %d ms)\n%s",
		len(m.hosts), m.running.Load(), n, m.cfg.PingTimeout, b.String())
}

// Start begins pinging in the background. It does nothing when already
// running.
func (m *Monitor) Start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.gen++
	gen := m.gen
	m.running.Store(true)
	go func() {
		m.Run(ctx, 0)
		m.mu.Lock()
		if m.gen == gen && m.cancel != nil { // finished by itself (single pass)
			m.cancel()
			m.cancel = nil
			m.running.Store(false)
		}
		m.mu.Unlock()
		m.version.Add(1)
	}()
}

// Stop ends the loop started by Start. Pings in flight are abandoned and
// their results dropped.
func (m *Monitor) Stop() {
	m.mu.Lock()
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.running.Store(false)
	m.mu.Unlock()
	m.version.Add(1)
}

// Run pings every host once per interval until ctx is cancelled. With
// rounds > 0, or when the PingEvery setting is off, it stops after that
// many passes (one, for PingEvery off) and waits for them to finish.
func (m *Monitor) Run(ctx context.Context, rounds int) {
	// Each run counts its own pings: one WaitGroup shared with a run that
	// was stopped and is still waiting would be used by two at once.
	var wg sync.WaitGroup
	m.mu.Lock()
	m.runs++
	run := m.runs
	m.mu.Unlock()
	for n := 1; ; n++ {
		start := time.Now()
		m.round(ctx, &wg, run)
		m.mu.Lock()
		every := m.cfg.PingEvery
		m.mu.Unlock()
		if rounds == 0 && !every {
			rounds = 1
		}
		if rounds > 0 {
			wg.Wait()
			if n >= rounds {
				// A host enters the neighbour table by answering, after the
				// table was read for this pass, and no later pass will come.
				m.updateMACs()
				return
			}
		}
		for waiting := true; waiting; {
			m.mu.Lock()
			interval := time.Duration(max(m.cfg.PingEverySeconds, 1)) * time.Second
			m.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(interval - time.Since(start)):
				waiting = false
			case <-m.changed: // wait again, by the interval as it is now
			}
		}
	}
}

// updateMACs reads the neighbour table into the hosts' MAC addresses.
func (m *Monitor) updateMACs() {
	m.mu.Lock()
	lookMAC := m.cfg.UpdateMACAddresses
	m.mu.Unlock()
	if !lookMAC {
		return
	}
	neigh := neighTable()
	m.mu.Lock()
	m.neigh = neigh
	for _, h := range m.hosts {
		if mac := neigh[neighKey(h.IP)]; mac != "" {
			h.MAC = mac
		}
	}
	m.mu.Unlock()
	m.version.Add(1)
}

// neighKey is an address as the neighbour table lists it: without the
// zone of a link-local IPv6 address.
func neighKey(ip string) string {
	ip, _, _ = strings.Cut(ip, "%")
	return ip
}

// round starts one ping for every enabled host that is not still waiting
// for its previous one of this run. A ping left over from a run that was
// stopped does not count: its result is dropped, and waiting for it would
// leave the host out.
func (m *Monitor) round(ctx context.Context, wg *sync.WaitGroup, run uint64) {
	m.mu.Lock()
	lookMAC := m.cfg.UpdateMACAddresses
	m.mu.Unlock()
	var neigh map[string]string
	if lookMAC {
		neigh = neighTable()
	}
	m.mu.Lock()
	m.neigh = neigh
	// Pings already waiting keep the semaphore they started with, so a
	// changed limit applies in full once they are done.
	if limit := max(m.cfg.MaxConcurrentPings, 1); cap(m.sem) != limit {
		m.sem = make(chan struct{}, limit)
	}
	sem := m.sem
	var todo []*host
	for _, h := range m.hosts {
		if !h.Disabled && h.flight != run {
			h.flight, h.started = run, time.Now()
			todo = append(todo, h)
		}
	}
	m.mu.Unlock()
	for _, h := range todo {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				m.active.Add(1)
				m.pingHost(ctx, h)
				m.active.Add(-1)
				<-sem
			case <-ctx.Done():
			}
			m.mu.Lock()
			if h.flight == run {
				h.flight = 0
			}
			m.mu.Unlock()
		}()
	}
}

func (m *Monitor) pingHost(ctx context.Context, h *host) {
	m.mu.Lock()
	cfg := m.cfg
	addr, target, port := h.addr, h.Target, h.Port
	resolve := h.isName && (!addr.IsValid() || cfg.ResolveEveryPing)
	lookName := !h.isName && cfg.ResolveAddresses && !h.nameLooked
	m.mu.Unlock()

	timeout := time.Duration(cfg.PingTimeout) * time.Millisecond
	var res ping.Result
	if resolve {
		a, err := lookup(ctx, target, cfg.IPv6, timeout+2*time.Second)
		if err != nil {
			addr, res.Status = netip.Addr{}, "Cannot resolve host name"
		} else {
			addr = a
		}
	}
	if addr.IsValid() {
		src4, _ := netip.ParseAddr(strings.TrimSpace(cfg.IPv4SourceAddress))
		src6, _ := netip.ParseAddr(strings.TrimSpace(cfg.IPv6SourceAddress))
		opts := ping.Options{Timeout: timeout, Size: cfg.PingSize, Source4: src4, Source6: src6}
		if cfg.UseIPOptions {
			opts.TTL, opts.DontFragment = cfg.TTL, cfg.NoFragment
		}
		res = pingFunc(ctx, addr, port, opts)
	}
	if ctx.Err() != nil {
		return // stopped while waiting: not a real result
	}
	now := time.Now()

	m.mu.Lock()
	if resolve {
		h.addr, h.IP = addr, ""
		if addr.IsValid() {
			h.IP = addr.String()
		}
	}
	rec := Record{Time: now, OK: res.OK, RTT: res.RTT, TTL: res.TTL, Status: res.Status,
		Recovered: res.OK && h.HasLast && !h.LastOK}
	if res.ReplyIP.IsValid() {
		rec.ReplyIP = res.ReplyIP.String()
	}
	h.apply(rec, m.recent)
	if mac := m.neigh[neighKey(h.IP)]; mac != "" {
		h.MAC = mac
	}
	h.seq++
	rec.Seq = h.seq
	if cfg.LowerPaneMode != config.PaneNone {
		h.history = append(h.history, rec)
		if limit := HistoryLimit(&cfg, len(m.hosts)); limit > 0 && len(h.history) > limit+limit/10 {
			h.history = append(h.history[:0:0], h.history[len(h.history)-limit:]...)
		}
	}
	row := h.Row
	m.mu.Unlock()
	m.version.Add(1)
	if m.OnResult != nil {
		m.OnResult(row, rec)
	}

	if lookName {
		name := reverse(ctx, addr)
		if ctx.Err() != nil {
			return // stopped during the lookup: look again next time
		}
		m.mu.Lock()
		h.nameLooked, h.HostName = true, name
		m.mu.Unlock()
		m.version.Add(1)
	}
}

// apply folds one ping result into the statistics, keeping the latest
// recent pings for the graph.
func (h *host) apply(rec Record, recent int) {
	sample := int32(-1)
	if rec.OK {
		sample = int32(min(rec.RTT.Microseconds(), math.MaxInt32))
	}
	keep := h.Recent[max(0, len(h.Recent)-recent+1):]
	h.Recent = append(append(make([]int32, 0, len(keep)+1), keep...), sample)
	h.HasLast, h.LastOK, h.LastStatus = true, rec.OK, rec.Status
	if rec.OK {
		h.Succeed++
		h.ConsecSucceed++
		h.LastRTT, h.LastTTL, h.ReplyIP = rec.RTT, rec.TTL, rec.ReplyIP
		h.SumRTT += rec.RTT
		if h.Succeed == 1 || rec.RTT < h.MinRTT {
			h.MinRTT = rec.RTT
		}
		h.MaxRTT = max(h.MaxRTT, rec.RTT)
		h.LastSucceedOn = rec.Time
		// ConsecFailed deliberately keeps its last value until the next
		// failure starts a new run.
		h.consecStart = time.Time{}
		return
	}
	h.Failed++
	h.ConsecSucceed = 0
	h.LastFailedOn = rec.Time
	if h.consecStart.IsZero() {
		h.consecStart, h.ConsecFailed = rec.Time, 0
	}
	h.ConsecFailed++
	h.MaxConsecFailed = max(h.MaxConsecFailed, h.ConsecFailed)
	h.MaxConsecFailedTime = max(h.MaxConsecFailedTime, rec.Time.Sub(h.consecStart))
}

// InFailure reports whether the host's latest run of failures is still
// going on.
func (r *Row) InFailure() bool { return r.HasLast && !r.LastOK }

func lookup(ctx context.Context, name string, preferV6 bool, timeout time.Duration) (netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	network := "ip4"
	if preferV6 {
		network = "ip"
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, network, name)
	if err != nil {
		return netip.Addr{}, err
	}
	if preferV6 {
		for _, a := range addrs {
			if a.Unmap().Is6() {
				return a, nil
			}
		}
	}
	if len(addrs) == 0 {
		return netip.Addr{}, fmt.Errorf("no address for %s", name)
	}
	return addrs[0].Unmap(), nil
}

func reverse(ctx context.Context, a netip.Addr) string {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(ctx, a.String())
	if err != nil || len(names) == 0 {
		return ""
	}
	return strings.TrimSuffix(names[0], ".")
}
