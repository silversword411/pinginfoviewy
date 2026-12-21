// SPDX-License-Identifier: GPL-3.0-or-later

// Package config holds every persistent setting, its INI file and the
// command-line flag generated from it. The file is the original
// PingInfoView's PingInfoView.cfg: same section, key names and values.
package config

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// AppName is the program and configuration directory name.
const AppName = "pinginfoviewy"

// The numbered settings below hold the values the original PingInfoView
// writes to its file, so one file works in both programs.

// Lower pane modes (LowerPaneMode).
const (
	PaneAll = iota + 1
	PaneFailedOnly
	PaneChanges
	PaneNone
)

// Display modes of the upper pane (DisplayMode).
const (
	ShowAll = iota + 1
	ShowSucceeded
	ShowFailed
)

// Log modes (LogPingsMode), used when LogPings is on.
const (
	LogAll = iota + 1
	LogFailed
)

// File types (LogFileType, AutoExportFileType): the position of the
// format in export.Formats, from 1.
const (
	FileText = iota + 1
	FileTab
	FileTabular
	FileCSV
	FileHTML
	FileVHTML
	FileXML
)

// Automatic export file naming: AutoExportOverwriteMode picks between
// one file and a new file per save, AutoExportOverwriteName names the
// new files.
const (
	OverwriteSame = iota
	OverwriteNew
)
const (
	NameNumeric = iota + 1
	NameDateTime
)

// Sound types (FailedSoundType, SuccessSoundType): built-in tones, then
// the audio file named by FailedAudioFilename or SuccessAudioFilename.
const (
	SoundBeep      = 1
	SoundAudioFile = 7
)

// MAC address formats (MacAddressFormat).
const (
	MACDashes = iota + 1 // 00-11-22-AA-BB-CC
	MACColons            // 00:11:22:aa:bb:cc
	MACPlain             // 001122AABBCC
)

// SortDescending is added to the column index in Sort and PingsSort for
// a descending sort.
const SortDescending = 0x1000

// SortNone is the Sort value for the order of the host list: the Order
// column (monitor.ColOrder), ascending.
const SortNone = 19

// SplitSort returns the column and direction of a Sort value.
func SplitSort(v int) (column int, descending bool) {
	return v &^ SortDescending, v&SortDescending != 0
}

// JoinSort builds a Sort value.
func JoinSort(column int, descending bool) int {
	if descending {
		column |= SortDescending
	}
	return column
}

// Settings is the whole configuration. Each field's tag is
// "flag-name|help text"; the INI key is the field name, which is the
// original PingInfoView's key wherever the original has the setting.
type Settings struct {
	// Ping
	PingEvery             bool   `cfg:"ping-every|keep pinging every --interval seconds (false = one pass only)"`
	PingEverySeconds      int    `cfg:"interval|seconds between pings of the same host"`
	PingTimeout           int    `cfg:"ping-timeout|ping timeout in milliseconds"`
	PingSize              int    `cfg:"ping-size|ICMP payload size in bytes"`
	UseIPOptions          bool   `cfg:"ip-options|apply --ttl and --dont-fragment (implied when either is given)"`
	TTL                   int    `cfg:"ttl|IP time to live / hop limit, used with --ip-options"`
	NoFragment            bool   `cfg:"dont-fragment|set the IP don't-fragment flag, used with --ip-options"`
	IPv6                  bool   `cfg:"ipv6|resolve host names to IPv6 first, then IPv4"`
	IPv4SourceAddress     string `cfg:"source-ipv4|source IPv4 address to ping from"`
	IPv6SourceAddress     string `cfg:"source-ipv6|source IPv6 address to ping from"`
	IPHostDescFormat      bool   `cfg:"desc-format|host list lines are 'host description'"`
	ResolveEveryPing      bool   `cfg:"resolve-every-ping|resolve host names again before every ping"`
	ResolveAddresses      bool   `cfg:"resolve-addresses|look up the host name of IP addresses"`
	UpdateMACAddresses    bool   `cfg:"update-mac-addresses|look up the MAC address of answering hosts"`
	CIDRSkipFirst         bool   `cfg:"skip-first-address|skip the first address of a CIDR block"`
	CIDRSkipLast          bool   `cfg:"skip-last-address|skip the last address of a CIDR block"`
	StartPingImmediately  bool   `cfg:"start-immediately|start pinging without showing the Ping Options dialog"`
	RememberHosts         bool   `cfg:"remember-addresses|save the host list beside the configuration file"`
	QtProfile             string `cfg:"profile|ping profile (a saved host list) to ping; empty uses the configuration's own list"`
	MaxConcurrentPings    int    `cfg:"max-concurrent-pings|maximum number of pings in flight at once"`
	LimitAccumulatedPings bool   `cfg:"limit-accumulated-pings|limit the ping results kept for the lower pane"`
	MaxAccumulatedPings   int    `cfg:"max-accumulated-pings|maximum ping results kept for the lower pane"`
	WindowTitle           string `cfg:"window-title|custom window title"`

	// View
	ShowLowerPane       bool   `cfg:"show-lower-pane|show the per-host ping history pane"`
	LowerPaneMode       int    `cfg:"lower-pane-mode|1 = every ping, 2 = failed only, 3 = status changes, 4 = off"`
	AutoScrollLowerPane bool   `cfg:"auto-scroll-lower-pane|keep the newest ping visible"`
	ShowGridLines       bool   `cfg:"grid-lines|draw lines between the table cells"`
	ShowInfoTip         bool   `cfg:"tooltips|show the full text of a cell in a tooltip"`
	BlackBackground     bool   `cfg:"black-background|white text on a black background"`
	MarkOddEvenRows     bool   `cfg:"mark-odd-even-rows|alternate row colours"`
	MarkFailedPings     bool   `cfg:"mark-failed-pings|show failed hosts and pings in red"`
	HideDisabledItems   bool   `cfg:"hide-disabled-items|hide disabled hosts"`
	DisplayMode         int    `cfg:"display-mode|1 = all hosts, 2 = succeeded only, 3 = failed only"`
	HighResolutionTimer bool   `cfg:"high-resolution|show ping times with microsecond precision"`
	ShowTimeInGMT       bool   `cfg:"gmt|show and save times in GMT instead of local time"`
	MacAddressFormat    int    `cfg:"mac-format|1 = 00-11-22-AA-BB-CC, 2 = 00:11:22:aa:bb:cc, 3 = 001122AABBCC"`
	SortOnEveryUpdate   bool   `cfg:"sort-on-every-update|re-sort the table after every update"`
	Sort                int    `cfg:"sort|index of the column to sort by plus 4096 for descending"`
	PingsSort           int    `cfg:"pings-sort|lower pane column to sort by, plus 4096 for descending"`
	AddExportHeaderLine bool   `cfg:"header-line|write a header line to CSV and tab-delimited files"`
	SaveFilterIndex     int    `cfg:"-|"`
	QtFont              string `cfg:"font|table font, as a Qt font description"`

	// Alerts
	BeepOnFailed              bool   `cfg:"beep-on-fail|play a sound on failed pings"`
	BeepOnSuccess             bool   `cfg:"beep-on-succeed|play a sound when a host answers again after failing"`
	FailedSoundType           int    `cfg:"fail-sound-type|1-6 = built-in tones, 7 = --fail-sound-file"`
	SuccessSoundType          int    `cfg:"succeed-sound-type|1-6 = built-in tones, 7 = --succeed-sound-file"`
	FailedAudioFilename       string `cfg:"fail-sound-file|WAV file to play on failed pings"`
	SuccessAudioFilename      string `cfg:"succeed-sound-file|WAV file to play when a host answers again"`
	ConsecutiveFailedTrigger  int    `cfg:"fail-threshold|consecutive failed pings before sounds and commands fire"`
	ConsecutiveSuccessTrigger int    `cfg:"succeed-threshold|consecutive succeeded pings before the recovery sound and command fire"`
	UseFailedPingCommand      bool   `cfg:"exec-on-fail|run --fail-command when a host starts failing"`
	FailedPingCommand         string `cfg:"fail-command|shell command; %IPAddress% style variables are replaced"`
	UseSuccessPingCommand     bool   `cfg:"exec-on-succeed|run --succeed-command when a host recovers"`
	SuccessPingCommand        string `cfg:"succeed-command|shell command; %IPAddress% style variables are replaced"`

	// Automatic export and logging
	AutoExport              bool   `cfg:"auto-export|save the table to a file periodically"`
	AutoExportOnlyOnChange  bool   `cfg:"auto-export-only-on-change|skip the automatic export when nothing changed"`
	AutoExportInterval      int    `cfg:"auto-export-seconds|seconds between automatic exports"`
	AutoExportFilename      string `cfg:"auto-export-file|file to export to"`
	AutoExportFileType      int    `cfg:"auto-export-file-type|1 = text, 2 = tab, 3 = tabular, 4 = CSV, 5 = HTML, 6 = vertical HTML, 7 = XML"`
	AutoExportOverwriteMode int    `cfg:"auto-export-new-file|0 = overwrite the same file, 1 = new file on every save"`
	AutoExportOverwriteName int    `cfg:"auto-export-naming|name of new files: 1 = numbered, 2 = date and time"`
	LogPings                bool   `cfg:"log-pings|write pings to --log-file"`
	LogPingsMode            int    `cfg:"log-mode|1 = log every ping, 2 = log failed pings"`
	LogFilename             string `cfg:"log-file|ping log file"`
	LogFileType             int    `cfg:"log-file-type|2 = tab-delimited, 4 = comma-delimited"`

	// Window
	TrayIcon      bool `cfg:"tray|put an icon in the system tray"`
	StartAsHidden bool `cfg:"start-hidden|start hidden in the tray (needs --tray)"`
	AlwaysOnTop   bool `cfg:"always-on-top|keep the window above other windows"`
	// The Qt layout. The original keeps its own in WinPos, Columns,
	// PingsColumns and MainFont, which are left as found.
	QtWindowState   string `cfg:"-|"`
	QtHeaderState   string `cfg:"-|"`
	QtSplitterState string `cfg:"-|"`

	// CustomMenu holds up to ten extra context-menu entries.
	CustomMenu [10]MenuItem `cfg:"-|"`
}

// MenuItem is a user-defined context menu entry.
type MenuItem struct{ Caption, Command string }

// Default returns the built-in settings.
func Default() Settings {
	return Settings{
		PingEvery:                 true,
		PingEverySeconds:          1,
		PingTimeout:               1000,
		PingSize:                  32,
		TTL:                       64,
		CIDRSkipLast:              true,
		ResolveAddresses:          true,
		UpdateMACAddresses:        true,
		RememberHosts:             true,
		MaxConcurrentPings:        500,
		LimitAccumulatedPings:     true,
		MaxAccumulatedPings:       50000,
		ShowLowerPane:             true,
		LowerPaneMode:             PaneAll,
		AutoScrollLowerPane:       true,
		ShowInfoTip:               true,
		DisplayMode:               ShowAll,
		MacAddressFormat:          MACColons,
		Sort:                      SortNone,
		AddExportHeaderLine:       true,
		SaveFilterIndex:           FileCSV - 1,
		FailedSoundType:           SoundBeep,
		SuccessSoundType:          SoundBeep,
		ConsecutiveFailedTrigger:  1,
		ConsecutiveSuccessTrigger: 1,
		AutoExportInterval:        60,
		AutoExportFileType:        FileCSV,
		AutoExportOverwriteName:   NameNumeric,
		LogPingsMode:              LogAll,
		LogFileType:               FileCSV,
	}
}

// Sanitize clamps values that would otherwise break the program.
func (s *Settings) Sanitize() {
	d := Default()
	s.PingEverySeconds = max(s.PingEverySeconds, 1)
	s.PingTimeout = max(s.PingTimeout, 1)
	s.PingSize = min(max(s.PingSize, 0), 65000)
	if s.TTL < 1 {
		s.TTL = 64
	}
	s.TTL = min(s.TTL, 255)
	s.MaxConcurrentPings = max(s.MaxConcurrentPings, 1)
	s.MaxAccumulatedPings = max(s.MaxAccumulatedPings, 100)
	s.ConsecutiveFailedTrigger = max(s.ConsecutiveFailedTrigger, 1)
	s.ConsecutiveSuccessTrigger = max(s.ConsecutiveSuccessTrigger, 1)
	s.AutoExportInterval = max(s.AutoExportInterval, 1)
	// A code outside its range goes back to the default.
	code := func(v *int, lo, hi, def int) {
		if *v < lo || *v > hi {
			*v = def
		}
	}
	code(&s.LowerPaneMode, PaneAll, PaneNone, d.LowerPaneMode)
	code(&s.DisplayMode, ShowAll, ShowFailed, d.DisplayMode)
	code(&s.LogPingsMode, LogAll, LogFailed, d.LogPingsMode)
	code(&s.LogFileType, FileText, FileXML, d.LogFileType)
	code(&s.AutoExportFileType, FileText, FileXML, d.AutoExportFileType)
	code(&s.AutoExportOverwriteMode, OverwriteSame, OverwriteNew, d.AutoExportOverwriteMode)
	code(&s.AutoExportOverwriteName, NameNumeric, NameDateTime, d.AutoExportOverwriteName)
	code(&s.FailedSoundType, SoundBeep, SoundAudioFile, d.FailedSoundType)
	code(&s.SuccessSoundType, SoundBeep, SoundAudioFile, d.SuccessSoundType)
	code(&s.MacAddressFormat, MACDashes, MACPlain, d.MacAddressFormat)
	code(&s.SaveFilterIndex, 0, FileXML-1, d.SaveFilterIndex)
	code(&s.Sort, 0, 2*SortDescending-1, d.Sort)
	code(&s.PingsSort, 0, 2*SortDescending-1, d.PingsSort)
}

// Field describes one setting for the INI file and the command line.
type Field struct {
	Name  string // INI key
	Flag  string // long option name, "" when not exposed
	Help  string
	Value reflect.Value
}

// Fields lists every scalar setting of s, which must be addressable.
func Fields(s *Settings) []Field {
	v := reflect.ValueOf(s).Elem()
	var out []Field
	for i := 0; i < v.NumField(); i++ {
		sf := v.Type().Field(i)
		flag, help, _ := strings.Cut(sf.Tag.Get("cfg"), "|")
		if sf.Type.Kind() == reflect.Array {
			continue
		}
		if flag == "-" {
			flag = ""
		}
		out = append(out, Field{Name: sf.Name, Flag: flag, Help: help, Value: v.Field(i)})
	}
	return out
}

// Set assigns a textual value to the field.
func (f Field) Set(text string) error {
	switch f.Value.Kind() {
	case reflect.Bool:
		switch strings.ToLower(strings.TrimSpace(text)) {
		case "1", "true", "yes", "on":
			f.Value.SetBool(true)
		case "0", "false", "no", "off", "":
			f.Value.SetBool(false)
		default:
			return fmt.Errorf("%s: %q is not a boolean", f.Name, text)
		}
	case reflect.Int:
		n, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			return fmt.Errorf("%s: %q is not a number", f.Name, text)
		}
		f.Value.SetInt(int64(n))
	default:
		f.Value.SetString(text)
	}
	return nil
}

// String formats the field for the INI file.
func (f Field) String() string {
	switch f.Value.Kind() {
	case reflect.Bool:
		if f.Value.Bool() {
			return "1"
		}
		return "0"
	case reflect.Int:
		return strconv.FormatInt(f.Value.Int(), 10)
	}
	return f.Value.String()
}

// Dir is the per-user configuration directory.
func Dir() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = "."
	}
	return filepath.Join(d, AppName)
}

// DefaultPath is the default configuration file.
func DefaultPath() string { return filepath.Join(Dir(), AppName+".cfg") }

// Resolve turns the argument of --config into a file path. A bare name
// such as "office" means the saved configuration office.cfg in Dir();
// anything with a directory or an extension is used as given.
func Resolve(arg string) string {
	if arg == "" {
		return DefaultPath()
	}
	if strings.ContainsAny(arg, `/\`) || filepath.Ext(arg) != "" {
		return arg
	}
	return filepath.Join(Dir(), arg+".cfg")
}

// Name is the display name of a configuration file: its file name
// without the extension.
func Name(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// List returns the configuration files saved in Dir(), sorted by name.
func List() []string {
	paths, _ := filepath.Glob(filepath.Join(Dir(), "*.cfg"))
	sort.Strings(paths)
	return paths
}

// HostsPath is the host list file of a configuration: office.cfg keeps
// its hosts in office_hosts.txt beside it, as the original does.
func HostsPath(cfgPath string) string {
	return strings.TrimSuffix(cfgPath, filepath.Ext(cfgPath)) + "_hosts.txt"
}

// encoding is how a text file was found, so it is written back the same.
type encoding struct {
	utf16 bool // UTF-16 with a byte-order mark
	big   bool // the UTF-16 is big-endian
	bom   bool // UTF-8 with a byte-order mark
	crlf  bool
}

// readText reads a text file as UTF-8 with "\n" line ends.
func readText(path string) (string, encoding, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", encoding{crlf: runtime.GOOS == "windows"}, err
	}
	text, enc := decodeText(b)
	return text, enc, nil
}

// decodeText converts the bytes of a text file (UTF-8, or UTF-16 with a
// byte-order mark) to UTF-8 with "\n" line ends.
func decodeText(b []byte) (string, encoding) {
	var enc encoding
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}), bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		enc.utf16, enc.big = true, b[0] == 0xFE
		var order binary.ByteOrder = binary.LittleEndian
		if enc.big {
			order = binary.BigEndian
		}
		u := make([]uint16, (len(b)-2)/2)
		for i := range u {
			u[i] = order.Uint16(b[2+2*i:])
		}
		b = []byte(string(utf16.Decode(u)))
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		enc.bom, b = true, b[3:]
	}
	text := string(b)
	enc.crlf = strings.Contains(text, "\r\n")
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), enc
}

// DecodeText is the text of a host list file as it was read: UTF-8, or
// UTF-16 with a byte-order mark as the original PingInfoView can save it.
func DecodeText(b []byte) string {
	text, _ := decodeText(b)
	return text
}

// ReadTextFile reads a host list file in any of DecodeText's encodings.
func ReadTextFile(path string) (string, error) {
	text, _, err := readText(path)
	return text, err
}

func writeText(path, text string, enc encoding) error {
	if enc.crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	b := []byte(text)
	switch {
	case enc.utf16 && enc.big:
		b = []byte{0xFE, 0xFF}
		for _, u := range utf16.Encode([]rune(text)) {
			b = binary.BigEndian.AppendUint16(b, u)
		}
	case enc.utf16:
		b = []byte{0xFF, 0xFE}
		for _, u := range utf16.Encode([]rune(text)) {
			b = binary.LittleEndian.AppendUint16(b, u)
		}
	case enc.bom:
		b = append([]byte{0xEF, 0xBB, 0xBF}, b...)
	}
	return os.WriteFile(path, b, 0o644)
}

// legacyKeys are the keys of this program's first file format, lower
// case, with the setting each became. Load converts them and Save drops
// them, so an old file turns into the current format the first time it
// is saved. The ones without a setting are converted by hand in Load.
var legacyKeys = map[string]string{
	"timetolive":             "TTL",
	"dontfragment":           "NoFragment",
	"skipfirstaddress":       "CIDRSkipFirst",
	"skiplastaddress":        "CIDRSkipLast",
	"rememberaddresses":      "RememberHosts",
	"puticonontray":          "TrayIcon",
	"highresolutionpingtime": "HighResolutionTimer",
	"beeponfail":             "BeepOnFailed",
	"beeponsucceed":          "BeepOnSuccess",
	"failthreshold":          "ConsecutiveFailedTrigger",
	"execonfail":             "UseFailedPingCommand",
	"failcommand":            "FailedPingCommand",
	"execonsucceed":          "UseSuccessPingCommand",
	"succeedcommand":         "SuccessPingCommand",
	"autoexportseconds":      "AutoExportInterval",
	"autoexportfile":         "AutoExportFilename",
	"logfile":                "LogFilename",
	"addheaderline":          "AddExportHeaderLine",
	"font":                   "QtFont",
	"windowstate":            "QtWindowState",
	"headerstate":            "QtHeaderState",
	"splitterstate":          "QtSplitterState",
	"logmode":                "",
	"logtabdelimited":        "",
	"autoexportnaming":       "",
	"sortcolumn":             "",
	"sortdescending":         "",
	"soundfile":              "",
}

// convertLegacy applies the old-format values that have no one-to-one
// setting. seen tells which keys the file had.
func (s *Settings) convertLegacy(old map[string]string, seen map[string]bool) {
	num := func(k string) int { n, _ := strconv.Atoi(old[k]); return n }
	// The modes counted from 0.
	if seen["lowerpanemode"] {
		s.LowerPaneMode++
	}
	if seen["displaymode"] {
		s.DisplayMode++
	}
	if _, ok := old["logmode"]; ok {
		s.LogPings = num("logmode") > 0
		if num("logmode") == 2 {
			s.LogPingsMode = LogFailed
		}
	}
	if old["logtabdelimited"] == "1" {
		s.LogFileType = FileTab
	}
	switch num("autoexportnaming") {
	case 1:
		s.AutoExportOverwriteMode, s.AutoExportOverwriteName = OverwriteNew, NameNumeric
	case 2:
		s.AutoExportOverwriteMode, s.AutoExportOverwriteName = OverwriteNew, NameDateTime
	}
	if _, ok := old["sortcolumn"]; ok && num("sortcolumn") >= 0 {
		s.Sort = JoinSort(num("sortcolumn"), old["sortdescending"] == "1")
	}
	if f := old["soundfile"]; f != "" {
		s.FailedSoundType, s.SuccessSoundType = SoundAudioFile, SoundAudioFile
		s.FailedAudioFilename, s.SuccessAudioFilename = f, f
	}
	// The export format used to come from the file name.
	if !seen["autoexportfiletype"] {
		switch strings.ToLower(filepath.Ext(s.AutoExportFilename)) {
		case ".csv", "":
			s.AutoExportFileType = FileCSV
		case ".tsv", ".tab":
			s.AutoExportFileType = FileTab
		case ".htm", ".html":
			s.AutoExportFileType = FileHTML
		case ".xml":
			s.AutoExportFileType = FileXML
		default:
			s.AutoExportFileType = FileText
		}
	}
}

func isComment(line string) bool { return line == "" || line[0] == '#' || line[0] == ';' }

// Load reads the settings stored in path, over the defaults, and the
// host list stored beside it. A missing file is not an error.
func Load(path string) (s Settings, hosts string, err error) {
	s = Default()
	text, _, err := readText(path)
	if os.IsNotExist(err) {
		return s, "", nil
	}
	if err != nil {
		return s, "", err
	}
	byName := map[string]Field{}
	for _, fl := range Fields(&s) {
		byName[strings.ToLower(fl.Name)] = fl
	}
	section := ""
	seen, old := map[string]bool{}, map[string]string{}
	var hostLines []string // the [Hosts] section of the first file format
	for _, raw := range strings.Split(text, "\n") {
		if section == "hosts" {
			hostLines = append(hostLines, raw)
			continue
		}
		line := strings.TrimSpace(raw)
		if isComment(line) {
			continue
		}
		if line[0] == '[' {
			section = strings.ToLower(strings.Trim(line, "[]"))
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		if section == "custommenu" {
			for i := range s.CustomMenu {
				switch k {
				case "caption" + strconv.Itoa(i):
					s.CustomMenu[i].Caption = v
				case "command" + strconv.Itoa(i):
					s.CustomMenu[i].Command = v
				}
			}
			continue
		}
		if section != "general" && section != "" {
			continue // not this program's: Save keeps it as it is
		}
		seen[k] = true
		if fl, ok := byName[k]; ok {
			fl.Set(v) // a bad value keeps the default
		} else if to, ok := legacyKeys[k]; ok {
			old[k] = v
			if to != "" {
				byName[strings.ToLower(to)].Set(v)
			}
		}
	}
	if len(old) > 0 {
		s.convertLegacy(old, seen)
	}
	s.Sanitize()
	if !s.RememberHosts {
		return s, "", nil
	}
	if h, _, err := readText(HostsPath(path)); err == nil {
		hosts = h
	} else {
		hosts = strings.Join(hostLines, "\n")
	}
	if hosts = strings.TrimRight(hosts, "\n"); hosts != "" {
		hosts += "\n"
	}
	return s, hosts, nil
}

// Save writes the settings to path and, when RememberHosts is on, the
// host list to the file beside it, creating the directory.
//
// A file that exists is updated in place: every line this program does
// not own (the original's window layout, keys of a newer version,
// comments, other sections) stays as it is, so the file keeps working in
// the original PingInfoView.
func Save(path string, s Settings, hosts string) error {
	text, enc, err := readText(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	fields := Fields(&s)
	byName := map[string]Field{}
	for _, f := range fields {
		byName[strings.ToLower(f.Name)] = f
	}
	var lines []string
	if text != "" {
		lines = strings.Split(strings.TrimRight(text, "\n"), "\n")
	}
	if !slicesContainsFold(lines, "[General]") {
		lines = append([]string{"[General]"}, lines...)
	}

	var out, pending []string // pending: comments not yet known to be kept
	written := map[string]bool{}
	put := func(f Field) {
		if !written[f.Name] {
			written[f.Name] = true
			out = append(out, f.Name+"="+strings.ReplaceAll(f.String(), "\n", " "))
		}
	}
	endSection := func(section string) {
		if section == "general" {
			for _, f := range fields {
				put(f)
			}
		}
	}
	section, drop := "", false
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		switch {
		case section == "hosts":
			// Every line of the old host list section goes.
		case drop && !strings.HasPrefix(line, "["):
		case isComment(line):
			pending = append(pending, raw)
		case line[0] == '[':
			endSection(section)
			section = strings.ToLower(strings.Trim(line, "[]"))
			// These two are written afresh, or not at all.
			if drop = section == "custommenu" || section == "hosts"; drop {
				pending = nil
				continue
			}
			out = append(append(out, pending...), raw)
			pending = nil
		default:
			out = append(out, pending...)
			pending = nil
			k, _, _ := strings.Cut(line, "=")
			k = strings.ToLower(strings.TrimSpace(k))
			if _, legacy := legacyKeys[k]; section != "general" {
				out = append(out, raw)
			} else if f, ok := byName[k]; ok {
				put(f)
			} else if !legacy {
				out = append(out, raw)
			}
		}
	}
	endSection(section)
	if !drop {
		out = append(out, pending...)
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	// Extra context-menu entries: a caption of - is a separator, and a
	// command starting with ShellExecute: opens a file or URL.
	menu := false
	for i, m := range s.CustomMenu {
		if m.Caption == "" && m.Command == "" {
			continue
		}
		if !menu {
			out, menu = append(out, "", "[CustomMenu]"), true
		}
		out = append(out, fmt.Sprintf("Caption%d=%s", i, m.Caption), fmt.Sprintf("Command%d=%s", i, m.Command))
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if result := strings.Join(out, "\n") + "\n"; result != text {
		if err := writeText(path, result, enc); err != nil {
			return err
		}
	}
	if !s.RememberHosts {
		return nil // the list on disk, if any, is not ours to change
	}
	if hosts = strings.TrimRight(strings.ReplaceAll(hosts, "\r\n", "\n"), "\n"); hosts != "" {
		hosts += "\n"
	}
	hostsPath := HostsPath(path)
	was, henc, err := readText(hostsPath)
	if (err != nil && hosts == "") || (err == nil && was == hosts) {
		return nil
	}
	return writeText(hostsPath, hosts, henc)
}

func slicesContainsFold(lines []string, want string) bool {
	for _, l := range lines {
		if strings.EqualFold(strings.TrimSpace(l), want) {
			return true
		}
	}
	return false
}

// Override records a setting that the command line changed for one run.
type Override struct {
	Name     string // INI key
	Original string // value from the configuration file
	Value    string // value given on the command line
}

// WithoutOverrides returns s as it should be saved: a setting that still
// has its command-line value goes back to what the file held, so a
// one-run option is not made permanent. A setting changed again during
// the run keeps its new value.
func WithoutOverrides(s Settings, overrides []Override) Settings {
	byName := map[string]Field{}
	for _, f := range Fields(&s) {
		byName[f.Name] = f
	}
	for _, o := range overrides {
		if f, ok := byName[o.Name]; ok && f.String() == o.Value {
			f.Set(o.Original)
		}
	}
	return s
}
