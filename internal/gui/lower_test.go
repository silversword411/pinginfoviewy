// SPDX-License-Identifier: GPL-3.0-or-later

package gui

import (
	"testing"
	"time"

	"github.com/silversword411/pinginfoviewy/internal/config"
	"github.com/silversword411/pinginfoviewy/internal/monitor"
)

// recs makes pings 1..len(ok), a second apart; RTT falls as Seq rises.
func recs(from uint64, ok ...bool) []monitor.Record {
	out := make([]monitor.Record, len(ok))
	for i, v := range ok {
		seq := from + uint64(i)
		out[i] = monitor.Record{Seq: seq, Time: time.Unix(int64(seq), 0), OK: v, RTT: time.Duration(100-seq) * time.Millisecond}
	}
	return out
}

func (d *lowerData) addAll(r []monitor.Record, mode int) {
	_, fresh := d.take(r, mode)
	d.lines = append(d.lines, fresh...)
	d.resort()
}

func seqs(d *lowerData) []uint64 {
	out := make([]uint64, len(d.lines))
	for row := range out {
		out[row] = d.at(row).rec.Seq
	}
	return out
}

func equal(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestLowerModes(t *testing.T) {
	in := recs(1, true, true, false, false, false, true)
	var all, failed, changes lowerData
	all.addAll(in, config.PaneAll)
	failed.addAll(in, config.PaneFailedOnly)
	changes.addAll(in[:1], config.PaneChanges)
	grew, fresh := changes.take(in[1:], config.PaneChanges)
	changes.lines = append(changes.lines, fresh...)
	if !equal(seqs(&all), []uint64{1, 2, 3, 4, 5, 6}) {
		t.Errorf("all: %v", seqs(&all))
	}
	if !equal(seqs(&failed), []uint64{3, 4, 5}) {
		t.Errorf("failed only: %v", seqs(&failed))
	}
	if !grew || !equal(seqs(&changes), []uint64{1, 3, 6}) {
		t.Errorf("changes: grew %v, %v", grew, seqs(&changes))
	}
	if l := changes.lines[1]; l.count != 3 || !l.last.Equal(time.Unix(5, 0)) {
		t.Errorf("failed run: %d pings to %v", l.count, l.last)
	}
}

func TestLowerOrder(t *testing.T) {
	var d lowerData
	d.addAll(recs(1, true, false, true, true), config.PaneAll)
	for _, c := range []struct {
		sort int
		want []uint64
	}{
		{0, []uint64{1, 2, 3, 4}},
		{config.JoinSort(0, true), []uint64{4, 3, 2, 1}},
		{config.JoinSort(3, false), []uint64{2, 4, 3, 1}}, // failed first, then by ping time
		{config.JoinSort(3, true), []uint64{1, 3, 4, 2}},
	} {
		d.sort = c.sort
		d.resort()
		if got := seqs(&d); !equal(got, c.want) {
			t.Errorf("sort %d: %v, want %v", c.sort, got, c.want)
		}
		rows := d.rowsOf(append(c.want, 99))
		for i, row := range rows[:len(c.want)] {
			if row != i {
				t.Errorf("sort %d: ping %d is in row %d, want %d", c.sort, c.want[i], row, i)
			}
		}
		if rows[len(c.want)] != -1 {
			t.Errorf("sort %d: a missing ping is in row %d", c.sort, rows[len(c.want)])
		}
	}
}

func TestLowerTrim(t *testing.T) {
	var d lowerData
	d.addAll(recs(1, make([]bool, 111)...), config.PaneAll)
	if !over(len(d.lines), 100) || over(110, 100) || over(1000000, 0) {
		t.Error("over is wrong about the slack")
	}
	d.trim(100)
	if len(d.lines) != 100 || d.lines[0].rec.Seq != 12 {
		t.Errorf("%d lines from ping %d", len(d.lines), d.lines[0].rec.Seq)
	}
}

// Lines merged into a sorted order land where a full sort puts them.
func TestLowerMerge(t *testing.T) {
	var d, whole lowerData
	d.sort = config.JoinSort(3, true)
	whole.sort = d.sort
	d.addAll(recs(1, true, false, true), config.PaneAll)
	n := len(d.lines)
	_, fresh := d.take(recs(4, false, true, true), config.PaneAll)
	d.lines = append(d.lines, fresh...)
	d.merge(n)
	whole.addAll(recs(1, true, false, true, false, true, true), config.PaneAll)
	if !equal(seqs(&d), seqs(&whole)) {
		t.Errorf("merged %v, sorted %v", seqs(&d), seqs(&whole))
	}
}
