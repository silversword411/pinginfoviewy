// SPDX-License-Identifier: GPL-3.0-or-later

package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	qt "github.com/mappu/miqt/qt6"

	"github.com/silversword411/pinginfoviewy/internal/actions"
	"github.com/silversword411/pinginfoviewy/internal/config"
	"github.com/silversword411/pinginfoviewy/internal/export"
	"github.com/silversword411/pinginfoviewy/internal/monitor"
)

// Status icons, indexes into app.icons.
const (
	iconIdle = iota
	iconOK
	iconFail
	iconOff
)

type rowItem struct {
	item   *qt.QTreeWidgetItem
	cells  []string
	icon   int
	hidden bool
	group  string
}

func (a *app) buildWindow() {
	a.win = qt.NewQMainWindow2()
	a.items = map[uint64]*rowItem{}
	a.byPtr = map[unsafe.Pointer]uint64{}
	a.groups = map[string]*qt.QTreeWidgetItem{}

	a.tree = qt.NewQTreeWidget2()
	a.tree.SetHeaderLabels(colTitles())
	a.tree.SetSelectionMode(qt.QAbstractItemView__ExtendedSelection)
	a.tree.SetUniformRowHeights(true)
	a.tree.SetAllColumnsShowFocus(true)
	h := a.tree.Header()
	h.SetSectionsClickable(true)
	h.SetSectionsMovable(true)
	h.SetStretchLastSection(false)
	cw := a.tree.FontMetrics().HorizontalAdvance("0")
	for i := range colTitles() {
		a.tree.SetColumnWidth(i, a.defaultColumnWidth(i))
	}
	a.spark = map[uint64][]int32{}
	a.green, a.red = qt.NewQColor6("#22c55e"), qt.NewQColor6("#ef4444")
	graph := qt.NewQStyledItemDelegate2(a.win.QObject)
	graph.OnPaint(a.paintGraph)
	a.tree.SetItemDelegateForColumn(graphCol, graph.QAbstractItemDelegate)
	h.OnSectionResized(func(i, _, _ int) {
		if i == graphCol {
			a.graphResized()
		}
	})
	h.OnSectionClicked(func(i int) {
		if i >= len(monitor.Columns) {
			return // the graph cannot be sorted
		}
		a.cfg.Sort = clickSort(a.cfg.Sort, i)
		a.sortChanged()
	})
	h.SetContextMenuPolicy(qt.CustomContextMenu)
	h.OnCustomContextMenuRequested(func(pos *qt.QPoint) {
		a.clickedID, a.clickedCol = 0, h.LogicalIndexAtWithPos(pos)
		a.popupMenu(h.MapToGlobalWithQPoint(pos))
	})
	a.tree.OnItemSelectionChanged(func() {
		id := uint64(0)
		if sel := a.tree.SelectedItems(); len(sel) > 0 {
			id = a.byPtr[sel[0].UnsafePointer()]
		}
		if id != a.lowerID {
			a.lowerID = id
			a.resetLower()
		}
		a.updateEditActions()
	})
	a.tree.SetContextMenuPolicy(qt.CustomContextMenu)
	a.tree.OnCustomContextMenuRequested(a.contextMenu)

	a.buildLower(cw)

	a.split = qt.NewQSplitter3(qt.Vertical)
	a.split.AddWidget(a.tree.QWidget)
	a.split.AddWidget(a.lower.QWidget)
	a.split.SetStretchFactor(0, 3)
	a.split.SetStretchFactor(1, 1)
	a.win.SetCentralWidget(a.split.QWidget)

	a.status = qt.NewQLabel2()
	a.win.StatusBar().AddWidget(a.status.QWidget)

	a.win.OnCloseEvent(func(super func(*qt.QCloseEvent), ev *qt.QCloseEvent) {
		a.quit()
		super(ev)
	})
	// The desktop theme can change while the program runs.
	a.win.OnChangeEvent(func(super func(*qt.QEvent), ev *qt.QEvent) {
		super(ev)
		if ev.Type() == qt.QEvent__PaletteChange {
			a.tintIcons()
		}
	})
	a.win.SetAcceptDrops(true)
	a.win.OnDragEnterEvent(func(super func(*qt.QDragEnterEvent), ev *qt.QDragEnterEvent) {
		if ev.MimeData().HasUrls() {
			ev.AcceptProposedAction()
		}
	})
	a.win.OnDropEvent(func(super func(*qt.QDropEvent), ev *qt.QDropEvent) {
		if urls := ev.MimeData().Urls(); len(urls) > 0 && urls[0].IsLocalFile() {
			ev.AcceptProposedAction()
			a.loadFile(urls[0].ToLocalFile())
		}
	})
}

// clickSort is the sort value after a click on a column header: a new
// column sorts ascending, the same column again reverses.
func clickSort(sort, column int) int {
	if col, desc := config.SplitSort(sort); col == column {
		return config.JoinSort(column, !desc)
	}
	return config.JoinSort(column, false)
}

func (a *app) buildMenus() {
	bar := a.win.MenuBar()
	action := func(menu *qt.QMenu, text, key string, fn func()) *qt.QAction {
		act := qt.NewQAction5(text, a.win.QObject)
		if key != "" {
			act.SetShortcut(qt.NewQKeySequence2(key))
		}
		act.OnTriggered(fn)
		menu.AddAction(act)
		return act
	}
	// toggle binds a checkable menu item to a boolean setting.
	toggle := func(menu *qt.QMenu, text string, field *bool, apply func()) *qt.QAction {
		act := qt.NewQAction5(text, a.win.QObject)
		act.SetCheckable(true)
		act.SetChecked(*field)
		act.OnTriggered(func() {
			*field = act.IsChecked()
			a.commit()
			if apply != nil {
				apply()
			}
		})
		menu.AddAction(act)
		a.syncs = append(a.syncs, func() { act.SetChecked(*field) })
		return act
	}
	// choice binds a group of exclusive menu items to an integer setting;
	// values[n] is what the setting holds when labels[n] is picked.
	choice := func(menu *qt.QMenu, field *int, values []int, labels []string, apply func()) {
		group := qt.NewQActionGroup(a.win.QObject)
		for n, l := range labels {
			i := values[n]
			act := qt.NewQAction5(l, a.win.QObject)
			act.SetCheckable(true)
			act.SetChecked(*field == i)
			group.AddAction(act)
			menu.AddAction(act)
			act.OnTriggered(func() {
				*field = i
				a.commit()
				if apply != nil {
					apply()
				}
			})
			a.syncs = append(a.syncs, func() { act.SetChecked(*field == i) })
		}
	}

	file := bar.AddMenuWithTitle("&File")
	// The ping profiles, listed afresh each time the menu opens. The item
	// with a shortcut is made once and belongs to the window, so the
	// shortcut works before the menu was ever opened.
	profiles := file.AddMenuWithTitle("Pro&files")
	a.actNewProfile = action(profiles, "&New From File...", "Ctrl+L", a.importProfile)
	a.win.AddAction(a.actNewProfile)
	profiles.OnAboutToShow(func() { a.fillProfileMenu(profiles) })
	opts := action(file, "&Ping Options...", "F6", a.pingOptions)
	a.themed(opts, "configure", qt.QStyle__SP_FileDialogDetailedView)
	file.AddSeparator()
	a.actReset = action(file, "&Reset", "Ctrl+R", func() {
		a.mon.Reset()
		a.resetLower()
	})
	a.themed(a.actReset, "view-refresh", qt.QStyle__SP_BrowserReload)
	a.actStart = action(file, "&Start Pinging", "F7", a.mon.Start)
	a.themed(a.actStart, "media-playback-start", qt.QStyle__SP_MediaPlay)
	a.actStop = action(file, "S&top Pinging", "F8", a.mon.Stop)
	a.themed(a.actStop, "media-playback-stop", qt.QStyle__SP_MediaStop)
	file.AddSeparator()
	a.actDisable = action(file, "&Disable Selected Items", "", func() { a.setDisabled(true) })
	a.actEnable = action(file, "&Enable Selected Items", "", func() { a.setDisabled(false) })
	file.AddSeparator()
	a.actSave = action(file, "Sa&ve Selected Items...", "Ctrl+S", a.saveSelected)
	a.themed(a.actSave, "document-save", qt.QStyle__SP_DialogSaveButton)
	a.actProps = action(file, "P&roperties", "", a.properties)
	// The main Enter key is Return to Qt; Enter is the keypad's.
	a.actProps.SetShortcuts([]qt.QKeySequence{*qt.NewQKeySequence2("Alt+Return"), *qt.NewQKeySequence2("Alt+Enter")})
	file.AddSeparator()
	exit := action(file, "E&xit", "Ctrl+Q", a.quit)
	a.themed(exit, "application-exit", qt.QStyle__SP_DialogCloseButton)
	a.themed(a.actProps, "document-properties", qt.QStyle__SP_FileDialogInfoView)

	edit := bar.AddMenuWithTitle("&Edit")
	a.actFind = action(edit, "&Find", "Ctrl+F", a.find)
	a.themed(a.actFind, "edit-find", qt.QStyle__SP_FileDialogContentsView)
	a.actCopy = action(edit, "&Copy Selected Items", "Ctrl+C", a.copySelected)
	copyAct := a.actCopy
	a.themed(copyAct, "edit-copy", qt.QStyle__SP_FileDialogContentsView)
	edit.AddSeparator()
	action(edit, "Select &All", "Ctrl+A", a.tree.SelectAll)
	action(edit, "&Deselect All", "Ctrl+D", a.tree.ClearSelection)

	view := bar.AddMenuWithTitle("&View")
	a.viewMenu = view
	// redraw makes the next refresh set every cell again.
	redraw := func() {
		for _, ri := range a.items {
			ri.cells, ri.icon = nil, -1
		}
		a.resetLower()
	}
	// The View menu follows the original PingInfoView down to Refresh;
	// the items it does not have come after.
	sortBy := view.AddMenuWithTitle("&Sort By")
	sortAct := sortBy.MenuAction()
	a.themed(sortAct, "view-sort-ascending", qt.QStyle__SP_ArrowDown)
	sortGroup := qt.NewQActionGroup(a.win.QObject)
	sortAction := func(title string, key int) *qt.QAction {
		act := action(sortBy, title, "", func() {
			_, desc := config.SplitSort(a.cfg.Sort)
			a.cfg.Sort = config.JoinSort(key, desc)
			a.sortChanged()
		})
		act.SetCheckable(true)
		sortGroup.AddAction(act)
		return act
	}
	for i, c := range monitor.Columns {
		a.sortActs = append(a.sortActs, sortAction(c.Title, i))
	}
	sortBy.AddSeparator()
	a.sortDesc = action(sortBy, "Descending", "", func() {
		col, _ := config.SplitSort(a.cfg.Sort)
		a.cfg.Sort = config.JoinSort(col, a.sortDesc.IsChecked())
		a.sortChanged()
	})
	a.sortDesc.SetCheckable(true)
	toggle(view, "Show &Grid Lines", &a.cfg.ShowGridLines, a.applyView)
	toggle(view, "Show &Tooltips", &a.cfg.ShowInfoTip, redraw)
	toggle(view, "&Hide Disabled Items", &a.cfg.HideDisabledItems, nil)
	toggle(view, "&Mark Odd/Even Rows", &a.cfg.MarkOddEvenRows, a.applyView)
	toggle(view, "&Black Background", &a.cfg.BlackBackground, a.applyView)
	view.AddSeparator()
	a.actHTMLAll = action(view, "HTML Report - All Items", "", func() { a.htmlReport(a.sorted()) })
	a.actHTMLSel = action(view, "HTML Report - Selected Items", "", func() { a.htmlReport(a.selectedRows()) })
	view.AddSeparator()
	a.actChoose = action(view, "C&hoose Columns...", "F4", a.chooseColumns)
	a.actAutoSize = action(view, "&Auto Size Columns", "Ctrl++", func() { a.autoSizeColumns(false) })
	action(view, "Auto Size Columns+Headers", "Shift++", func() { a.autoSizeColumns(true) })
	view.AddSeparator()
	a.actRefresh = action(view, "&Refresh", "F5", func() {
		a.sortDirty = true
		a.refresh()
		a.refreshLower()
	})
	view.AddSeparator()
	cols := view.AddMenuWithTitle("&Columns")
	var colActs []*qt.QAction
	for i, title := range colTitles() {
		act := qt.NewQAction5(title, a.win.QObject)
		act.SetCheckable(true)
		act.OnTriggered(func() { a.tree.SetColumnHidden(i, !act.IsChecked()) })
		cols.AddAction(act)
		colActs = append(colActs, act)
	}
	cols.OnAboutToShow(func() {
		for i, act := range colActs {
			act.SetChecked(!a.tree.IsColumnHidden(i))
		}
	})

	// The Options menu follows the original PingInfoView item for item;
	// the MAC address items, which it does not have, come last.
	options := bar.AddMenuWithTitle("&Options")
	a.optMenu = options
	choice(options.AddMenuWithTitle("&Display Mode"), &a.cfg.DisplayMode,
		[]int{config.ShowAll, config.ShowFailed, config.ShowSucceeded},
		[]string{"Show All Hosts", "Show Only Failed Hosts", "Show Only Succeeded Hosts"}, nil)
	toggle(options, "&High Resolution Ping Time", &a.cfg.HighResolutionTimer, a.resetLower)
	toggle(options, "Show Time In &GMT", &a.cfg.ShowTimeInGMT, redraw)
	toggle(options, "&Mark Failed Pings", &a.cfg.MarkFailedPings, redraw)
	toggle(options, "Always On T&op", &a.cfg.AlwaysOnTop, a.applyView)
	options.AddSeparator()
	toggle(options, "&Beep On Failed Pings", &a.cfg.BeepOnFailed, nil)
	toggle(options, "Beep On Succeeded Pings (After &Failure)", &a.cfg.BeepOnSuccess, nil)
	options.AddSeparator()
	// Starting hidden needs the tray icon to get the window back.
	var hidden *qt.QAction
	syncHidden := func() { hidden.SetEnabled(a.cfg.TrayIcon) }
	toggle(options, "Put Icon On &Tray", &a.cfg.TrayIcon, func() {
		a.setTray(a.cfg.TrayIcon)
		syncHidden()
	})
	hidden = toggle(options, "Start As Hi&dden", &a.cfg.StartAsHidden, nil)
	syncHidden()
	a.syncs = append(a.syncs, syncHidden)
	options.AddSeparator()
	toggle(options, "&Resolve IP Addresses", &a.cfg.ResolveAddresses, nil)
	toggle(options, "Show &Lower Pane", &a.cfg.ShowLowerPane, a.applyView)
	toggle(options, "&Auto Scroll Lower Pane", &a.cfg.AutoScrollLowerPane, nil)
	toggle(options, "&Sort On Every Update", &a.cfg.SortOnEveryUpdate, nil)
	toggle(options, "Add Header Line To &CSV/Tab-Delimited File", &a.cfg.AddExportHeaderLine, nil)
	options.AddSeparator()
	action(options, "Select Another Fo&nt", "", func() {
		ok := false
		f := qt.QFontDialog_GetFont4(&ok, a.tree.Font(), a.win.QWidget)
		if ok {
			a.cfg.QtFont = f.ToString()
			a.commit()
			a.applyView()
		}
	})
	action(options, "&Use Default Font", "", func() {
		a.cfg.QtFont = ""
		a.commit()
		a.applyView()
	})
	options.AddSeparator()
	toggle(options, "Update MAC Addr&esses", &a.cfg.UpdateMACAddresses, nil)
	choice(options.AddMenuWithTitle("MAC Address Forma&t"), &a.cfg.MacAddressFormat, []int{1, 2, 3},
		[]string{"XX-XX-XX-XX-XX-XX", "xx:xx:xx:xx:xx:xx", "XXXXXXXXXXXX"}, nil)
	options.AddSeparator()
	action(options, "Ad&vanced Options", "F9", a.advancedOptions)
	options.AddSeparator()
	// The settings sets are the saved configurations, listed afresh each
	// time the menu opens. The items with a shortcut belong to the window.
	sets := options.AddMenuWithTitle("Sett&ings Sets")
	loadSet := action(sets, "&Load...", "Ctrl+Shift+L", func() {
		if path := qt.QFileDialog_GetOpenFileName4(a.win.QWidget, "Load Settings Set", config.Dir(),
			"Configuration files (*.cfg);;All files (*)"); path != "" {
			a.openConfig(path)
		}
	})
	saveSet := action(sets, "Save &As...", "Ctrl+Shift+S", a.saveConfigAs)
	a.win.AddAction(loadSet)
	a.win.AddAction(saveSet)
	sets.OnAboutToShow(func() {
		sets.Clear()
		paths := config.List()
		if !slices.Contains(paths, a.cfgPath) {
			paths = append(paths, a.cfgPath)
		}
		for _, path := range paths {
			act := qt.NewQAction5(strings.ReplaceAll(config.Name(path), "&", "&&"), sets.QObject)
			act.SetCheckable(true)
			act.SetChecked(path == a.cfgPath)
			act.SetToolTip(path)
			act.OnTriggered(func() {
				if path != a.cfgPath {
					a.openConfig(path)
				}
			})
			sets.AddAction(act)
		}
		sets.AddSeparator()
		sets.AddAction(loadSet)
		sets.AddAction(saveSet)
	})

	help := bar.AddMenuWithTitle("&Help")
	action(help, "Copy &Diagnostics Report", "", func() {
		qt.QGuiApplication_Clipboard().SetText(a.mon.Report())
		a.win.StatusBar().ShowMessage2("Report copied to the clipboard", 4000)
	})
	action(help, "&About", "", func() {
		qt.QMessageBox_About(a.win.QWidget, "About "+Title, "<h3>"+Title+" "+a.version+"</h3>"+
			"<p>Pings many hosts at once and shows the results in a table.</p>"+
			"<p>An independent open-source program for Linux, macOS and Windows, modelled on the "+
			"behaviour of NirSoft PingInfoView. It is not affiliated with or endorsed by NirSoft.</p>"+
			"<p>Copyright &copy; 2026 silversword411<br>License: GNU GPL version 3 or later. "+
			"This program comes with ABSOLUTELY NO WARRANTY.</p>"+
			"<p>Settings file:<br>"+a.cfgPath+"</p>")
	})

	tb := a.win.AddToolBarWithTitle("Main")
	tb.SetMovable(false)
	for _, act := range []*qt.QAction{opts, a.actStart, a.actStop, a.actReset, nil, a.actSave, copyAct,
		a.actProps, a.actFind, nil, sortAct, exit} {
		if act == nil {
			tb.AddSeparator()
		} else {
			tb.AddAction(act)
		}
	}
	// The Sort By button opens its list of columns on a plain click.
	if w := tb.WidgetForAction(sortAct); w != nil {
		btn := qt.UnsafeNewQToolButton(w.UnsafePointer())
		btn.SetPopupMode(qt.QToolButton__InstantPopup)
		btn.SetToolTip("Sort By")
	}
	tb.AddSeparator()
	tb.AddWidget(qt.NewQLabel3(" Profile: ").QWidget)
	a.profileBox = qt.NewQComboBox2()
	a.profileBox.SetSizeAdjustPolicy(qt.QComboBox__AdjustToContents)
	a.profileBox.SetToolTip("Ping profile: the saved host list being pinged")
	a.profileBox.OnActivated(func(index int) {
		switch {
		case index == 0:
			a.switchProfile("")
		case index <= len(a.profileNames):
			a.switchProfile(a.profileNames[index-1])
		}
	})
	tb.AddWidget(a.profileBox.QWidget)
	a.updateEditActions()
}

// autoSizeColumns fits every data column to its cells, and with headers
// also to its title.
func (a *app) autoSizeColumns(headers bool) {
	for i := range monitor.Columns {
		if headers {
			a.tree.ResizeColumnToContents(i)
		} else if w := a.tree.SizeHintForColumn(i); w > 0 && !a.tree.IsColumnHidden(i) {
			a.tree.SetColumnWidth(i, w)
		}
	}
}

// graphCol is the Ping Graph column. It exists only in the window, after
// the data columns, so it never appears in exports or sorting.
var graphCol = len(monitor.Columns)

// colTitles lists every column of the upper pane.
func colTitles() []string { return append(monitor.Titles(), "Ping Graph") }

// defaultColumnWidth is the width in pixels of a column in a fresh
// installation: room for its title and for typical contents.
func (a *app) defaultColumnWidth(col int) int {
	if col >= len(monitor.Columns) {
		return 170 // the graph
	}
	fm := a.tree.FontMetrics()
	c := monitor.Columns[col]
	return max(c.Width*fm.HorizontalAdvance("0"), fm.HorizontalAdvance(c.Title)) + 24
}

// defaultColumnOrder is the left-to-right order of a fresh installation:
// the graph sits right after the addresses.
func defaultColumnOrder() []int {
	order := []int{0, 1, graphCol}
	for i := 2; i < graphCol; i++ {
		order = append(order, i)
	}
	return order
}

// The graph's geometry in pixels: the width of a bar, the space between
// two bars and the margin on either side of the cell.
const graphBar, graphGap, graphMargin = 3, 1, 3

// graphResized has the monitor keep as many pings as the graph column
// can show at its current width.
func (a *app) graphResized() {
	if a.mon != nil {
		a.mon.SetRecentLen((a.tree.ColumnWidth(graphCol) - 2*graphMargin) / (graphBar + graphGap))
	}
}

// paintGraph draws a host's recent pings as bars: green with a height
// relative to the slowest ping shown, full-height red for a failure.
func (a *app) paintGraph(super func(*qt.QPainter, *qt.QStyleOptionViewItem, *qt.QModelIndex),
	p *qt.QPainter, opt *qt.QStyleOptionViewItem, index *qt.QModelIndex) {
	super(p, opt, index) // background and selection
	samples := a.spark[index.DataWithRole(int(qt.UserRole)).ToULongLong()]
	const bar, gap = graphBar, graphGap
	r := opt.Rect()
	x, y, w, h := r.X()+graphMargin, r.Y()+2, r.Width()-2*graphMargin, r.Height()-4
	n := min(len(samples), w/(bar+gap))
	if n <= 0 || h < 4 {
		return
	}
	samples = samples[len(samples)-n:]
	// Scale to the slowest ping, but never below 1 ms, so the jitter of
	// a fast local host does not look like spikes.
	peak := int32(1000)
	for _, s := range samples {
		peak = max(peak, s)
	}
	for _, s := range samples {
		if s < 0 {
			p.FillRect5(x, y, bar, h, a.red)
		} else {
			bh := max(2, int(int64(s)*int64(h)/int64(peak)))
			p.FillRect5(x, y+h-bh, bar, bh, a.green)
		}
		x += bar + gap
	}
}

// applyView applies the appearance settings.
func (a *app) applyView() {
	sheet, grid := "", "palette(mid)"
	if a.cfg.BlackBackground {
		sheet, grid = "QTreeView { background: #000000; color: #ffffff; alternate-background-color: #1e1e1e; }", "#404040"
	}
	if a.cfg.ShowGridLines {
		// Styling the items takes the selection colours with it, so they
		// are named again.
		sheet += " QTreeView::item { border: 0px solid " + grid + "; border-right-width: 1px; border-bottom-width: 1px; }" +
			" QTreeView::item:selected { background: palette(highlight); color: palette(highlighted-text); }"
	}
	font := qt.NewQFont()
	if a.cfg.QtFont != "" {
		font.FromString(a.cfg.QtFont)
	}
	a.tree.SetStyleSheet(sheet)
	// The lower pane is a table view, which draws its own grid.
	sheet = "QTableView { gridline-color: " + grid + "; }"
	if a.cfg.BlackBackground {
		sheet += " QTableView { background: #000000; color: #ffffff; alternate-background-color: #1e1e1e; }"
	}
	a.lower.SetStyleSheet(sheet)
	a.lower.SetShowGrid(a.cfg.ShowGridLines)
	for _, t := range []*qt.QAbstractItemView{a.tree.QAbstractItemView, a.lower.QAbstractItemView} {
		t.SetAlternatingRowColors(a.cfg.MarkOddEvenRows)
		t.SetFont(font)
	}
	a.lower.VerticalHeader().SetDefaultSectionSize(a.lower.FontMetrics().Height() + 6)
	a.lower.SetVisible(a.cfg.ShowLowerPane)
	title := a.cfg.WindowTitle
	if title == "" {
		title = Title
	}
	if a.cfgPath != config.DefaultPath() {
		title += " [" + config.Name(a.cfgPath) + "]"
	}
	if a.profileActive() {
		title += " - " + a.cfg.QtProfile
	}
	a.refreshProfiles()
	a.win.SetWindowTitle(title)
	// Changing a window flag hides the window; show it again after.
	visible := a.win.IsVisible()
	a.win.SetWindowFlag2(qt.WindowStaysOnTopHint, a.cfg.AlwaysOnTop)
	if visible {
		a.win.Show()
	}
}

func (a *app) sortChanged() {
	a.sortDirty = true
	a.showSort()
	a.commit()
}

// showSort shows the sort order of both panes in their headers and in
// the Sort By menu. The order of the host list shows no indicator.
func (a *app) showSort() {
	indicate := func(h *qt.QHeaderView, sort int, shown bool) (int, bool) {
		col, desc := config.SplitSort(sort)
		shown = shown && col < h.Count()
		h.SetSortIndicatorShown(shown)
		if shown {
			order := qt.AscendingOrder
			if desc {
				order = qt.DescendingOrder
			}
			h.SetSortIndicator(col, order)
		}
		return col, desc
	}
	col, desc := indicate(a.tree.Header(), a.cfg.Sort, a.cfg.Sort != config.SortNone)
	if col < len(a.sortActs) {
		a.sortActs[col].SetChecked(true)
	}
	a.sortDesc.SetChecked(desc)
	indicate(a.lower.HorizontalHeader(), a.cfg.PingsSort, a.cfg.PingsSort != 0)
}

// refresh redraws the upper pane from the monitor.
func (a *app) refresh() {
	rows := a.mon.Rows()
	a.rows = rows
	var sb strings.Builder
	for i := range rows {
		sb.WriteString(strconv.FormatUint(rows[i].ID, 10) + "\x00" + rows[i].Group + "\x00")
	}
	if shape := sb.String(); shape != a.shape {
		a.shape = shape
		a.rebuild(rows)
	}
	d := monitor.DisplayOf(&a.cfg)
	for i := range rows {
		r := &rows[i]
		ri := a.items[r.ID]
		cells := monitor.Cells(r, d)
		for c, s := range cells {
			if ri.cells == nil || ri.cells[c] != s {
				ri.item.SetText(c, s)
				if !a.cfg.ShowInfoTip {
					s = ""
				}
				ri.item.SetToolTip(c, s)
			}
		}
		ri.cells = cells
		a.spark[r.ID] = r.Recent
		icon := iconIdle
		switch {
		case r.Disabled:
			icon = iconOff
		case r.HasLast && r.LastOK:
			icon = iconOK
		case r.HasLast:
			icon = iconFail
		}
		if icon != ri.icon {
			ri.icon = icon
			ri.item.SetIcon(0, a.icons[icon])
			a.mark(ri.item, len(cells), icon == iconFail)
		}
		hidden := (a.cfg.HideDisabledItems && r.Disabled) ||
			(a.cfg.DisplayMode == config.ShowSucceeded && icon != iconOK) ||
			(a.cfg.DisplayMode == config.ShowFailed && icon != iconFail)
		if hidden != ri.hidden {
			ri.hidden = hidden
			ri.item.SetHidden(hidden)
		}
	}
	a.updateEditActions()
	a.tree.Viewport().Update() // the graph has no text change to trigger a repaint
	if a.sortDirty || a.cfg.SortOnEveryUpdate || a.order == nil {
		a.sortDirty = false
		a.sort()
	}
}

// mark shows a failed row in red when Mark Failed Pings is on.
func (a *app) mark(it *qt.QTreeWidgetItem, columns int, failed bool) {
	brush := qt.NewQBrush() // no brush: the default text colour
	if failed && a.cfg.MarkFailedPings {
		brush = qt.NewQBrush3(a.red)
	}
	for c := range columns {
		it.SetForeground(c, brush)
	}
}

// rebuild recreates every item after the host list changed. Hosts without
// a group come first, then one expandable item per group.
func (a *app) rebuild(rows []monitor.Row) {
	selected := map[uint64]bool{}
	for _, it := range a.tree.SelectedItems() {
		selected[a.byPtr[it.UnsafePointer()]] = true
	}
	a.tree.Clear()
	a.items = map[uint64]*rowItem{}
	a.byPtr = map[unsafe.Pointer]uint64{}
	a.groups = map[string]*qt.QTreeWidgetItem{}
	a.order = nil
	a.spark = map[uint64][]int32{}
	counts := map[string]int{}
	for i := range rows {
		counts[rows[i].Group]++
	}
	a.tree.SetRootIsDecorated(len(counts) > 1 || counts[""] == 0)
	root := a.tree.InvisibleRootItem()
	add := func(r *monitor.Row, parent *qt.QTreeWidgetItem) {
		it := qt.NewQTreeWidgetItem()
		parent.AddChild(it)
		a.items[r.ID] = &rowItem{item: it, icon: -1, group: r.Group}
		a.byPtr[it.UnsafePointer()] = r.ID
		it.SetData(graphCol, int(qt.UserRole), qt.NewQVariant7(r.ID)) // for paintGraph
		if selected[r.ID] {
			it.SetSelected(true)
		}
	}
	for i := range rows {
		if rows[i].Group == "" {
			add(&rows[i], root)
		}
	}
	bold := qt.NewQFont5(a.tree.Font()) // a copy: Font() is the widget's own
	bold.SetBold(true)
	for i := range rows {
		g := rows[i].Group
		if g == "" {
			continue
		}
		gi := a.groups[g]
		if gi == nil {
			gi = qt.NewQTreeWidgetItem3(a.tree)
			gi.SetText(0, fmt.Sprintf("%s (%d)", g, counts[g]))
			gi.SetFont(0, bold)
			gi.SetFlags(qt.ItemIsEnabled)
			gi.SetFirstColumnSpanned(true)
			gi.SetExpanded(true)
			a.groups[g] = gi
		}
		add(&rows[i], gi)
	}
}

// sorted returns the rows in the current sort order.
func (a *app) sorted() []monitor.Row {
	rows := slices.Clone(a.rows)
	col, desc := config.SplitSort(a.cfg.Sort)
	monitor.Sort(rows, col, desc)
	return rows
}

// sort reorders the items when the sort order differs from what is shown.
func (a *app) sort() {
	rows := a.sorted()
	order := make([]uint64, len(rows))
	for i := range rows {
		order[i] = rows[i].ID
	}
	if slices.Equal(order, a.order) {
		return
	}
	a.order = order
	selected := map[uint64]bool{}
	for _, it := range a.tree.SelectedItems() {
		selected[a.byPtr[it.UnsafePointer()]] = true
	}
	// Taking the items out clears the selection for a moment. Nothing is
	// told about it, or the lower pane would start again on every sort.
	a.tree.BlockSignals(true)
	defer a.tree.BlockSignals(false)
	// Take every host item out, leaving the group items in place so they
	// stay expanded or collapsed, then put the hosts back in order.
	root := a.tree.InvisibleRootItem()
	ungrouped := 0
	for _, ri := range a.items {
		if ri.group == "" {
			ungrouped++
		}
	}
	for i := 0; i < ungrouped; i++ {
		root.TakeChild(0)
	}
	for _, gi := range a.groups {
		gi.TakeChildren()
	}
	next := 0
	for _, id := range order {
		ri := a.items[id]
		if ri.group == "" {
			root.InsertChild(next, ri.item)
			next++
		} else {
			a.groups[ri.group].AddChild(ri.item)
		}
		// Hidden and selected state belong to the view and were lost.
		if ri.hidden {
			ri.item.SetHidden(true)
		}
		if selected[id] {
			ri.item.SetSelected(true)
		}
	}
}

// selectedRows returns the selected hosts in display order.
func (a *app) selectedRows() []monitor.Row {
	byID := map[uint64]*monitor.Row{}
	for i := range a.rows {
		byID[a.rows[i].ID] = &a.rows[i]
	}
	var out []monitor.Row
	for _, id := range a.order {
		if ri := a.items[id]; ri != nil && byID[id] != nil && ri.item.IsSelected() {
			out = append(out, *byID[id])
		}
	}
	return out
}

func (a *app) contextMenu(pos *qt.QPoint) {
	a.clickedID, a.clickedCol = 0, a.tree.ColumnAt(pos.X())
	if it := a.tree.ItemAt(pos); it != nil {
		a.clickedID = a.byPtr[it.UnsafePointer()]
	}
	a.popupMenu(a.tree.Viewport().MapToGlobalWithQPoint(pos))
}

// popupMenu shows the right-click menu of the upper pane. Like the
// original PingInfoView it is the same menu on the rows and on the column
// header. The items shared with the main menu are the same actions, so
// they show their shortcuts and are greyed out when they cannot act.
func (a *app) popupMenu(global *qt.QPoint) {
	menu := qt.NewQMenu(a.win.QWidget)
	add := func(text string, fn func()) {
		act := qt.NewQAction5(text, menu.QObject)
		act.OnTriggered(fn)
		menu.AddAction(act)
	}
	menu.AddAction(a.actSave)
	menu.AddAction(a.actCopy)
	add("Copy Clicked Cell", a.copyClickedCell)
	menu.AddSeparator()
	menu.AddAction(a.actDisable)
	menu.AddAction(a.actEnable)
	menu.AddSeparator()
	menu.AddAction(a.actChoose)
	menu.AddAction(a.actAutoSize)
	menu.AddSeparator()
	menu.AddAction(a.actProps)
	menu.AddSeparator()
	menu.AddAction(a.actRefresh)
	custom := false
	for _, m := range a.cfg.CustomMenu {
		if m.Caption == "" {
			continue
		}
		if !custom {
			menu.AddSeparator()
			custom = true
		}
		if m.Caption == "-" {
			menu.AddSeparator()
			continue
		}
		add(m.Caption, func() {
			for _, r := range a.selectedRows() {
				if err := actions.Run(m.Command, monitor.Vars(&r, monitor.DisplayOf(&a.cfg))); err != nil {
					a.win.StatusBar().ShowMessage2(err.Error(), 8000)
				}
			}
		})
	}
	menu.ExecWithPos(global)
	menu.DeleteLater()
}

// copyClickedCell copies the cell that was right-clicked, or the column
// title when the click was on the header.
func (a *app) copyClickedCell() {
	titles := colTitles()
	if a.clickedCol < 0 || a.clickedCol >= len(titles) {
		return
	}
	text := titles[a.clickedCol]
	if ri := a.items[a.clickedID]; ri != nil {
		if a.clickedCol >= len(ri.cells) {
			return // the graph has no text
		}
		text = ri.cells[a.clickedCol]
	}
	qt.QGuiApplication_Clipboard().SetText(text)
}

// updateEditActions greys out the Edit commands that have nothing to
// work on: Find without hosts, Copy without a selection.
func (a *app) updateEditActions() {
	if a.actFind == nil {
		return // the menus are not built yet
	}
	a.actFind.SetEnabled(len(a.rows) > 0)
	selected := len(a.tree.SelectedItems()) > 0
	a.actCopy.SetEnabled(selected)
	a.actHTMLSel.SetEnabled(selected)
	a.actHTMLAll.SetEnabled(len(a.rows) > 0)
	a.actAutoSize.SetEnabled(len(a.rows) > 0)
}

// find asks for a text and selects the next visible host with a cell
// containing it, ignoring case. The search starts after the selected
// host and wraps around, so repeating it steps through the matches.
func (a *app) find() {
	ok := false
	text := qt.QInputDialog_GetText4(a.win.QWidget, "Find", "Find what:", qt.QLineEdit__Normal, a.findText, &ok)
	if !ok || text == "" {
		return
	}
	a.findText = text
	needle := strings.ToLower(text)
	n := len(a.order)
	start := 0
	for i, id := range a.order {
		if ri := a.items[id]; ri != nil && ri.item.IsSelected() {
			start = i + 1
			break
		}
	}
	for i := range n {
		ri := a.items[a.order[(start+i)%n]]
		if ri == nil || ri.hidden {
			continue
		}
		if slices.ContainsFunc(ri.cells, func(c string) bool { return strings.Contains(strings.ToLower(c), needle) }) {
			a.tree.ClearSelection()
			a.tree.SetCurrentItem(ri.item)
			a.tree.ScrollToItem(ri.item)
			return
		}
	}
	a.win.StatusBar().ShowMessage2("Cannot find \""+text+"\"", 4000)
}

func (a *app) setDisabled(disabled bool) {
	var ids []uint64
	for _, r := range a.selectedRows() {
		ids = append(ids, r.ID)
	}
	a.mon.SetDisabled(ids, disabled)
}

func (a *app) copySelected() {
	var b strings.Builder
	export.Write(&b, export.Tab, a.table(a.selectedRows()))
	qt.QGuiApplication_Clipboard().SetText(b.String())
}

// saveSelected saves the selected hosts in a format chosen by the user.
func (a *app) saveSelected() {
	rows := a.selectedRows()
	if len(rows) == 0 {
		return
	}
	var names []string
	for _, f := range export.Formats {
		names = append(names, f.Name)
	}
	ok := false
	name := qt.QInputDialog_GetItem4(a.win.QWidget, "Save Selected Items", "File format:", names, a.cfg.SaveFilterIndex, false, &ok)
	if !ok {
		return
	}
	a.cfg.SaveFilterIndex = max(slices.Index(names, name), 0)
	a.commit()
	f := export.Formats[a.cfg.SaveFilterIndex]
	path := qt.QFileDialog_GetSaveFileName4(a.win.QWidget, "Save Selected Items", "ping-results."+f.Ext,
		fmt.Sprintf("%s (*.%s);;All files (*)", f.Name, f.Ext))
	if path == "" {
		return
	}
	if err := export.File(path, f.Format, a.table(rows)); err != nil {
		qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
	}
}

func (a *app) htmlReport(rows []monitor.Row) {
	path := filepath.Join(os.TempDir(), config.AppName+"-report.html")
	if err := export.File(path, export.HTML, a.table(rows)); err != nil {
		qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
		return
	}
	qt.QDesktopServices_OpenUrl(qt.QUrl_FromLocalFile(path))
}
