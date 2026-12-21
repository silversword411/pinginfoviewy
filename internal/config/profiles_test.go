// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// useTempDir points the per-user configuration directory at a temporary one.
func useTempDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir) // Linux and the BSDs
	t.Setenv("HOME", dir)            // macOS
	t.Setenv("AppData", dir)         // Windows
}

func TestProfiles(t *testing.T) {
	useTempDir(t)
	if got := Profiles(); len(got) != 0 {
		t.Fatalf("profiles before any is saved: %v", got)
	}
	if _, err := ReadProfile("office"); err == nil {
		t.Error("reading a profile that does not exist succeeded")
	}
	office := "10.0.27.1 linksys router\n\n10.0.25.1 guest\ngoogle.com internet\n"
	for name, hosts := range map[string]string{"office": office, "Home": "192.168.0.1\n8.8.8.8", "site b": ""} {
		if err := WriteProfile(name, hosts); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := Profiles(), []string{"Home", "office", "site b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("profiles: got %v, want %v", got, want)
	}
	if got, err := ReadProfile("office"); err != nil || got != office {
		t.Errorf("office: got %q, %v", got, err)
	}
	if got, _ := ReadProfile("Home"); got != "192.168.0.1\n8.8.8.8\n" {
		t.Errorf("Home: got %q", got)
	}

	if err := RenameProfile("Home", "office"); err == nil {
		t.Error("renaming onto another profile succeeded")
	}
	if err := RenameProfile("Home", "house"); err != nil {
		t.Fatal(err)
	}
	if ProfileExists("Home") || !ProfileExists("house") {
		t.Error("rename did not move the profile")
	}
	if err := DeleteProfile("house"); err != nil {
		t.Fatal(err)
	}
	if got, want := Profiles(), []string{"office", "site b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("profiles after delete: got %v, want %v", got, want)
	}
}

// A profile file keeps the encoding and line ends it was found with.
func TestProfileKeepsEncoding(t *testing.T) {
	useTempDir(t)
	src := filepath.Join(t.TempDir(), "PingInfoView_hosts.txt")
	original := "\xEF\xBB\xBF192.168.0.1\r\n192.168.0.254\r\n"
	if err := os.WriteFile(src, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ImportProfile("windows", src); err != nil {
		t.Fatal(err)
	}
	got, err := ReadProfile("windows")
	if err != nil || got != "192.168.0.1\n192.168.0.254\n" {
		t.Fatalf("read %q, %v", got, err)
	}
	// Writing the same list back leaves the file alone.
	WriteProfile("windows", got)
	if b, _ := os.ReadFile(ProfilePath("windows")); string(b) != original {
		t.Errorf("unchanged profile rewritten as %q", b)
	}
	WriteProfile("windows", got+"8.8.8.8\n")
	if b, _ := os.ReadFile(ProfilePath("windows")); string(b) != original+"8.8.8.8\r\n" {
		t.Errorf("changed profile written as %q", b)
	}
}

func TestValidProfileName(t *testing.T) {
	for _, name := range []string{"office", "Site B (guest)", "über_2", "a.b"} {
		if err := ValidProfileName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "  ", ".", "..", "a/b", `a\b`, "../x", "what?", "a:b", " lead", "trail ", "dot.", "tab\t"} {
		if ValidProfileName(name) == nil {
			t.Errorf("%q was accepted", name)
		}
		if WriteProfile(name, "x") == nil {
			t.Errorf("%q was written", name)
		}
	}
}

// The active profile is a setting; the configuration's own list is kept.
func TestProfileSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.cfg")
	s := Default()
	s.QtProfile = "office"
	if err := Save(path, s, "10.0.0.1\n"); err != nil {
		t.Fatal(err)
	}
	got, hosts, err := Load(path)
	if err != nil || got.QtProfile != "office" || hosts != "10.0.0.1\n" {
		t.Errorf("got profile %q, hosts %q, %v", got.QtProfile, hosts, err)
	}
}

// On a file system that tells capitals from small letters, a change of
// case must not replace another profile.
func TestRenameProfileCaseOnly(t *testing.T) {
	useTempDir(t)
	for name, hosts := range map[string]string{"office": "10.0.0.1\n", "Office": "10.0.0.2\n"} {
		if err := WriteProfile(name, hosts); err != nil {
			t.Fatal(err)
		}
	}
	if len(Profiles()) != 2 {
		t.Skip("the file system ignores case")
	}
	if err := RenameProfile("office", "Office"); err == nil {
		t.Error("renaming onto another profile succeeded")
	}
	if got, _ := ReadProfile("Office"); got != "10.0.0.2\n" {
		t.Errorf("Office now holds %q", got)
	}
}

func TestNoHostLists(t *testing.T) {
	useTempDir(t)
	cfg := filepath.Join(t.TempDir(), "x.cfg")
	if !NoHostLists(cfg, "") {
		t.Errorf("a new configuration has a host list")
	}
	if NoHostLists(cfg, "10.0.0.1\n") {
		t.Errorf("a list in the configuration file does not count")
	}
	// A list the user emptied leaves its file behind.
	if err := os.WriteFile(HostsPath(cfg), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if NoHostLists(cfg, "") {
		t.Errorf("an emptied host list does not count")
	}
	os.Remove(HostsPath(cfg))
	if err := WriteProfile("office", "10.0.0.1\n"); err != nil {
		t.Fatal(err)
	}
	if NoHostLists(cfg, "") {
		t.Errorf("a ping profile does not count")
	}
}
