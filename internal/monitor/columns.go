// SPDX-License-Identifier: GPL-3.0-or-later

package monitor

import (
	"cmp"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/silversword411/pinginfoviewy/internal/config"
)

// TimeLayout is used for every timestamp shown or exported.
const TimeLayout = "2006-01-02 15:04:05"

// Display is how values are shown, in the window and in saved files.
type Display struct {
	HiRes bool // ping times with microsecond precision
	GMT   bool // times in GMT instead of local time
	MAC   int  // one of the config.MAC* formats
}

// DisplayOf returns the display options of the settings.
func DisplayOf(c *config.Settings) Display {
	return Display{HiRes: c.HighResolutionTimer, GMT: c.ShowTimeInGMT, MAC: c.MacAddressFormat}
}

// Time formats a timestamp; the zero time is blank.
func (d Display) Time(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	if d.GMT {
		t = t.UTC()
	}
	return t.Format(TimeLayout)
}

// MACAddress formats a MAC address given as aa:bb:cc:dd:ee:ff.
func (d Display) MACAddress(mac string) string {
	switch d.MAC {
	case config.MACDashes:
		return strings.ToUpper(strings.ReplaceAll(mac, ":", "-"))
	case config.MACPlain:
		return strings.ToUpper(strings.ReplaceAll(mac, ":", ""))
	}
	return strings.ToLower(mac)
}

// Column describes one table column.
type Column struct {
	Title string
	Var   string // name used as %Var% in commands
	// Text formats the cell.
	Text func(r *Row, d Display) string
	// Cmp orders two rows by this column.
	Cmp func(a, b *Row) int
	// Width is the default column width in characters.
	Width int
}

// FormatRTT formats a round-trip time in milliseconds.
func FormatRTT(d time.Duration, hi bool) string {
	if hi {
		return strconv.FormatFloat(float64(d.Microseconds())/1000, 'f', 3, 64)
	}
	return strconv.FormatInt(d.Milliseconds(), 10)
}

func formatSpan(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	s := int(d.Round(time.Second).Seconds())
	return fmt.Sprintf("%02d:%02d:%02d", s/3600, s/60%60, s%60)
}

func cmpIP(a, b string) int {
	x, _ := netip.ParseAddr(a)
	y, _ := netip.ParseAddr(b)
	return x.Compare(y)
}

func text(get func(*Row) string) (func(*Row, Display) string, func(a, b *Row) int) {
	return func(r *Row, _ Display) string { return get(r) },
		func(a, b *Row) int { return cmp.Compare(strings.ToLower(get(a)), strings.ToLower(get(b))) }
}

func number(get func(*Row) int) (func(*Row, Display) string, func(a, b *Row) int) {
	return func(r *Row, _ Display) string { return strconv.Itoa(get(r)) },
		func(a, b *Row) int { return cmp.Compare(get(a), get(b)) }
}

// rtt columns are blank until the host has answered at least once.
func rtt(get func(*Row) time.Duration) (func(*Row, Display) string, func(a, b *Row) int) {
	return func(r *Row, d Display) string {
			if r.Succeed == 0 {
				return ""
			}
			return FormatRTT(get(r), d.HiRes)
		},
		func(a, b *Row) int { return cmp.Compare(get(a), get(b)) }
}

func when(get func(*Row) time.Time) (func(*Row, Display) string, func(a, b *Row) int) {
	return func(r *Row, d Display) string { return d.Time(get(r)) },
		func(a, b *Row) int { return get(a).Compare(get(b)) }
}

func col(title, v string, width int, t func(*Row, Display) string, c func(a, b *Row) int) Column {
	return Column{Title: title, Var: v, Width: width, Text: t, Cmp: c}
}

// ColOrder is the index of the Order column in Columns.
const ColOrder = 19

// Columns lists the table columns in their default order.
var Columns = func() []Column {
	c := []Column{}
	add := func(title, v string, width int, t func(*Row, Display) string, cm func(a, b *Row) int) {
		c = append(c, col(title, v, width, t, cm))
	}
	t, cm := text(func(r *Row) string { return r.HostName })
	add("Host Name", "HostName", 24, t, cm)
	t, _ = text(func(r *Row) string { return r.Address() })
	add("IP Address", "IPAddress", 18, t, func(a, b *Row) int {
		return cmp.Or(cmpIP(a.IP, b.IP), cmp.Compare(a.Port, b.Port))
	})
	t, _ = text(func(r *Row) string { return r.ReplyIP })
	add("Reply IP Address", "ReplyIPAddress", 18, t, func(a, b *Row) int { return cmpIP(a.ReplyIP, b.ReplyIP) })
	t, cm = number(func(r *Row) int { return r.Succeed })
	add("Succeed Count", "SucceedCount", 8, t, cm)
	t, cm = number(func(r *Row) int { return r.Failed })
	add("Failed Count", "FailedCount", 8, t, cm)
	t, cm = number(func(r *Row) int { return r.ConsecFailed })
	add("Consecutive Failed Count", "ConsecutiveFailedCount", 8, t, cm)
	t, cm = number(func(r *Row) int { return r.MaxConsecFailed })
	add("Max Consecutive Failed Count", "MaxConsecutiveFailedCount", 8, t, cm)
	add("Max Consecutive Failed Time", "MaxConsecutiveFailedTime", 9,
		func(r *Row, _ Display) string { return formatSpan(r.MaxConsecFailedTime) },
		func(a, b *Row) int { return cmp.Compare(a.MaxConsecFailedTime, b.MaxConsecFailedTime) })
	add("% Failed", "PercentFailed", 10,
		func(r *Row, _ Display) string {
			if r.Total() == 0 {
				return ""
			}
			return strconv.FormatFloat(r.PercentFailed(), 'f', 2, 64) + "%"
		},
		func(a, b *Row) int { return cmp.Compare(a.PercentFailed(), b.PercentFailed()) })
	t, cm = number(func(r *Row) int { return r.Total() })
	add("Total Sent Pings", "TotalSentPings", 8, t, cm)
	t, cm = text(func(r *Row) string { return r.LastStatus })
	add("Last Ping Status", "LastPingStatus", 22, t, cm)
	add("Last Ping Time", "LastPingTime", 11,
		func(r *Row, d Display) string {
			if !r.HasLast || !r.LastOK {
				return ""
			}
			return FormatRTT(r.LastRTT, d.HiRes)
		},
		func(a, b *Row) int { return cmp.Compare(a.LastRTT, b.LastRTT) })
	add("Last Ping TTL", "LastPingTTL", 10,
		func(r *Row, _ Display) string {
			if r.LastTTL == 0 {
				return ""
			}
			return strconv.Itoa(r.LastTTL)
		},
		func(a, b *Row) int { return cmp.Compare(a.LastTTL, b.LastTTL) })
	t, cm = rtt(func(r *Row) time.Duration { return r.AvgRTT() })
	add("Average Ping Time", "AveragePingTime", 11, t, cm)
	t, cm = text(func(r *Row) string { return r.Description })
	add("Description", "Description", 24, t, cm)
	t, cm = when(func(r *Row) time.Time { return r.LastSucceedOn })
	add("Last Succeed On", "LastSucceedOn", 20, t, cm)
	t, cm = when(func(r *Row) time.Time { return r.LastFailedOn })
	add("Last Failed On", "LastFailedOn", 20, t, cm)
	t, cm = rtt(func(r *Row) time.Duration { return r.MinRTT })
	add("Minimum Ping Time", "MinimumPingTime", 11, t, cm)
	t, cm = rtt(func(r *Row) time.Duration { return r.MaxRTT })
	add("Maximum Ping Time", "MaximumPingTime", 11, t, cm)
	t, cm = number(func(r *Row) int { return r.Order })
	add("Order", "Order", 7, t, cm)
	add("Disabled", "Disabled", 8,
		func(r *Row, _ Display) string {
			if r.Disabled {
				return "Yes"
			}
			return "No"
		},
		func(a, b *Row) int { // enabled hosts first
			switch {
			case a.Disabled == b.Disabled:
				return 0
			case b.Disabled:
				return -1
			}
			return 1
		})
	_, cm = text(func(r *Row) string { return r.MAC })
	add("MAC Address", "MACAddress", 18, func(r *Row, d Display) string { return d.MACAddress(r.MAC) }, cm)
	return c
}()

// Titles returns the column headers.
func Titles() []string {
	out := make([]string, len(Columns))
	for i, c := range Columns {
		out[i] = c.Title
	}
	return out
}

// Cells formats one row for display or export.
func Cells(r *Row, d Display) []string {
	out := make([]string, len(Columns))
	for i, c := range Columns {
		out[i] = c.Text(r, d)
	}
	return out
}

// Vars returns the %Variable% values of a row for commands.
func Vars(r *Row, d Display) map[string]string {
	out := map[string]string{}
	for _, c := range Columns {
		out[c.Var] = c.Text(r, d)
	}
	out["Disabled"] = "0" // commands get 0 or 1, not the column's Yes or No
	if r.Disabled {
		out["Disabled"] = "1"
	}
	out["IPAddress"] = r.IP // without the TCP port
	out["Port"] = ""
	if r.Port != 0 {
		out["Port"] = strconv.Itoa(r.Port)
	}
	return out
}

// Sort orders rows by a column; ties keep list order. A value that is
// not a column sorts by list order.
func Sort(rows []Row, column int, descending bool) {
	var c func(a, b *Row) int
	switch {
	case column < 0 || column >= len(Columns):
		c, descending = Columns[ColOrder].Cmp, false
	default:
		c = Columns[column].Cmp
	}
	sortStable(rows, func(a, b *Row) int {
		n := c(a, b)
		if descending {
			n = -n
		}
		return cmp.Or(n, cmp.Compare(a.Order, b.Order))
	})
}
