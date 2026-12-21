// SPDX-License-Identifier: GPL-3.0-or-later

// Package gui is the Qt window.
package gui

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"

	qt "github.com/mappu/miqt/qt6"
	"github.com/mappu/miqt/qt6/multimedia"

	"github.com/silversword411/pinginfoviewy/internal/actions"
	"github.com/silversword411/pinginfoviewy/internal/config"
	"github.com/silversword411/pinginfoviewy/internal/export"
	"github.com/silversword411/pinginfoviewy/internal/hosts"
	"github.com/silversword411/pinginfoviewy/internal/monitor"
)

// Title is the program's display name.
const Title = "PingInfoViewY"

// Options are passed from the command line.
type Options struct {
	Cfg        config.Settings
	CfgPath    string
	HostText   string // hosts given on the command line; "" uses the saved list
	SavedHosts string // host list stored in the configuration file
	// Overrides are the settings changed on the command line. They apply
	// to this run and are not written back to the configuration file.
	Overrides []config.Override
	Version   string
	Args      []string
	// Screenshot, when set, saves a picture of the window to this file
	// after a few seconds and exits. Used for smoke tests and the README.
	Screenshot string
}

type app struct {
	cfg      config.Settings
	shared   atomic.Pointer[config.Settings] // copy for ping goroutines
	cfgPath  string
	version  string
	hostText string
	mon      *monitor.Monitor

	win    *qt.QMainWindow
	tree   *qt.QTreeWidget
	lower  *qt.QTableView
	split  *qt.QSplitter
	status *qt.QLabel
	tray   *qt.QSystemTrayIcon
	icons  [4]*qt.QIcon

	// Upper pane state.
	items       map[uint64]*rowItem
	byPtr       map[unsafe.Pointer]uint64
	groups      map[string]*qt.QTreeWidgetItem
	shape       string
	order       []uint64
	rows        []monitor.Row
	lastVersion uint64
	sortDirty   bool
	spark       map[uint64][]int32 // recent pings per host, for the graph
	green, red  *qt.QColor
	clickedID   uint64
	clickedCol  int

	// Lower pane state.
	lowerID, lowerSeq uint64
	lowerMode         int
	lowerModel        *lowerModel

	beep       atomic.Int32 // a sound* kind waiting to be played
	sound      *multimedia.QSoundEffect
	player     *multimedia.QMediaPlayer // audio files that are not WAV
	optMenu    *qt.QMenu
	viewMenu   *qt.QMenu // for the smoke test's picture
	soundPath  string
	logger     actions.Logger
	exportN    int
	exportSig  string // the table last exported, for only-on-change
	lastExport time.Time

	syncs []func() // update checkable menu items from cfg
	// Command-line settings and hosts are for this run only: until the
	// user changes them in the window, the file keeps what it had.
	overrides         []config.Override
	savedHosts        string // the configuration's own host list, while another is shown
	profileBox        *qt.QComboBox
	profileNames      []string    // the profiles listed in profileBox, after the default list
	actNewProfile     *qt.QAction // File > Profiles > New From File
	cliHosts          bool
	actStart, actStop *qt.QAction
	actFind, actCopy  *qt.QAction
	findText          string
	actReset, actSave *qt.QAction
	actProps          *qt.QAction
	sortActs          []*qt.QAction
	sortDesc          *qt.QAction
	actAutoSize       *qt.QAction
	// More main-menu actions that the right-click menu shares.
	actDisable, actEnable, actChoose, actRefresh *qt.QAction
	actHTMLAll                                   *qt.QAction
	actHTMLSel                                   *qt.QAction
	themedActs                                   []themedAct
}

// themedAct is an action whose icon comes from the desktop icon theme.
type themedAct struct {
	act      *qt.QAction
	name     string
	fallback qt.QStyle__StandardPixmap
}

// Run opens the window and returns the process exit status.
func Run(o Options) int {
	qt.NewQApplication(o.Args)
	qt.QCoreApplication_SetApplicationName(config.AppName)
	qt.QCoreApplication_SetApplicationVersion(o.Version)
	qt.QGuiApplication_SetDesktopFileName(config.AppName)
	icon := appIcon()
	qt.QGuiApplication_SetWindowIcon(icon)

	a := &app{cfg: o.Cfg, cfgPath: o.CfgPath, version: o.Version, hostText: o.HostText,
		overrides: o.Overrides, savedHosts: o.SavedHosts}
	a.mon = monitor.New(a.cfg)
	a.mon.OnResult = a.onResult
	a.publish()
	fromCLI := strings.TrimSpace(a.hostText) != ""
	a.cliHosts = fromCLI
	if !fromCLI {
		a.hostText = o.SavedHosts
	}

	a.icons = [4]*qt.QIcon{dot("#9ca3af"), dot("#22c55e"), dot("#ef4444"), dot("#4b5563")}
	a.buildWindow()
	a.buildMenus()
	a.resolveProfile()
	a.applyView()
	a.restoreState()

	if a.cfg.TrayIcon && qt.QSystemTrayIcon_IsSystemTrayAvailable() {
		a.setTray(true)
	}
	if !(a.cfg.StartAsHidden && a.tray != nil) {
		a.win.Show()
	}

	timer := qt.NewQTimer2(a.win.QObject)
	timer.OnTimeout(a.tick)
	timer.Start(300)

	// Start right away when told to, otherwise ask for the hosts first.
	first := qt.NewQTimer2(a.win.QObject)
	first.SetSingleShot(true)
	first.OnTimeout(func() {
		if (fromCLI || a.cfg.StartPingImmediately || (a.cfg.StartAsHidden && a.tray != nil)) && a.loadHosts(true) {
			a.mon.Start()
			return
		}
		a.pingOptions()
	})
	first.Start(0)

	if o.Screenshot != "" {
		shot := qt.NewQTimer2(a.win.QObject)
		shot.SetSingleShot(true)
		shot.OnTimeout(func() {
			if len(a.order) > 0 {
				a.items[a.order[0]].item.SetSelected(true)
			}
			a.tick()
			a.tick()
			if !a.win.Grab().Save(o.Screenshot) {
				fmt.Fprintln(os.Stderr, "cannot save screenshot to", o.Screenshot)
			}
			base := strings.TrimSuffix(o.Screenshot, filepath.Ext(o.Screenshot))
			dialogs := map[string]*qt.QDialog{"-options": a.pingOptionsDialog(), "-advanced": a.advancedOptionsDialog(), "-columns": a.chooseColumnsDialog()}
			if len(a.rows) > 0 {
				dialogs["-properties"] = a.propertiesDialog(&a.rows[0])
			}
			a.optMenu.Popup(qt.NewQPoint2(0, 0))
			a.optMenu.Grab().Save(base + "-menu.png")
			a.optMenu.Hide()
			a.viewMenu.Popup(qt.NewQPoint2(0, 0))
			a.viewMenu.Grab().Save(base + "-view-menu.png")
			a.viewMenu.Hide()
			for name, d := range dialogs {
				d.Show()
				d.Grab().Save(base + name + ".png")
				d.Hide()
			}
			qt.QCoreApplication_Quit()
		})
		shot.Start(3500)
	}

	code := qt.QApplication_Exec()
	a.mon.Stop()
	a.logger.Close()
	return code
}

// publish pushes the current settings to the monitor and ping goroutines.
func (a *app) publish() {
	c := a.cfg
	a.shared.Store(&c)
	a.mon.SetSettings(c)
}

// commit publishes and saves the settings and redraws the table.
func (a *app) commit() {
	a.cfg.Sanitize()
	a.publish()
	a.saveConfig()
	a.lastVersion = ^uint64(0)
}

func (a *app) saveConfig() error {
	err := config.Save(a.cfgPath, config.WithoutOverrides(a.cfg, a.overrides), a.ownHosts())
	// The hosts of a ping profile live in the profile's file.
	if err == nil && a.profileActive() && a.cfg.RememberHosts {
		err = config.WriteProfile(a.cfg.QtProfile, a.hostText)
	}
	if err != nil {
		a.win.StatusBar().ShowMessage2("Cannot save settings: "+err.Error(), 8000)
	}
	return err
}

// loadHosts parses the host text into the monitor. With reset, statistics
// start again; otherwise hosts already in the list keep theirs.
func (a *app) loadHosts(reset bool) bool {
	entries, errs := hosts.Parse(a.hostText, hosts.Options{
		DescFormat: a.cfg.IPHostDescFormat, SkipFirst: a.cfg.CIDRSkipFirst, SkipLast: a.cfg.CIDRSkipLast,
	})
	if len(errs) > 0 {
		var lines []string
		for i, e := range errs {
			if i == 10 {
				lines = append(lines, fmt.Sprintf("... and %d more", len(errs)-10))
				break
			}
			lines = append(lines, e.Error())
		}
		qt.QMessageBox_Warning(a.win.QWidget, Title, "Some lines of the host list were skipped:\n\n"+strings.Join(lines, "\n"))
	}
	if len(entries) == 0 {
		return false
	}
	a.mon.SetEntries(entries)
	if reset {
		a.mon.Reset()
	}
	a.saveConfig()
	return true
}

func (a *app) loadFile(path string) {
	text, err := config.ReadTextFile(path)
	if err != nil {
		qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
		return
	}
	// A file without a single host changes nothing: taking its text would
	// replace the saved list with it at the next save.
	old, oldCLI, wasRunning := a.hostText, a.cliHosts, a.mon.Running()
	a.hostText, a.cliHosts = text, false
	a.mon.Stop()
	if !a.loadHosts(true) {
		a.hostText, a.cliHosts = old, oldCLI
		qt.QMessageBox_Warning(a.win.QWidget, Title, path+" has no valid host to ping. The list was not changed.")
		if wasRunning {
			a.mon.Start()
		}
		return
	}
	a.refreshProfiles()
	a.mon.Start()
}

// onResult runs on a ping goroutine: it must not touch any widget.
func (a *app) onResult(row monitor.Row, rec monitor.Record) {
	cfg := a.shared.Load()
	d := monitor.DisplayOf(cfg)
	// The host counts as down once its run of failures reached the
	// trigger, and as back once the successes after it reached theirs.
	reached := row.ConsecFailed >= cfg.ConsecutiveFailedTrigger
	switch {
	case !rec.OK && reached:
		if cfg.BeepOnFailed {
			a.beep.Store(soundFailed)
		}
		if cfg.UseFailedPingCommand && row.ConsecFailed == cfg.ConsecutiveFailedTrigger {
			actions.Run(cfg.FailedPingCommand, monitor.Vars(&row, d))
		}
	case rec.OK && reached && row.Failed > 0 && row.ConsecSucceed == cfg.ConsecutiveSuccessTrigger:
		if cfg.BeepOnSuccess {
			a.beep.Store(soundSuccess)
		}
		if cfg.UseSuccessPingCommand {
			actions.Run(cfg.SuccessPingCommand, monitor.Vars(&row, d))
		}
	}
	if cfg.LogPings && cfg.LogFilename != "" && (cfg.LogPingsMode == config.LogAll || !rec.OK) {
		a.logger.Log(cfg.LogFilename, cfg.LogFileType == config.FileTab, cfg.AddExportHeaderLine, row, rec, d)
	}
}

// tick runs on the GUI thread a few times a second.
func (a *app) tick() {
	if v := a.mon.Version(); v != a.lastVersion {
		a.lastVersion = v
		a.refresh()
	}
	a.refreshLower()
	if kind := a.beep.Swap(0); kind != 0 {
		a.alertSound(kind == soundSuccess)
	}
	running := a.mon.Running()
	hosts, selected := len(a.rows) > 0, len(a.tree.SelectedItems()) > 0
	a.actReset.SetEnabled(hosts)
	a.actStart.SetEnabled(hosts && !running)
	a.actStop.SetEnabled(hosts && running)
	a.actSave.SetEnabled(selected)
	a.actProps.SetEnabled(selected)
	state := "Stopped"
	if running {
		state = fmt.Sprintf("Pinging every %d s, %d in flight", a.cfg.PingEverySeconds, a.mon.Active())
		if !a.cfg.PingEvery {
			state = fmt.Sprintf("Single pass, %d in flight", a.mon.Active())
		}
	}
	a.status.SetText(fmt.Sprintf("%d hosts, %d selected  |  %s", len(a.rows), len(a.tree.SelectedItems()), state))

	if a.cfg.AutoExport && a.cfg.AutoExportFilename != "" && running &&
		time.Since(a.lastExport) >= time.Duration(a.cfg.AutoExportInterval)*time.Second {
		a.lastExport = time.Now()
		t := a.table(a.sorted())
		if a.cfg.AutoExportOnlyOnChange {
			sig := fmt.Sprint(t.Headers, t.Rows)
			if sig == a.exportSig {
				return
			}
			a.exportSig = sig
		}
		a.exportN++
		name := actions.ExportName(a.cfg.AutoExportFilename, a.cfg.AutoExportOverwriteMode == config.OverwriteNew,
			a.cfg.AutoExportOverwriteName == config.NameNumeric, a.exportN, a.lastExport)
		if err := export.File(name, export.Formats[a.cfg.AutoExportFileType-1].Format, t); err != nil {
			a.win.StatusBar().ShowMessage2("Automatic export failed: "+err.Error(), 8000)
		}
	}
}

// Kinds of alert sound waiting to be played.
const (
	soundFailed = iota + 1
	soundSuccess
)

// alertSound plays the sound chosen for failed pings or for recovery.
func (a *app) alertSound(success bool) {
	if success {
		a.playSound(a.cfg.SuccessSoundType, a.cfg.SuccessAudioFilename)
	} else {
		a.playSound(a.cfg.FailedSoundType, a.cfg.FailedAudioFilename)
	}
}

// playSound plays a sound type: one of the built-in tones, or the audio
// file at path. A file that is not there, such as a Windows path in a
// configuration brought over from the original, gets the first built-in
// tone.
func (a *app) playSound(typ int, path string) {
	if _, err := os.Stat(path); typ != config.SoundAudioFile || path == "" || err != nil {
		if typ == config.SoundAudioFile {
			typ = config.SoundBeep
		}
		dir, err := os.UserCacheDir()
		if err != nil {
			dir = os.TempDir()
		}
		path = filepath.Join(dir, config.AppName, fmt.Sprintf("tone%d.wav", typ))
		if _, err := os.Stat(path); err != nil {
			if actions.WriteBeep(path, typ) != nil {
				qt.QApplication_Beep()
				return
			}
		}
	}
	// WAV files play through the low-latency sound effect; anything else,
	// such as MP3, needs the media player and its codecs.
	if !strings.EqualFold(filepath.Ext(path), ".wav") {
		if a.player == nil {
			a.player = multimedia.NewQMediaPlayer2(a.win.QObject)
			a.player.SetAudioOutput(multimedia.NewQAudioOutput3(a.win.QObject))
		}
		a.player.Stop()
		a.player.SetSource(qt.QUrl_FromLocalFile(path))
		a.player.Play()
		return
	}
	if a.sound == nil {
		a.sound = multimedia.NewQSoundEffect3(a.win.QObject)
	}
	if path != a.soundPath {
		a.sound.SetSource(qt.QUrl_FromLocalFile(path))
		a.soundPath = path
	}
	a.sound.Play()
}

// table builds an export of the visible columns of rows.
func (a *app) table(rows []monitor.Row) export.Table {
	title := a.cfg.WindowTitle
	if title == "" {
		title = Title
	}
	t := export.Table{Title: title, NoHeader: !a.cfg.AddExportHeaderLine}
	var cols []int
	for i, c := range monitor.Columns {
		if !a.tree.IsColumnHidden(i) {
			cols = append(cols, i)
			t.Headers = append(t.Headers, c.Title)
		}
	}
	for i := range rows {
		cells := monitor.Cells(&rows[i], monitor.DisplayOf(&a.cfg))
		out := make([]string, len(cols))
		for j, c := range cols {
			out[j] = cells[c]
		}
		t.Rows = append(t.Rows, out)
	}
	return t
}

func decode(s string) []byte {
	b, _ := base64.StdEncoding.DecodeString(s)
	return b
}

func (a *app) restoreState() {
	if b := decode(a.cfg.QtWindowState); len(b) > 0 {
		a.win.RestoreGeometry(b)
	} else {
		a.win.Resize(1100, 640)
	}
	a.restoreLayout()
}

// restoreLayout applies the column and pane layout of the configuration.
func (a *app) restoreLayout() {
	dec := decode
	h := a.tree.Header()
	// The saved layout is tagged with its number of columns: one saved
	// by a version with other columns would put them in the wrong places.
	state, ok := strings.CutPrefix(a.cfg.QtHeaderState, headerTag())
	if b := dec(state); !ok || len(b) == 0 || !h.RestoreState(b) || h.Count() != len(colTitles()) {
		for visual, col := range defaultColumnOrder() {
			h.MoveSection(h.VisualIndex(col), visual)
			a.tree.SetColumnHidden(col, false)
			a.tree.SetColumnWidth(col, a.defaultColumnWidth(col))
		}
	}
	if b := dec(a.cfg.QtSplitterState); len(b) > 0 {
		a.split.RestoreState(b)
	} else {
		a.split.SetSizes([]int{440, 200})
	}
	a.graphResized()
	a.showSort()
}

// headerTag starts a saved column layout and names its column count.
func headerTag() string { return strconv.Itoa(len(colTitles())) + ":" }

// captureState copies the window layout into the settings.
func (a *app) captureState() {
	a.cfg.QtWindowState = base64.StdEncoding.EncodeToString(a.win.SaveGeometry())
	a.cfg.QtHeaderState = headerTag() + base64.StdEncoding.EncodeToString(a.tree.Header().SaveState())
	a.cfg.QtSplitterState = base64.StdEncoding.EncodeToString(a.split.SaveState())
}

// openConfig switches to another configuration file: its settings, layout
// and host list replace the current ones, and pinging starts again.
func (a *app) openConfig(path string) {
	if _, err := os.Stat(path); err != nil {
		qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
		return
	}
	cfg, hostText, err := config.Load(path)
	if err != nil {
		qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
		return
	}
	a.captureState()
	a.saveConfig() // keep the configuration being left up to date
	a.mon.Stop()
	cfg.QtWindowState = a.cfg.QtWindowState // the window itself stays where it is
	a.cfg, a.cfgPath, a.hostText, a.savedHosts = cfg, path, hostText, hostText
	a.overrides, a.cliHosts = nil, false
	a.resolveProfile()
	a.publish()
	for _, sync := range a.syncs {
		sync()
	}
	a.applyView()
	a.restoreLayout()
	a.setTray(a.cfg.TrayIcon)
	a.resetLower()
	a.sortDirty, a.lastVersion = true, ^uint64(0)
	if strings.TrimSpace(a.hostText) != "" && a.loadHosts(true) {
		a.mon.Start()
		return
	}
	a.mon.SetEntries(nil)
	a.pingOptions()
}

// saveConfigAs writes the current settings, layout and host list to a new
// file and makes it the active configuration.
func (a *app) saveConfigAs() {
	path := qt.QFileDialog_GetSaveFileName4(a.win.QWidget, "Save Configuration As",
		filepath.Join(config.Dir(), "new.cfg"), "Configuration files (*.cfg);;All files (*)")
	if path == "" {
		return
	}
	if filepath.Ext(path) == "" {
		path += ".cfg"
	}
	a.captureState()
	a.saveConfig() // the configuration being left
	// Start the new file as a copy, so lines this program does not own
	// (the original's window layout, for one) carry over.
	failed := func(err error) {
		qt.QMessageBox_Warning(a.win.QWidget, Title, "Cannot save the configuration to "+path+":\n\n"+err.Error())
	}
	if _, err := os.Stat(path); err != nil {
		if b, err := os.ReadFile(a.cfgPath); err == nil {
			if err := os.WriteFile(path, b, 0o644); err != nil {
				failed(err)
				return
			}
		}
	}
	// The new file gets everything as it is now, command-line values included.
	oldPath, oldOverrides, oldCLI := a.cfgPath, a.overrides, a.cliHosts
	a.cfgPath, a.overrides, a.cliHosts = path, nil, false
	if err := a.saveConfig(); err != nil {
		a.cfgPath, a.overrides, a.cliHosts = oldPath, oldOverrides, oldCLI
		failed(err)
		return
	}
	a.applyView()
	a.win.StatusBar().ShowMessage2("Now using configuration "+path, 6000)
}

func (a *app) quit() {
	a.captureState()
	a.saveConfig()
	if a.tray != nil {
		a.tray.Hide()
	}
	qt.QCoreApplication_Quit()
}

func (a *app) setTray(on bool) {
	if !on {
		if a.tray != nil {
			a.tray.Hide()
			a.tray.Delete()
			a.tray = nil
		}
		return
	}
	if a.tray != nil {
		return
	}
	if !qt.QSystemTrayIcon_IsSystemTrayAvailable() {
		a.win.StatusBar().ShowMessage2("No system tray is available on this desktop", 8000)
		return
	}
	a.tray = qt.NewQSystemTrayIcon4(appIcon(), a.win.QObject)
	a.tray.SetToolTip(Title)
	menu := qt.NewQMenu(a.win.QWidget)
	add := func(text string, fn func()) {
		act := qt.NewQAction5(text, a.win.QObject)
		act.OnTriggered(fn)
		menu.AddAction(act)
	}
	add("Show / Hide", a.toggleWindow)
	menu.AddSeparator()
	add("Start Pinging", a.mon.Start)
	add("Stop Pinging", a.mon.Stop)
	menu.AddSeparator()
	add("Exit", a.quit)
	a.tray.SetContextMenu(menu)
	a.tray.OnActivated(func(reason qt.QSystemTrayIcon__ActivationReason) {
		if reason == qt.QSystemTrayIcon__Trigger || reason == qt.QSystemTrayIcon__DoubleClick {
			a.toggleWindow()
		}
	})
	a.tray.Show()
}

func (a *app) toggleWindow() {
	if a.win.IsVisible() {
		a.win.Hide()
		return
	}
	a.win.Show()
	a.win.Raise()
	a.win.ActivateWindow()
}

// themed gives an action an icon from the desktop icon theme, drawn in
// the colours of the palette.
func (a *app) themed(act *qt.QAction, name string, fallback qt.QStyle__StandardPixmap) {
	t := themedAct{act, name, fallback}
	a.themedActs = append(a.themedActs, t)
	act.SetIcon(a.themeIcon(t))
}

// tintIcons draws the themed icons again, after a change of palette.
func (a *app) tintIcons() {
	for _, t := range a.themedActs {
		t.act.SetIcon(a.themeIcon(t))
	}
}

// themeIcon loads a theme icon, the symbolic form first. Qt draws theme
// icons in the one colour their files hold, dark on a dark theme as
// much as on a light one, so a one-colour icon is painted again in the
// text colour of the palette. An icon of many colours is left as it is.
func (a *app) themeIcon(t themedAct) *qt.QIcon {
	var src *qt.QIcon
	switch {
	case qt.QIcon_HasThemeIcon(t.name + "-symbolic"):
		src = qt.QIcon_FromTheme(t.name + "-symbolic")
	case qt.QIcon_HasThemeIcon(t.name):
		src = qt.QIcon_FromTheme(t.name)
	default:
		return a.win.Style().StandardIcon(t.fallback, nil, nil)
	}
	if !oneColour(src.PixmapWithExtent(24).ToImage()) {
		return src
	}
	pal := a.win.Palette()
	icon := qt.NewQIcon()
	for _, size := range []int{16, 22, 24, 32, 48, 64} {
		pm := src.PixmapWithExtent(size)
		if pm.IsNull() {
			continue
		}
		icon.AddPixmap2(tint(pm, pal.Color(qt.QPalette__Active, qt.QPalette__WindowText)), qt.QIcon__Normal)
		icon.AddPixmap2(tint(pm, pal.Color(qt.QPalette__Disabled, qt.QPalette__WindowText)), qt.QIcon__Disabled)
	}
	if icon.IsNull() {
		return src
	}
	return icon
}

// oneColour reports whether every visible pixel of img has about the
// same colour, as in a symbolic icon.
func oneColour(img *qt.QImage) bool {
	const slack = 24
	first, seen := uint(0), false
	for y := 0; y < img.Height(); y++ {
		for x := 0; x < img.Width(); x++ {
			px := img.Pixel(x, y)
			if px>>24 < 128 { // faint edge pixels round badly
				continue
			}
			if !seen {
				first, seen = px, true
				continue
			}
			for shift := 0; shift < 24; shift += 8 {
				d := int(px>>shift&0xff) - int(first>>shift&0xff)
				if d < -slack || d > slack {
					return false
				}
			}
		}
	}
	return seen
}

// tint returns a copy of pm with its shape filled in one colour.
func tint(pm *qt.QPixmap, c *qt.QColor) *qt.QPixmap {
	out := pm.Copy2()
	p := qt.NewQPainter2(out.QPaintDevice)
	p.SetCompositionMode(qt.QPainter__CompositionMode_SourceIn)
	p.FillRect5(0, 0, out.Width(), out.Height(), c)
	p.End()
	return out
}

// dot paints a round status icon.
func dot(color string) *qt.QIcon {
	pm := qt.NewQPixmap2(32, 32)
	pm.FillWithFillColor(qt.NewQColor2(qt.Transparent))
	p := qt.NewQPainter2(pm.QPaintDevice)
	p.SetRenderHint(qt.QPainter__Antialiasing)
	p.SetPenWithStyle(qt.NoPen)
	p.SetBrush(qt.NewQBrush3(qt.NewQColor6(color)))
	p.DrawEllipse2(5, 5, 22, 22)
	p.End()
	return qt.NewQIcon2(pm)
}

// appIcon paints the program icon: a ping spreading from a point. The
// same drawing ships as assets/pinginfoviewy.svg for desktop menus.
func appIcon() *qt.QIcon {
	pm := qt.NewQPixmap2(128, 128)
	pm.FillWithFillColor(qt.NewQColor2(qt.Transparent))
	p := qt.NewQPainter2(pm.QPaintDevice)
	p.SetRenderHint(qt.QPainter__Antialiasing)
	p.SetPenWithStyle(qt.NoPen)
	p.SetBrush(qt.NewQBrush3(qt.NewQColor6("#0f172a")))
	p.DrawRoundedRect2(4, 4, 120, 120, 26, 26)
	p.SetBrush(qt.NewQBrush2(qt.NoBrush))
	for i, c := range []string{"#22c55e", "#16a34a", "#166534"} {
		pen := qt.NewQPen4(qt.NewQBrush3(qt.NewQColor6(c)), 7)
		pen.SetCapStyle(qt.RoundCap)
		p.SetPenWithPen(pen)
		r := 22 + i*17
		p.DrawEllipse2(64-r, 64-r, 2*r, 2*r)
	}
	p.SetPenWithStyle(qt.NoPen)
	p.SetBrush(qt.NewQBrush3(qt.NewQColor6("#bbf7d0")))
	p.DrawEllipse2(54, 54, 20, 20)
	p.End()
	return qt.NewQIcon2(pm)
}
