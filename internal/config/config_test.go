// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "test.cfg")
	s := Default()
	s.PingTimeout, s.IPv6, s.WindowTitle = 1234, true, "My = title"
	s.CustomMenu[2] = MenuItem{"Ping it", "ping -c 3 %IPAddress%"}
	hosts := "# office\n[2001:db8::1]:22 ssh = admin\nGroup: Printers\n\n10.0.0.1 a;b\n"
	if err := Save(path, s, hosts); err != nil {
		t.Fatal(err)
	}
	got, gotHosts, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != s {
		t.Errorf("round trip mismatch:\n got %+v\nwant %+v", got, s)
	}
	if gotHosts != hosts {
		t.Errorf("hosts round trip:\n got %q\nwant %q", gotHosts, hosts)
	}
	// The host list is a file of its own, as typed. A new file gets the
	// line ends of the system.
	onDisk := hosts
	if runtime.GOOS == "windows" {
		onDisk = strings.ReplaceAll(hosts, "\n", "\r\n")
	}
	if b, _ := os.ReadFile(filepath.Join(filepath.Dir(path), "test_hosts.txt")); string(b) != onDisk {
		t.Errorf("hosts file holds %q", b)
	}
	// Saving what was loaded changes nothing.
	before, _ := os.ReadFile(path)
	Save(path, got, gotHosts)
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("second save changed the file")
	}
}

func TestRememberHostsOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cfg")
	os.WriteFile(HostsPath(path), []byte("10.0.0.1\n"), 0o644)
	s := Default()
	s.RememberHosts = false
	if err := Save(path, s, "10.9.9.9\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(HostsPath(path)); string(b) != "10.0.0.1\n" {
		t.Errorf("the hosts file was changed to %q", b)
	}
	if _, hosts, _ := Load(path); hosts != "" {
		t.Errorf("loaded hosts %q", hosts)
	}
}

// sample returns the PingInfoView.cfg written by the original program,
// with the line ends it has on Windows.
func sample(t *testing.T) string {
	b, err := os.ReadFile(filepath.Join("testdata", "PingInfoView.cfg"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n", "\r\n")
}

func TestOriginalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "PingInfoView.cfg")
	os.WriteFile(path, []byte(sample(t)), 0o644)
	os.WriteFile(HostsPath(path), []byte("192.168.1.1\r\nrouter.lan\r\n"), 0o644)
	s, hosts, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if hosts != "192.168.1.1\nrouter.lan\n" {
		t.Errorf("hosts %q", hosts)
	}
	want := Default()
	want.PingEverySeconds, want.MaxConcurrentPings, want.AutoExportInterval, want.AutoScrollLowerPane = 30, 100, 30, false
	want.HighResolutionTimer, want.MacAddressFormat, want.Sort, want.SaveFilterIndex = true, MACDashes, 0, 0
	want.FailedSoundType, want.SuccessSoundType = 4, SoundAudioFile
	want.FailedAudioFilename, want.SuccessAudioFilename = `C:\Windows\Media\tada.wav`, `C:\Windows\Media\Windows Notify.wav`
	if s != want {
		t.Errorf("loaded\n got %+v\nwant %+v", s, want)
	}

	// Every key of the original is a setting, apart from its window layout.
	fields := map[string]bool{}
	for _, f := range Fields(&s) {
		fields[f.Name] = true
	}
	layout := map[string]bool{"MainFont": true, "WinPos": true, "Columns": true, "PingsColumns": true, "VerSplitLoc": true}
	for _, line := range strings.Split(sample(t), "\r\n")[1:] {
		if k, _, ok := strings.Cut(line, "="); ok && !fields[k] && !layout[k] {
			t.Errorf("key %s of the original is not a setting", k)
		}
	}

	// Saving unchanged settings only adds this program's own keys.
	if err := Save(path, s, hosts); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	added := "QtProfile=\r\nQtFont=\r\nQtWindowState=\r\nQtHeaderState=\r\nQtSplitterState=\r\n"
	if string(b) != sample(t)+added {
		t.Errorf("saved file:\n%s", b)
	}
	if b, _ := os.ReadFile(HostsPath(path)); string(b) != "192.168.1.1\r\nrouter.lan\r\n" {
		t.Errorf("hosts file rewritten as %q", b)
	}

	// A changed setting is updated where it stands.
	s.PingTimeout, s.LowerPaneMode = 250, PaneChanges
	Save(path, s, hosts)
	b, _ = os.ReadFile(path)
	want2 := strings.NewReplacer("PingTimeout=1000", "PingTimeout=250", "LowerPaneMode=1", "LowerPaneMode=3").Replace(sample(t)) + added
	if string(b) != want2 {
		t.Errorf("after a change:\n%s", b)
	}
}

func TestUTF16File(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wide.cfg")
	enc := encoding{utf16: true, crlf: true}
	if err := writeText(path, "[General]\nWindowTitle=Büro\nPingSize=64\n", enc); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(path)
	if err != nil || s.WindowTitle != "Büro" || s.PingSize != 64 {
		t.Fatalf("loaded %q %d: %v", s.WindowTitle, s.PingSize, err)
	}
	Save(path, s, "")
	if b, _ := os.ReadFile(path); len(b) < 2 || b[0] != 0xFF || b[1] != 0xFE {
		t.Errorf("the file is no longer UTF-16")
	}
	if again, _, _ := Load(path); again != s {
		t.Errorf("UTF-16 round trip changed the settings")
	}
}

// The first file format had its own key names, modes counted from 0 and
// the host list in a [Hosts] section.
func TestOldFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.cfg")
	os.WriteFile(path, []byte("[General]\nPingTimeout=500\nTimeToLive=32\nSkipFirstAddress=1\nRememberAddresses=1\n"+
		"LowerPaneMode=2\nDisplayMode=0\nSortColumn=3\nSortDescending=1\nLogMode=2\nLogFile=/tmp/p.log\nLogTabDelimited=1\n"+
		"AutoExportFile=/tmp/out.html\nAutoExportNaming=2\nSoundFile=/tmp/a.wav\nPutIconOnTray=1\nWindowState=AAAA\n"+
		"\n# Extra context-menu entries.\n[CustomMenu]\nCaption0=Ping\nCommand0=ping %IPAddress%\n"+
		"\n# The host list.\n[Hosts]\n# office\n10.0.0.1 a=b\n[::1]:22\n"), 0o644)
	s, hosts, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Default()
	want.PingTimeout, want.TTL, want.CIDRSkipFirst, want.TrayIcon = 500, 32, true, true
	want.LowerPaneMode, want.DisplayMode, want.Sort = PaneChanges, ShowAll, 3|SortDescending
	want.LogPings, want.LogPingsMode, want.LogFilename, want.LogFileType = true, LogFailed, "/tmp/p.log", FileTab
	want.AutoExportFilename, want.AutoExportFileType = "/tmp/out.html", FileHTML
	want.AutoExportOverwriteMode, want.AutoExportOverwriteName = OverwriteNew, NameDateTime
	want.FailedSoundType, want.SuccessSoundType = SoundAudioFile, SoundAudioFile
	want.FailedAudioFilename, want.SuccessAudioFilename = "/tmp/a.wav", "/tmp/a.wav"
	want.QtWindowState = "AAAA"
	want.CustomMenu[0] = MenuItem{"Ping", "ping %IPAddress%"}
	if s != want {
		t.Errorf("loaded\n got %+v\nwant %+v", s, want)
	}
	if hosts != "# office\n10.0.0.1 a=b\n[::1]:22\n" {
		t.Errorf("hosts %q", hosts)
	}
	// Saving converts the file; loading it again gives the same.
	if err := Save(path, s, hosts); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	for _, gone := range []string{"TimeToLive", "SortColumn", "LogMode", "SoundFile", "\nWindowState", "[Hosts]", "10.0.0.1", "# "} {
		if strings.Contains(string(b), gone) {
			t.Errorf("%q is still in the saved file", gone)
		}
	}
	again, hostsAgain, _ := Load(path)
	if again != s || hostsAgain != hosts {
		t.Errorf("converted file loads differently:\n got %+v %q", again, hostsAgain)
	}
}

func TestLoadMissingAndBadValues(t *testing.T) {
	dir := t.TempDir()
	s, hosts, err := Load(filepath.Join(dir, "none.cfg"))
	if err != nil || s != Default() || hosts != "" {
		t.Errorf("missing file: %v", err)
	}
	path := filepath.Join(dir, "bad.cfg")
	os.WriteFile(path, []byte("[General]\nPingTimeout=abc\nPingEverySeconds=0\npingsize=64\nLowerPaneMode=9\n; note\nJunk\n"), 0o644)
	s, _, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.PingTimeout != Default().PingTimeout || s.PingEverySeconds != 1 || s.PingSize != 64 || s.LowerPaneMode != PaneAll {
		t.Errorf("got %+v", s)
	}
}

func TestSort(t *testing.T) {
	if col, desc := SplitSort(JoinSort(5, true)); col != 5 || !desc {
		t.Errorf("got %d %v", col, desc)
	}
	if col, desc := SplitSort(Default().Sort); col != SortNone || desc {
		t.Errorf("default sort is %d %v", col, desc)
	}
}

func TestResolve(t *testing.T) {
	if got := Resolve("office"); got != filepath.Join(Dir(), "office.cfg") {
		t.Errorf("bare name: %s", got)
	}
	for _, arg := range []string{"office.cfg", filepath.Join("some", "dir", "office"), "./office"} {
		if got := Resolve(arg); got != arg {
			t.Errorf("%s resolved to %s", arg, got)
		}
	}
	if Resolve("") != DefaultPath() || Name(filepath.Join("x", "office.cfg")) != "office" {
		t.Errorf("default path or name wrong")
	}
}

func TestEveryFieldHasUniqueFlag(t *testing.T) {
	s := Default()
	seen := map[string]bool{}
	for _, f := range Fields(&s) {
		if f.Flag == "" {
			continue
		}
		if seen[f.Flag] || f.Help == "" {
			t.Errorf("flag %q of %s is duplicated or has no help", f.Flag, f.Name)
		}
		seen[f.Flag] = true
	}
}

func TestWithoutOverrides(t *testing.T) {
	s := Default()
	s.PingTimeout, s.IPv6, s.PingSize = 900, true, 64 // as overridden on the command line
	overrides := []Override{
		{Name: "PingTimeout", Original: "500", Value: "900"},
		{Name: "IPv6", Original: "0", Value: "1"},
		{Name: "PingSize", Original: "32", Value: "64"},
	}
	s.PingSize = 128 // then changed in the window
	got := WithoutOverrides(s, overrides)
	if got.PingTimeout != 500 || got.IPv6 || got.PingSize != 128 {
		t.Errorf("got timeout %d ipv6 %v size %d", got.PingTimeout, got.IPv6, got.PingSize)
	}
	if s.PingTimeout != 900 {
		t.Errorf("the settings in use were modified")
	}
}

// Host lists saved by the original PingInfoView can be UTF-16.
func TestDecodeText(t *testing.T) {
	want := "10.0.0.1 caf\u00e9\nhost.example\n"
	le := []byte{0xFF, 0xFE}
	be := []byte{0xFE, 0xFF}
	for _, r := range "10.0.0.1 caf\u00e9\r\nhost.example\r\n" {
		le = append(le, byte(r), byte(r>>8))
		be = append(be, byte(r>>8), byte(r))
	}
	for name, b := range map[string][]byte{
		"UTF-16LE": le, "UTF-16BE": be,
		"UTF-8 BOM": append([]byte{0xEF, 0xBB, 0xBF}, want...), "UTF-8": []byte(want),
	} {
		if got := DecodeText(b); got != want {
			t.Errorf("%s: got %q", name, got)
		}
	}
	path := filepath.Join(t.TempDir(), "hosts.txt")
	if err := os.WriteFile(path, le, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadTextFile(path); err != nil || got != want {
		t.Errorf("ReadTextFile: %q, %v", got, err)
	}
}

// Only [General] holds settings; a key of the same name in a section
// this program does not own is someone else's.
func TestLoadIgnoresOtherSections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.cfg")
	os.WriteFile(path, []byte("[General]\nPingTimeout=500\n[Other]\nPingTimeout=9\nTTL=3\n"), 0o644)
	s, _, err := Load(path)
	if err != nil || s.PingTimeout != 500 || s.TTL != Default().TTL {
		t.Errorf("timeout %d, TTL %d, %v", s.PingTimeout, s.TTL, err)
	}
}
