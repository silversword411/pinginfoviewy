// SPDX-License-Identifier: GPL-3.0-or-later

package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A ping profile is a named host list: a text file in ProfilesDir(), in
// the format of a configuration's _hosts.txt. Profiles hold no settings,
// so switching between them changes only what is pinged, and every
// configuration sees the same profiles.

// ProfilesDir is the directory holding the ping profiles.
func ProfilesDir() string { return filepath.Join(Dir(), "profiles") }

// ProfilePath is the file of the profile called name.
func ProfilePath(name string) string { return filepath.Join(ProfilesDir(), name+".txt") }

// Profiles returns the names of the saved profiles, sorted.
func Profiles() []string {
	paths, _ := filepath.Glob(filepath.Join(ProfilesDir(), "*.txt"))
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, Name(p))
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	return names
}

// NoHostLists tells whether nothing has been saved to ping yet: the
// configuration at cfgPath has no host list, in its file or beside it,
// and there is no ping profile. hosts is the list Load returned.
func NoHostLists(cfgPath, hosts string) bool {
	if strings.TrimSpace(hosts) != "" || len(Profiles()) > 0 {
		return false
	}
	_, err := os.Stat(HostsPath(cfgPath))
	return os.IsNotExist(err)
}

// ValidProfileName reports why name cannot be a profile's name, or nil.
func ValidProfileName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("the profile needs a name")
	case name != strings.TrimSpace(name) || name == "." || name == ".." || strings.HasSuffix(name, "."):
		return fmt.Errorf("%q cannot be used as a profile name", name)
	case strings.ContainsAny(name, `/\<>:"|?*`) || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' }):
		return errors.New(`a profile name cannot contain any of / \ < > : " | ? *`)
	}
	return nil
}

// ProfileExists tells whether a profile called name is saved.
func ProfileExists(name string) bool {
	if ValidProfileName(name) != nil {
		return false
	}
	_, err := os.Stat(ProfilePath(name))
	return err == nil
}

// ReadProfile returns the host list of the profile called name.
func ReadProfile(name string) (string, error) {
	if err := ValidProfileName(name); err != nil {
		return "", err
	}
	text, _, err := readText(ProfilePath(name))
	if os.IsNotExist(err) {
		return "", fmt.Errorf("there is no ping profile named %q", name)
	}
	return text, err
}

// WriteProfile saves hosts as the profile called name, creating the
// directory. An existing file keeps its encoding and line ends, and is
// left alone when it already holds the same list.
func WriteProfile(name, hosts string) error {
	if err := ValidProfileName(name); err != nil {
		return err
	}
	if hosts = strings.TrimRight(strings.ReplaceAll(hosts, "\r\n", "\n"), "\n"); hosts != "" {
		hosts += "\n"
	}
	path := ProfilePath(name)
	was, enc, err := readText(path)
	if err == nil && was == hosts {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeText(path, hosts, enc)
}

// RenameProfile gives the profile called from the name to. It does not
// replace another profile.
func RenameProfile(from, to string) error {
	if err := ValidProfileName(to); err != nil {
		return err
	}
	// On a file system that ignores case, a change of case only is a
	// rename of the file onto itself.
	if there, err := os.Stat(ProfilePath(to)); err == nil {
		if own, err := os.Stat(ProfilePath(from)); err != nil || !os.SameFile(own, there) {
			return fmt.Errorf("a ping profile named %q already exists", to)
		}
	}
	return os.Rename(ProfilePath(from), ProfilePath(to))
}

// DeleteProfile removes the profile called name.
func DeleteProfile(name string) error {
	if err := ValidProfileName(name); err != nil {
		return err
	}
	return os.Remove(ProfilePath(name))
}

// ImportProfile copies the host list file src, byte for byte, in as the
// profile called name, replacing one of that name.
func ImportProfile(name, src string) error {
	if err := ValidProfileName(name); err != nil {
		return err
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(ProfilesDir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(ProfilePath(name), b, 0o644)
}
