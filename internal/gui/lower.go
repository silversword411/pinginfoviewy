// SPDX-License-Identifier: GPL-3.0-or-later

package gui

import (
	"cmp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	qt "github.com/mappu/miqt/qt6"

	"github.com/silversword411/pinginfoviewy/internal/config"
	"github.com/silversword411/pinginfoviewy/internal/monitor"
)

var lowerHeaders = []string{"Sent On", "Status", "Reply IP Address", "Ping Time", "TTL", "Pings Count"}

// lowerLine is one line of the lower pane: a ping, or in "status changes"
// mode a run of count pings with the same outcome, from rec to last.
type lowerLine struct {
	rec   monitor.Record
	count int
	last  time.Time
}

// cell is the text of a column. Nothing is formatted until a line is
// on screen.
func (l *lowerLine) cell(col int, d monitor.Display, changes bool) string {
	switch col {
	case 0:
		if l.count > 1 {
			return d.Time(l.rec.Time) + " - " + d.Time(l.last)
		}
		return d.Time(l.rec.Time)
	case 1:
		return l.rec.Status
	case 2:
		return l.rec.ReplyIP
	case 3:
		if l.rec.OK {
			return monitor.FormatRTT(l.rec.RTT, d.HiRes)
		}
	case 4:
		if l.rec.OK && l.rec.TTL > 0 {
			return strconv.Itoa(l.rec.TTL)
		}
	case 5:
		if changes {
			return strconv.Itoa(l.count)
		}
	}
	return ""
}

// lowerData holds every line of the lower pane and the order the rows
// are shown in. It knows nothing of Qt.
type lowerData struct {
	lines []lowerLine // oldest first
	sort  int         // a config PingsSort value
	order []int32     // row to line, when sorted by a column other than the time
}

// take turns new records into lines. Records that continue the last run
// of "status changes" mode are counted into it (grew); the lines that
// have to be added are returned, not added.
func (d *lowerData) take(recs []monitor.Record, mode int) (grew bool, fresh []lowerLine) {
	for _, r := range recs {
		if mode == config.PaneFailedOnly && r.OK {
			continue
		}
		if mode == config.PaneChanges {
			last := (*lowerLine)(nil)
			if n := len(fresh); n > 0 {
				last = &fresh[n-1]
			} else if n := len(d.lines); n > 0 {
				last, grew = &d.lines[n-1], grew || d.lines[n-1].rec.OK == r.OK
			}
			if last != nil && last.rec.OK == r.OK {
				last.count++
				last.last = r.Time
				continue
			}
		}
		fresh = append(fresh, lowerLine{rec: r, count: 1, last: r.Time})
	}
	return grew, fresh
}

// over tells whether n lines are enough beyond limit to be cut back to
// it. The slack keeps the cut from happening on every ping.
func over(n, limit int) bool { return limit > 0 && n > limit+limit/10 }

// trim drops the oldest lines beyond limit.
func (d *lowerData) trim(limit int) {
	if n := len(d.lines); limit > 0 && n > limit {
		d.lines = append(d.lines[:0:0], d.lines[n-limit:]...)
	}
}

// compare orders two lines by the sort column, then by time.
func (d *lowerData) compare(i, j int32) int {
	col, desc := config.SplitSort(d.sort)
	rtt := func(l *lowerLine) time.Duration {
		if !l.rec.OK {
			return -1
		}
		return l.rec.RTT
	}
	x, y := &d.lines[i], &d.lines[j]
	n := 0
	switch col {
	case 1:
		n = strings.Compare(x.rec.Status, y.rec.Status)
	case 2:
		n = strings.Compare(x.rec.ReplyIP, y.rec.ReplyIP)
	case 3:
		n = cmp.Compare(rtt(x), rtt(y))
	case 4:
		n = cmp.Compare(x.rec.TTL, y.rec.TTL)
	case 5:
		n = cmp.Compare(x.count, y.count)
	}
	if n == 0 {
		n = cmp.Compare(i, j) // the lines are in time order
	}
	if desc {
		n = -n
	}
	return n
}

// resort rebuilds the row order after the lines or the sort changed.
func (d *lowerData) resort() {
	d.order = nil
	d.merge(0)
}

// merge puts the lines from index from on, which are new, into the row
// order; the order of the lines before them is kept as it is.
func (d *lowerData) merge(from int) {
	if col, _ := config.SplitSort(d.sort); col == 0 {
		d.order = nil // by time: at computes the row
		return
	}
	fresh := make([]int32, len(d.lines)-from)
	for i := range fresh {
		fresh[i] = int32(from + i)
	}
	slices.SortFunc(fresh, d.compare)
	old := d.order
	d.order = make([]int32, 0, len(d.lines))
	for len(old) > 0 && len(fresh) > 0 {
		if d.compare(old[0], fresh[0]) <= 0 {
			d.order, old = append(d.order, old[0]), old[1:]
		} else {
			d.order, fresh = append(d.order, fresh[0]), fresh[1:]
		}
	}
	d.order = append(append(d.order, old...), fresh...)
}

// at returns the line shown in a row.
func (d *lowerData) at(row int) *lowerLine {
	switch _, desc := config.SplitSort(d.sort); {
	case d.order != nil:
		row = int(d.order[row])
	case desc:
		row = len(d.lines) - 1 - row
	}
	return &d.lines[row]
}

// rowsOf finds the rows of the lines that start with the given pings;
// -1 for a line that is gone.
func (d *lowerData) rowsOf(seqs []uint64) []int {
	rows := make([]int, len(seqs))
	if d.order != nil {
		want := make(map[uint64]int, len(seqs))
		for _, s := range seqs {
			want[s] = -1
		}
		for row, i := range d.order {
			if _, ok := want[d.lines[i].rec.Seq]; ok {
				want[d.lines[i].rec.Seq] = row
			}
		}
		for k, s := range seqs {
			rows[k] = want[s]
		}
		return rows
	}
	_, desc := config.SplitSort(d.sort)
	for k, s := range seqs {
		i := sort.Search(len(d.lines), func(i int) bool { return d.lines[i].rec.Seq >= s })
		switch {
		case i == len(d.lines) || d.lines[i].rec.Seq != s:
			rows[k] = -1
		case desc:
			rows[k] = len(d.lines) - 1 - i
		default:
			rows[k] = i
		}
	}
	return rows
}

// lowerModel serves the lower pane's rows to its view on demand: the
// view asks only for the rows on screen, so the pane can hold every ping
// the monitor keeps without an item for each.
type lowerModel struct {
	*qt.QAbstractTableModel
	a       *app
	data    lowerData
	disp    monitor.Display
	changes bool // "status changes" mode
	root    *qt.QModelIndex
}

func newLowerModel(a *app) *lowerModel {
	m := &lowerModel{QAbstractTableModel: qt.NewQAbstractTableModel(), a: a, root: qt.NewQModelIndex()}
	m.OnRowCount(func(parent *qt.QModelIndex) int {
		if parent.IsValid() {
			return 0
		}
		return len(m.data.lines)
	})
	m.OnColumnCount(func(*qt.QModelIndex) int { return len(lowerHeaders) })
	m.OnHeaderData(func(super func(int, qt.Orientation, int) *qt.QVariant, section int, o qt.Orientation, role int) *qt.QVariant {
		if o == qt.Horizontal && role == int(qt.DisplayRole) && section < len(lowerHeaders) {
			return qt.NewQVariant14(lowerHeaders[section])
		}
		return super(section, o, role)
	})
	m.OnData(func(index *qt.QModelIndex, role int) *qt.QVariant {
		row := index.Row()
		if row < 0 || row >= len(m.data.lines) {
			return qt.NewQVariant()
		}
		l := m.data.at(row)
		switch qt.ItemDataRole(role) {
		case qt.DisplayRole:
			return qt.NewQVariant14(l.cell(index.Column(), m.disp, m.changes))
		case qt.DecorationRole:
			if index.Column() == 0 {
				return a.icons[map[bool]int{true: iconOK, false: iconFail}[l.rec.OK]].ToQVariant()
			}
		case qt.ForegroundRole:
			if !l.rec.OK && a.cfg.MarkFailedPings {
				return qt.NewQBrush3(a.red).ToQVariant()
			}
		}
		return qt.NewQVariant()
	})
	return m
}

// clear empties the pane.
func (m *lowerModel) clear() {
	m.BeginResetModel()
	m.data.lines, m.data.order = nil, nil
	m.EndResetModel()
}

// add shows new ping records, keeping at most about limit lines; 0 is no
// limit.
func (m *lowerModel) add(recs []monitor.Record, mode, limit int) {
	d := &m.data
	d.sort = m.a.cfg.PingsSort
	m.disp, m.changes = monitor.DisplayOf(&m.a.cfg), mode == config.PaneChanges
	n := len(d.lines)
	grew, fresh := d.take(recs, mode)
	cut := over(n+len(fresh), limit)
	if d.sort == 0 && !cut {
		// Oldest first with nothing to drop: the new lines go on the end.
		if grew {
			m.DataChanged(m.Index(n-1, 0, m.root), m.Index(n-1, len(lowerHeaders)-1, m.root))
		}
		if len(fresh) > 0 {
			m.BeginInsertRows(m.root, n, n+len(fresh)-1)
			d.lines = append(d.lines, fresh...)
			m.EndInsertRows()
		}
		return
	}
	if !grew && len(fresh) == 0 {
		return
	}
	m.relayout(func() {
		d.lines = append(d.lines, fresh...)
		switch {
		case cut:
			d.trim(limit)
			d.resort()
		case grew:
			d.resort()
		default:
			d.merge(n)
		}
	})
}

// resort applies a changed sort order.
func (m *lowerModel) resort() {
	m.relayout(func() {
		m.data.sort = m.a.cfg.PingsSort
		m.data.resort()
	})
}

// relayout changes which line each row shows. The view keeps its scroll
// position, and the selection follows its lines to their new rows.
func (m *lowerModel) relayout(change func()) {
	m.LayoutAboutToBeChanged()
	from := m.PersistentIndexList()
	seqs := make([]uint64, len(from))
	for i := range from {
		if row := from[i].Row(); row >= 0 && row < len(m.data.lines) {
			seqs[i] = m.data.at(row).rec.Seq
		}
	}
	change()
	if len(from) > 0 {
		to := make([]qt.QModelIndex, len(from))
		for i, row := range m.data.rowsOf(seqs) {
			if row < 0 {
				to[i] = *qt.NewQModelIndex()
			} else {
				to[i] = m.CreateIndex(row, from[i].Column())
			}
		}
		m.ChangePersistentIndexList(from, to)
	}
	m.LayoutChanged()
}

func (a *app) buildLower(cw int) {
	a.lowerModel = newLowerModel(a)
	// A table view, not a tree view: a tree view lays out every row again
	// whenever one is added, which is too slow for a long history.
	a.lower = qt.NewQTableView2()
	a.lower.SetModel(a.lowerModel.QAbstractItemModel)
	a.lower.SetSelectionBehavior(qt.QAbstractItemView__SelectRows)
	a.lower.SetSelectionMode(qt.QAbstractItemView__ExtendedSelection)
	a.lower.SetWordWrap(false)
	a.lower.SetCornerButtonEnabled(false)
	a.lower.VerticalHeader().Hide()
	a.lower.VerticalHeader().SetSectionResizeMode(qt.QHeaderView__Fixed)
	a.lower.HorizontalHeader().SetHighlightSections(false)
	a.lower.HorizontalHeader().SetStretchLastSection(true)
	a.lower.HorizontalHeader().SetDefaultAlignment(qt.AlignLeft | qt.AlignVCenter)
	for i, w := range []int{42, 28, 22, 10, 6, 11} {
		a.lower.SetColumnWidth(i, w*cw+24)
	}
	a.lower.HorizontalHeader().SetSectionsClickable(true)
	a.lower.HorizontalHeader().OnSectionClicked(func(i int) {
		a.cfg.PingsSort = clickSort(a.cfg.PingsSort, i)
		a.showSort()
		a.commit()
		a.lowerModel.resort()
	})
	a.lower.SetContextMenuPolicy(qt.CustomContextMenu)
	a.lower.OnCustomContextMenuRequested(func(pos *qt.QPoint) {
		menu := qt.NewQMenu(a.win.QWidget)
		act := qt.NewQAction5("Copy Selected Items", menu.QObject)
		act.OnTriggered(a.copyLower)
		menu.AddAction(act)
		menu.ExecWithPos(a.lower.Viewport().MapToGlobalWithQPoint(pos))
		menu.DeleteLater()
	})
}

func (a *app) resetLower() {
	a.lowerModel.clear()
	a.lowerSeq = 0
}

// refreshLower appends the selected host's new ping results.
func (a *app) refreshLower() {
	mode := a.cfg.LowerPaneMode
	if mode != a.lowerMode {
		a.lowerMode = mode
		a.resetLower()
	}
	if !a.cfg.ShowLowerPane || mode == config.PaneNone || a.lowerID == 0 {
		return
	}
	recs := a.mon.History(a.lowerID, a.lowerSeq)
	if len(recs) == 0 {
		return
	}
	a.lowerSeq = recs[len(recs)-1].Seq
	// The pane keeps as many lines as the monitor keeps pings of a host.
	a.lowerModel.add(recs, mode, monitor.HistoryLimit(&a.cfg, len(a.rows)))
	if col, desc := config.SplitSort(a.cfg.PingsSort); a.cfg.AutoScrollLowerPane && col == 0 {
		if desc {
			a.lower.ScrollToTop()
		} else {
			a.lower.ScrollToBottom()
		}
	}
}

// copyLower copies the selected lines, in the order shown.
func (a *app) copyLower() {
	m := a.lowerModel
	var rows []int
	for _, idx := range a.lower.SelectionModel().SelectedRows() {
		if row := idx.Row(); row >= 0 && row < len(m.data.lines) {
			rows = append(rows, row)
		}
	}
	slices.Sort(rows)
	var b strings.Builder
	for _, row := range rows {
		l := m.data.at(row)
		cells := make([]string, len(lowerHeaders))
		for c := range cells {
			cells[c] = l.cell(c, m.disp, m.changes)
		}
		b.WriteString(strings.Join(cells, "\t") + "\n")
	}
	qt.QGuiApplication_Clipboard().SetText(b.String())
}
