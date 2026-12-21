// SPDX-License-Identifier: GPL-3.0-or-later

package gui

import (
	"net"
	"slices"
	"strconv"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"github.com/silversword411/pinginfoviewy/internal/config"
	"github.com/silversword411/pinginfoviewy/internal/export"
	"github.com/silversword411/pinginfoviewy/internal/monitor"
)

func checkBox(text string, on bool) *qt.QCheckBox {
	c := qt.NewQCheckBox3(text)
	c.SetChecked(on)
	return c
}

func spinBox(lo, hi, value int, suffix string) *qt.QSpinBox {
	s := qt.NewQSpinBox2()
	s.SetRange(lo, hi)
	s.SetValue(value)
	s.SetSuffix(suffix)
	return s
}

// hbox lays widgets out in a row followed by stretchable space.
func hbox(widgets ...*qt.QWidget) *qt.QLayout {
	l := qt.NewQHBoxLayout2()
	for _, w := range widgets {
		l.AddWidget(w)
	}
	l.AddStretch()
	return l.QLayout
}

// fileRow is a path field with a Browse button.
func fileRow(parent *qt.QWidget, path, caption string, save bool) (*qt.QLineEdit, *qt.QLayout) {
	edit := qt.NewQLineEdit3(path)
	browse := qt.NewQPushButton3("Browse...")
	browse.OnClicked(func() {
		var p string
		if save {
			p = qt.QFileDialog_GetSaveFileName3(parent, caption, edit.Text())
		} else {
			p = qt.QFileDialog_GetOpenFileName3(parent, caption, edit.Text())
		}
		if p != "" {
			edit.SetText(p)
		}
	})
	l := qt.NewQHBoxLayout2()
	l.AddWidget2(edit.QWidget, 1)
	l.AddWidget(browse.QWidget)
	return edit, l.QLayout
}

// pingOptions shows the host list and ping settings. OK starts again from
// zero; Update Settings applies the changes and keeps the statistics.
func (a *app) pingOptions() {
	d := a.pingOptionsDialog()
	d.Exec()
	d.DeleteLater()
}

// localAddresses lists this machine's addresses of one family, for the
// source address boxes.
func localAddresses(v6 bool) []string {
	out := []string{""} // empty: let the system choose
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.IsLoopback() || n.IP.IsLinkLocalUnicast() {
			continue
		}
		if is4 := n.IP.To4() != nil; is4 != v6 {
			out = append(out, n.IP.String())
		}
	}
	return out
}

// editableCombo is a drop-down list that also accepts typed text.
func editableCombo(items []string, current string) *qt.QComboBox {
	c := qt.NewQComboBox2()
	c.SetEditable(true)
	c.AddItems(items)
	c.SetCurrentText(current)
	return c
}

// pingOptionsDialog follows the layout of the original program's Ping
// Options window.
func (a *app) pingOptionsDialog() *qt.QDialog {
	d := qt.NewQDialog(a.win.QWidget)
	d.SetWindowTitle("Ping Options")
	d.Resize(640, 740)
	v := qt.NewQVBoxLayout(d.QWidget)
	label := func(text string) *qt.QWidget { return qt.NewQLabel3(text).QWidget }

	listLabel := "Addresses list to ping:"
	if a.profileActive() {
		listLabel = "Addresses list to ping (profile: " + a.cfg.QtProfile + "):"
	}
	v.AddWidget(label(listLabel))
	hostsEdit := qt.NewQPlainTextEdit3(a.hostText)
	hostsEdit.SetLineWrapMode(qt.QPlainTextEdit__NoWrap)
	hostsEdit.SetPlaceholderText("One per line, for example:\n" +
		"192.168.1.1\nrouter.lan\n192.168.1.10-192.168.1.20\n192.168.2.0/24\n" +
		"192.168.1.30:443        (TCP ping of a port)\n# a comment\nGroup: Printers")
	v.AddWidget2(hostsEdit.QWidget, 1)

	timeout := editableCombo([]string{"100", "250", "500", "1000", "2000", "3000", "5000", "10000"},
		strconv.Itoa(a.cfg.PingTimeout))
	size := spinBox(0, 65000, a.cfg.PingSize, "")
	v.AddLayout(hbox(label("Ping Timeout (in ms):"), timeout.QWidget,
		label("        Ping Size (in bytes):"), size.QWidget))

	every := checkBox("Ping again every...", a.cfg.PingEvery)
	seconds := spinBox(1, 86400, a.cfg.PingEverySeconds, "")
	v.AddLayout(hbox(every.QWidget, seconds.QWidget, label("seconds")))

	remember := checkBox("Remember addresses list", a.cfg.RememberHosts)
	desc := checkBox("Use IP-Host Description format", a.cfg.IPHostDescFormat)
	desc.SetToolTip("Each line is an address followed by its description: 192.168.1.30:443 HTTPS Web Site")
	immediate := checkBox("Start pinging immediately without displaying this dialog-box", a.cfg.StartPingImmediately)
	resolveEvery := checkBox("Resolve host name to IP address on every ping", a.cfg.ResolveEveryPing)
	v.AddWidget(remember.QWidget)
	v.AddWidget(desc.QWidget)
	v.AddWidget(immediate.QWidget)
	v.AddWidget(resolveEvery.QWidget)

	useIP := checkBox("Use IP Options:", a.cfg.UseIPOptions)
	ttlLabel := label("    Time To Live:")
	ttl := spinBox(1, 255, a.cfg.TTL, "")
	df := checkBox("Don't Fragment", a.cfg.NoFragment)
	enableIP := func(on bool) {
		ttlLabel.SetEnabled(on)
		ttl.SetEnabled(on)
		df.SetEnabled(on)
	}
	enableIP(a.cfg.UseIPOptions)
	useIP.OnToggled(enableIP)
	v.AddLayout(hbox(useIP.QWidget, ttlLabel, ttl.QWidget, df.QWidget))

	skipFirst := checkBox("Skip the first address", a.cfg.CIDRSkipFirst)
	skipLast := checkBox("Skip the last address", a.cfg.CIDRSkipLast)
	v.AddLayout(hbox(label("When CIDR is specified:    "), skipFirst.QWidget, skipLast.QWidget))

	form := qt.NewQFormLayout2()
	title := qt.NewQLineEdit3(a.cfg.WindowTitle)
	src4 := editableCombo(localAddresses(false), a.cfg.IPv4SourceAddress)
	form.AddRow3("Window Title:", title.QWidget)
	form.AddRow3("Source IPv4 Address:", src4.QWidget)
	v.AddLayout(form.QLayout)

	ipv6 := checkBox("Allow IPv6 addresses", a.cfg.IPv6)
	ipv6.SetToolTip("Host names are resolved to an IPv6 address first, then IPv4")
	v.AddWidget(ipv6.QWidget)
	form6 := qt.NewQFormLayout2()
	src6 := editableCombo(localAddresses(true), a.cfg.IPv6SourceAddress)
	src6.SetEnabled(a.cfg.IPv6)
	ipv6.OnToggled(src6.SetEnabled)
	form6.AddRow3("Source Address (Optional):", src6.QWidget)
	v.AddLayout(form6.QLayout)

	// apply copies the dialog into the settings and reloads the hosts.
	apply := func(reset bool) bool {
		ms, err := strconv.Atoi(strings.TrimSpace(timeout.CurrentText()))
		if err != nil || ms < 1 {
			qt.QMessageBox_Warning(d.QWidget, Title, "The ping timeout must be a number of milliseconds.")
			return false
		}
		old, oldText, oldCLI := a.cfg, a.hostText, a.cliHosts
		a.cfg.PingTimeout, a.cfg.PingSize = ms, size.Value()
		a.cfg.PingEvery, a.cfg.PingEverySeconds = every.IsChecked(), seconds.Value()
		a.cfg.RememberHosts = remember.IsChecked()
		a.cfg.IPHostDescFormat = desc.IsChecked()
		a.cfg.StartPingImmediately = immediate.IsChecked()
		a.cfg.ResolveEveryPing = resolveEvery.IsChecked()
		a.cfg.UseIPOptions = useIP.IsChecked()
		a.cfg.TTL, a.cfg.NoFragment = ttl.Value(), df.IsChecked()
		a.cfg.CIDRSkipFirst, a.cfg.CIDRSkipLast = skipFirst.IsChecked(), skipLast.IsChecked()
		a.cfg.WindowTitle = title.Text()
		a.cfg.IPv4SourceAddress = strings.TrimSpace(src4.CurrentText())
		a.cfg.IPv6 = ipv6.IsChecked()
		a.cfg.IPv6SourceAddress = strings.TrimSpace(src6.CurrentText())
		// Hosts from the command line stay for this run only until they
		// are edited: changing another setting does not make them the
		// saved list.
		text := hostsEdit.ToPlainText()
		unchanged := strings.TrimSpace(text) == strings.TrimSpace(strings.ReplaceAll(oldText, "\r\n", "\n"))
		a.hostText, a.cliHosts = text, oldCLI && unchanged
		wasRunning := a.mon.Running()
		if reset {
			a.mon.Stop()
		}
		if !a.loadHosts(reset) {
			a.cfg, a.hostText, a.cliHosts = old, oldText, oldCLI
			if reset && wasRunning {
				a.mon.Start() // nothing changed, so carry on
			}
			qt.QMessageBox_Warning(d.QWidget, Title, "The addresses list has no valid host to ping.")
			return false
		}
		a.commit()
		a.applyView()
		if reset {
			a.resetLower()
			a.mon.Start()
		}
		return true
	}

	update := qt.NewQPushButton3("Update Settings")
	update.SetToolTip("Apply the changes without resetting the statistics")
	update.OnClicked(func() {
		if apply(false) {
			d.Accept()
		}
	})
	start := qt.NewQPushButton3("Start")
	start.SetDefault(true)
	start.OnClicked(func() {
		if apply(true) {
			d.Accept()
		}
	})
	cancel := qt.NewQPushButton3("Cancel")
	cancel.OnClicked(d.Reject)
	buttons := qt.NewQHBoxLayout2()
	buttons.AddWidget(update.QWidget)
	buttons.AddStretch()
	buttons.AddWidget(start.QWidget)
	buttons.AddWidget(cancel.QWidget)
	v.AddLayout(buttons.QLayout)
	return d
}

// advancedOptions covers limits, alerts, logging and automatic export.
func (a *app) advancedOptions() {
	d := a.advancedOptionsDialog()
	d.Exec()
	d.DeleteLater()
}

// advancedOptionsDialog follows the original PingInfoView's Advanced
// Options window control for control, top to bottom.
func (a *app) advancedOptionsDialog() *qt.QDialog {
	d := qt.NewQDialog(a.win.QWidget)
	d.SetWindowTitle("Advanced Options")
	d.Resize(760, 0)
	v := qt.NewQVBoxLayout(d.QWidget)
	label := func(text string) *qt.QWidget { return qt.NewQLabel3(text).QWidget }
	// box wraps a layout in a widget, so the whole row can be greyed out.
	box := func(l *qt.QLayout) *qt.QWidget {
		w := qt.NewQWidget2()
		l.SetContentsMargins(0, 0, 0, 0)
		w.SetLayout(l)
		v.AddWidget(w)
		return w
	}
	// follow enables widgets only while on() holds.
	var rules []func()
	follow := func(on func() bool, widgets ...*qt.QWidget) {
		rules = append(rules, func() {
			for _, w := range widgets {
				w.SetEnabled(on())
			}
		})
	}
	update := func() {
		for _, r := range rules {
			r()
		}
	}
	combo := func(index int, items ...string) *qt.QComboBox {
		c := qt.NewQComboBox2()
		c.AddItems(items)
		c.SetCurrentIndex(index)
		c.OnCurrentIndexChanged(func(int) { update() })
		return c
	}
	check := func(text string, on bool) *qt.QCheckBox {
		c := checkBox(text, on)
		c.OnToggled(func(bool) { update() })
		return c
	}

	concurrent := spinBox(1, 100000, a.cfg.MaxConcurrentPings, "")
	box(hbox(label("Maximum number of concurrent pings:"), concurrent.QWidget))

	// sound adds one alert sound: its type with a test button, then the
	// audio file. The built-in tones 2 to 6, which only a configuration
	// file can select, are kept unless the type is changed.
	sound := func(text string, typ int, file string) (func() int, *qt.QLineEdit) {
		kind := combo(0, "Built-in Beep", "Play WAV/MP3 File")
		if typ == config.SoundAudioFile {
			kind.SetCurrentIndex(1)
		}
		value := func() int {
			switch {
			case kind.CurrentIndex() == 1:
				return config.SoundAudioFile
			case typ == config.SoundAudioFile:
				return config.SoundBeep
			}
			return typ
		}
		test := qt.NewQPushButton3("Sound Test")
		box(hbox(label(text), kind.QWidget, test.QWidget))
		name, row := fileRow(d.QWidget, file, "Choose a WAV or MP3 file", false)
		follow(func() bool { return kind.CurrentIndex() == 1 }, box(row))
		test.OnClicked(func() { a.playSound(value(), name.Text()) })
		return value, name
	}
	// command adds a tick box and the command line it switches on.
	command := func(text string, on bool, cmd, hint string) (*qt.QCheckBox, *qt.QLineEdit) {
		use := check(text, on)
		v.AddWidget(use.QWidget)
		if hint != "" {
			l := qt.NewQLabel3(hint)
			l.SetTextInteractionFlags(qt.TextSelectableByMouse)
			v.AddWidget(l.QWidget)
		}
		edit := qt.NewQLineEdit3(cmd)
		v.AddWidget(edit.QWidget)
		follow(use.IsChecked, edit.QWidget)
		return use, edit
	}
	vars := []string{}
	for _, c := range monitor.Columns {
		vars = append(vars, "%"+c.Var+"%")
	}
	vars = append(vars, "%Port%", "%Disabled%")
	hint := "You can use the following variables inside the failed command:"
	for i, name := range vars {
		hint += map[bool]string{true: "\n", false: "  "}[i%6 == 0] + name
	}

	failKind, failFile := sound("Sound type on failed pings:", a.cfg.FailedSoundType, a.cfg.FailedAudioFilename)
	execFail, failCmd := command("Execute the following command on failed ping:", a.cfg.UseFailedPingCommand,
		a.cfg.FailedPingCommand, hint)
	threshold := spinBox(1, 100000, a.cfg.ConsecutiveFailedTrigger, "")
	box(hbox(label("Number of consecutive failed pings to trigger the failed command/sound alert:"), threshold.QWidget))

	okKind, okFile := sound("Sound type on succeeded pings:", a.cfg.SuccessSoundType, a.cfg.SuccessAudioFilename)
	execOK, okCmd := command("Execute the following command on success ping (After previous failure):",
		a.cfg.UseSuccessPingCommand, a.cfg.SuccessPingCommand, "")
	okThreshold := spinBox(1, 100000, a.cfg.ConsecutiveSuccessTrigger, "")
	box(hbox(label("Number of consecutive succeeded pings to trigger the success sound alert:"), okThreshold.QWidget))

	logOn := check("Add the ping results into the following log file:", a.cfg.LogPings)
	v.AddWidget(logOn.QWidget)
	logFile, logRow := fileRow(d.QWidget, a.cfg.LogFilename, "Log file", true)
	logType := combo(0, "Comma Delimited Text File", "Tab Delimited Text File")
	if a.cfg.LogFileType == config.FileTab {
		logType.SetCurrentIndex(1)
	}
	logMode := combo(a.cfg.LogPingsMode-1, "Log all pings", "Log only failed pings")
	follow(logOn.IsChecked, box(logRow), box(hbox(logType.QWidget, logMode.QWidget)))

	paneMode := combo(a.cfg.LowerPaneMode-1, "Add all pings to lower pane", "Add only failed pings to lower pane",
		"Add a line for every change in ping status", "Don't add pings to lower pane")
	box(hbox(label("Lower pane mode:"), paneMode.QWidget))

	limit := check("Limit the total number of accumulated pings:", a.cfg.LimitAccumulatedPings)
	accumulated := spinBox(100, 100000000, a.cfg.MaxAccumulatedPings, "")
	box(hbox(limit.QWidget, accumulated.QWidget))
	follow(limit.IsChecked, accumulated.QWidget)

	auto := check("Automatically export all items in the upper pane to a file every....", a.cfg.AutoExport)
	autoSecs := spinBox(1, 86400, a.cfg.AutoExportInterval, "")
	box(hbox(auto.QWidget, autoSecs.QWidget, label("Seconds")))
	names := []string{}
	for _, f := range export.Formats {
		names = append(names, f.Name)
	}
	autoType := combo(a.cfg.AutoExportFileType-1, names...)
	typeRow := box(hbox(label("File type:"), autoType.QWidget))
	autoFile, fileLine := fileRow(d.QWidget, a.cfg.AutoExportFilename, "Export file", true)
	nameRow := qt.NewQHBoxLayout2()
	nameRow.AddWidget(label("Filename:"))
	nameRow.AddLayout2(fileLine, 1)
	onChange := check("Export to a file only when there is a change since the previous export", a.cfg.AutoExportOnlyOnChange)
	overwrite := combo(a.cfg.AutoExportOverwriteMode, "Always overwrite the previous file", "Generate new filename on every save")
	naming := combo(a.cfg.AutoExportOverwriteName-1, "Generate filename with numeric counter", "Generate filename with date/time")
	follow(auto.IsChecked, autoSecs.QWidget, typeRow, box(nameRow.QLayout), onChange.QWidget, overwrite.QWidget)
	v.AddWidget(onChange.QWidget)
	box(hbox(overwrite.QWidget, naming.QWidget))
	follow(func() bool { return auto.IsChecked() && overwrite.CurrentIndex() == config.OverwriteNew }, naming.QWidget)
	update()

	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Ok | qt.QDialogButtonBox__Cancel)
	buttons.OnAccepted(func() {
		a.cfg.MaxConcurrentPings = concurrent.Value()
		a.cfg.FailedSoundType, a.cfg.FailedAudioFilename = failKind(), failFile.Text()
		a.cfg.SuccessSoundType, a.cfg.SuccessAudioFilename = okKind(), okFile.Text()
		a.cfg.ConsecutiveFailedTrigger, a.cfg.ConsecutiveSuccessTrigger = threshold.Value(), okThreshold.Value()
		a.cfg.UseFailedPingCommand, a.cfg.FailedPingCommand = execFail.IsChecked(), failCmd.Text()
		a.cfg.UseSuccessPingCommand, a.cfg.SuccessPingCommand = execOK.IsChecked(), okCmd.Text()
		a.cfg.LogPings, a.cfg.LogFilename = logOn.IsChecked(), logFile.Text()
		a.cfg.LogPingsMode = logMode.CurrentIndex() + 1
		a.cfg.LogFileType = map[int]int{0: config.FileCSV, 1: config.FileTab}[logType.CurrentIndex()]
		a.cfg.LowerPaneMode = paneMode.CurrentIndex() + 1
		a.cfg.LimitAccumulatedPings, a.cfg.MaxAccumulatedPings = limit.IsChecked(), accumulated.Value()
		a.cfg.AutoExport, a.cfg.AutoExportInterval = auto.IsChecked(), autoSecs.Value()
		a.cfg.AutoExportFilename, a.cfg.AutoExportFileType = autoFile.Text(), autoType.CurrentIndex()+1
		a.cfg.AutoExportOnlyOnChange = onChange.IsChecked()
		a.cfg.AutoExportOverwriteMode, a.cfg.AutoExportOverwriteName = overwrite.CurrentIndex(), naming.CurrentIndex()+1
		a.commit()
		d.Accept()
	})
	buttons.OnRejected(d.Reject)
	v.AddWidget(buttons.QWidget)
	return d
}

// chooseColumns lets the user show, hide, reorder and resize the table
// columns, in the Column Settings window of the original PingInfoView.
func (a *app) chooseColumns() {
	d := a.chooseColumnsDialog()
	d.Exec()
	d.DeleteLater()
}

func (a *app) chooseColumnsDialog() *qt.QDialog {
	d := qt.NewQDialog(a.win.QWidget)
	d.SetWindowTitle("Column Settings")
	d.Resize(440, 600)
	v := qt.NewQVBoxLayout(d.QWidget)
	intro := qt.NewQLabel3("Check the columns that you would like to make visible. Use the " +
		"Move Up and Move Down buttons to reorder the columns")
	intro.SetWordWrap(true)
	v.AddWidget(intro.QWidget)

	h := a.tree.Header()
	list := qt.NewQListWidget2()
	titles := colTitles()
	var order []int                   // column of each list row, top to bottom
	width := make([]int, len(titles)) // pending width of each column
	for c := range width {
		if width[c] = a.tree.ColumnWidth(c); width[c] <= 0 { // hidden
			width[c] = a.defaultColumnWidth(c)
		}
	}
	fill := func(cols []int, shown func(col int) bool) {
		list.Clear()
		order = slices.Clone(cols)
		for _, c := range cols {
			it := qt.NewQListWidgetItem7(titles[c], list)
			it.SetFlags(it.Flags() | qt.ItemIsUserCheckable)
			state := qt.Unchecked
			if shown(c) {
				state = qt.Checked
			}
			it.SetCheckState(state)
		}
		list.SetCurrentRow(0)
	}

	side := qt.NewQVBoxLayout2()
	button := func(text string, fn func()) *qt.QPushButton {
		b := qt.NewQPushButton3(text)
		b.OnClicked(fn)
		side.AddWidget(b.QWidget)
		return b
	}
	move := func(by int) {
		from := list.CurrentRow()
		to := from + by
		if from < 0 || to < 0 || to >= len(order) {
			return
		}
		list.InsertItem(to, list.TakeItem(from))
		order[from], order[to] = order[to], order[from]
		list.SetCurrentRow(to)
	}
	check := func(state qt.CheckState) {
		if it := list.CurrentItem(); it != nil {
			it.SetCheckState(state)
		}
	}
	checkAll := func(state qt.CheckState) {
		for i := 0; i < list.Count(); i++ {
			list.Item(i).SetCheckState(state)
		}
	}
	up := button("Move &Up", func() { move(-1) })
	down := button("Move &Down", func() { move(1) })
	show := button("&Show", func() { check(qt.Checked) })
	hide := button("&Hide", func() { check(qt.Unchecked) })
	button("De&fault", func() {
		for c := range width {
			width[c] = a.defaultColumnWidth(c)
		}
		fill(defaultColumnOrder(), func(int) bool { return true })
	})
	button("Select &All", func() { checkAll(qt.Checked) })
	button("D&eselect All", func() { checkAll(qt.Unchecked) })
	side.AddStretch()
	row := qt.NewQHBoxLayout2()
	row.AddWidget2(list.QWidget, 1)
	row.AddLayout(side.QLayout)
	v.AddLayout2(row.QLayout, 1)

	px := spinBox(1, 5000, 1, "")
	px.OnValueChanged(func(n int) {
		if r := list.CurrentRow(); r >= 0 && r < len(order) {
			width[order[r]] = n
		}
	})
	v.AddLayout(hbox(qt.NewQLabel3("Width of selected column (in pixels):").QWidget, px.QWidget))

	// sync shows the current row in the buttons and the width field.
	sync := func() {
		r := list.CurrentRow()
		ok := r >= 0 && r < len(order)
		ticked := ok && list.Item(r).CheckState() == qt.Checked
		up.SetEnabled(ok && r > 0)
		down.SetEnabled(ok && r < len(order)-1)
		show.SetEnabled(ok && !ticked)
		hide.SetEnabled(ticked)
		px.SetEnabled(ok)
		if ok {
			px.BlockSignals(true)
			px.SetValue(width[order[r]])
			px.BlockSignals(false)
		}
	}
	list.OnCurrentRowChanged(func(int) { sync() })
	list.OnItemChanged(func(*qt.QListWidgetItem) { sync() })

	var current []int
	for visual := 0; visual < h.Count(); visual++ {
		current = append(current, h.LogicalIndex(visual))
	}
	fill(current, func(c int) bool { return !a.tree.IsColumnHidden(c) })
	sync()

	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Ok | qt.QDialogButtonBox__Cancel)
	buttons.OnAccepted(func() {
		shown := make([]bool, len(order))
		any := false
		for i := range order {
			shown[i] = list.Item(i).CheckState() == qt.Checked
			any = any || shown[i]
		}
		if !any {
			qt.QMessageBox_Warning(d.QWidget, Title, "Tick at least one column.")
			return
		}
		for visual, col := range order {
			h.MoveSection(h.VisualIndex(col), visual)
			a.tree.SetColumnHidden(col, !shown[visual])
			if shown[visual] && a.tree.ColumnWidth(col) != width[col] {
				a.tree.SetColumnWidth(col, width[col])
			}
		}
		d.Accept()
	})
	buttons.OnRejected(d.Reject)
	v.AddWidget(buttons.QWidget)
	return d
}

// properties shows every column of the first selected host in a form.
func (a *app) properties() {
	rows := a.selectedRows()
	if len(rows) == 0 {
		return
	}
	d := a.propertiesDialog(&rows[0])
	d.Exec()
	d.DeleteLater()
}

func (a *app) propertiesDialog(r *monitor.Row) *qt.QDialog {
	d := qt.NewQDialog(a.win.QWidget)
	d.SetWindowTitle("Properties")
	d.SetMinimumWidth(460)
	v := qt.NewQVBoxLayout(d.QWidget)
	form := qt.NewQFormLayout2()
	for i, cell := range monitor.Cells(r, monitor.DisplayOf(&a.cfg)) {
		edit := qt.NewQLineEdit3(cell)
		edit.SetReadOnly(true)
		edit.SetCursorPosition(0)
		form.AddRow3(monitor.Columns[i].Title+":", edit.QWidget)
	}
	v.AddLayout(form.QLayout)
	buttons := qt.NewQDialogButtonBox4(qt.QDialogButtonBox__Ok)
	buttons.OnAccepted(d.Accept)
	v.AddWidget(buttons.QWidget)
	return d
}
