// SPDX-License-Identifier: GPL-3.0-or-later

package gui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	qt "github.com/mappu/miqt/qt6"

	"github.com/silversword411/pinginfoviewy/internal/config"
)

// A ping profile is a named host list (see config.Profiles). The active
// one is cfg.QtProfile; "" is the configuration's own list, shown as
// the default list. While a profile or hosts from the command line are
// shown, savedHosts keeps the configuration's own list.

const defaultListName = "Default list"

// profileActive tells whether the hosts shown belong to a profile.
func (a *app) profileActive() bool { return a.cfg.QtProfile != "" && !a.cliHosts }

// ownHosts is the configuration's own host list.
func (a *app) ownHosts() string {
	if a.cliHosts || a.cfg.QtProfile != "" {
		return a.savedHosts
	}
	return a.hostText
}

// resolveProfile loads the hosts of the profile the settings name. A
// profile that is gone falls back to the configuration's own list.
func (a *app) resolveProfile() {
	if a.cfg.QtProfile == "" || a.cliHosts {
		return
	}
	text, err := config.ReadProfile(a.cfg.QtProfile)
	if err != nil {
		a.win.StatusBar().ShowMessage2("Ping profile "+a.cfg.QtProfile+" was not found; using the default list", 8000)
		a.cfg.QtProfile = ""
		return
	}
	a.hostText = text
}

// refreshProfiles fills the toolbar's profile box and selects the list
// in use.
func (a *app) refreshProfiles() {
	if a.profileBox == nil {
		return
	}
	a.profileNames = config.Profiles()
	if p := a.cfg.QtProfile; p != "" && !slices.Contains(a.profileNames, p) {
		a.profileNames = append(a.profileNames, p)
	}
	a.profileBox.Clear()
	a.profileBox.AddItem(defaultListName)
	a.profileBox.AddItems(a.profileNames)
	index := 0
	switch {
	case a.cliHosts:
		a.profileBox.AddItem("(command line)")
		index = len(a.profileNames) + 1
	case a.cfg.QtProfile != "":
		index = slices.Index(a.profileNames, a.cfg.QtProfile) + 1
	}
	a.profileBox.SetCurrentIndex(index)
}

// switchProfile pings the profile called name instead of the current
// list; "" is the default list. Settings and layout stay as they are.
func (a *app) switchProfile(name string) {
	if name == a.cfg.QtProfile && !a.cliHosts {
		a.refreshProfiles()
		return
	}
	a.saveConfig() // keep the list being left up to date
	own := a.ownHosts()
	text := own
	if name != "" {
		var err error
		if text, err = config.ReadProfile(name); err != nil {
			qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
			a.refreshProfiles()
			return
		}
	}
	a.savedHosts = own
	a.setProfile(name, text)
}

// setProfile shows text as the hosts of the profile called name and
// starts pinging them from zero.
func (a *app) setProfile(name, text string) {
	a.mon.Stop()
	a.cfg.QtProfile, a.hostText, a.cliHosts = name, text, false
	a.keepProfileChoice()
	a.resetLower()
	a.applyView()
	if strings.TrimSpace(text) != "" && a.loadHosts(true) {
		a.mon.Start()
		return
	}
	a.mon.SetEntries(nil)
	a.saveConfig()
	a.pingOptions()
}

// keepProfileChoice makes a choice of profile made in the window last,
// where --profile had set it for one run only.
func (a *app) keepProfileChoice() {
	a.overrides = slices.DeleteFunc(a.overrides, func(o config.Override) bool { return o.Name == "QtProfile" })
}

// askProfileName asks for a profile name until it is valid; "" means the
// user cancelled.
func (a *app) askProfileName(title, suggestion string) string {
	name := suggestion
	for {
		ok := false
		name = strings.TrimSpace(qt.QInputDialog_GetText4(a.win.QWidget, title, "Profile name:", qt.QLineEdit__Normal, name, &ok))
		if !ok {
			return ""
		}
		if err := config.ValidProfileName(name); err != nil {
			qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
			continue
		}
		return name
	}
}

// confirmReplace asks before another profile's hosts are replaced.
func (a *app) confirmReplace(name string) bool {
	if !config.ProfileExists(name) || (a.profileActive() && name == a.cfg.QtProfile) {
		return true
	}
	return qt.QMessageBox_Question(a.win.QWidget, Title,
		"A ping profile named "+name+" already exists. Replace its hosts?") == qt.QMessageBox__Yes
}

// saveProfileAs saves the hosts shown as a profile and makes it the
// active one. Pinging carries on.
func (a *app) saveProfileAs() {
	name := a.askProfileName("Save Profile As", a.cfg.QtProfile)
	if name == "" || !a.confirmReplace(name) {
		return
	}
	if err := config.WriteProfile(name, a.hostText); err != nil {
		qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
		return
	}
	a.savedHosts = a.ownHosts()
	a.cfg.QtProfile, a.cliHosts = name, false
	a.keepProfileChoice()
	a.saveConfig()
	a.applyView()
	a.win.StatusBar().ShowMessage2("Saved ping profile "+name, 6000)
}

// importProfile copies a host list file in as a profile and switches to it.
func (a *app) importProfile() {
	path := qt.QFileDialog_GetOpenFileName4(a.win.QWidget, "New Profile From File", "",
		"Text files (*.txt);;All files (*)")
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err != nil {
		qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
		return
	}
	suggestion := strings.TrimSuffix(config.Name(path), "_hosts")
	name := a.askProfileName("New Profile From File", suggestion)
	if name == "" || !a.confirmReplace(name) {
		return
	}
	if a.profileActive() && name == a.cfg.QtProfile {
		a.loadFile(path) // the active profile: its hosts are replaced
		return
	}
	if err := config.ImportProfile(name, path); err != nil {
		qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
		return
	}
	a.switchProfile(name)
}

// renameProfile renames the active profile.
func (a *app) renameProfile() {
	old := a.cfg.QtProfile
	name := a.askProfileName("Rename Profile", old)
	if name == "" || name == old {
		return
	}
	a.saveConfig()
	if err := config.RenameProfile(old, name); err != nil {
		qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
		return
	}
	a.cfg.QtProfile = name
	a.keepProfileChoice()
	a.saveConfig()
	a.applyView()
}

// deleteProfile deletes the active profile and goes back to the default
// list.
func (a *app) deleteProfile() {
	name := a.cfg.QtProfile
	if qt.QMessageBox_Question(a.win.QWidget, Title,
		"Delete the ping profile "+name+" and its host list?") != qt.QMessageBox__Yes {
		return
	}
	if err := config.DeleteProfile(name); err != nil && !os.IsNotExist(err) {
		qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
		return
	}
	a.setProfile("", a.savedHosts)
}

// fillProfileMenu lists the profiles and what can be done with them.
func (a *app) fillProfileMenu(menu *qt.QMenu) {
	menu.Clear()
	a.refreshProfiles() // picks up files added by hand
	add := func(text string, checked bool, fn func()) {
		act := qt.NewQAction5(text, menu.QObject)
		act.SetCheckable(true)
		act.SetChecked(checked)
		act.OnTriggered(fn)
		menu.AddAction(act)
	}
	add(defaultListName, !a.cliHosts && a.cfg.QtProfile == "", func() { a.switchProfile("") })
	for _, name := range a.profileNames {
		// An ampersand in a name is not a keyboard shortcut.
		add(strings.ReplaceAll(name, "&", "&&"), a.profileActive() && name == a.cfg.QtProfile,
			func() { a.switchProfile(name) })
	}
	menu.AddSeparator()
	item := func(text string, enabled bool, fn func()) {
		act := qt.NewQAction5(text, menu.QObject)
		act.SetEnabled(enabled)
		act.OnTriggered(fn)
		menu.AddAction(act)
	}
	menu.AddAction(a.actNewProfile)
	item("&Save As...", true, a.saveProfileAs)
	item("&Rename...", a.profileActive(), a.renameProfile)
	item("&Delete...", a.profileActive(), a.deleteProfile)
	menu.AddSeparator()
	item("&Open Profiles Folder", true, func() {
		dir := config.ProfilesDir()
		if err := os.MkdirAll(dir, 0o755); err != nil {
			qt.QMessageBox_Warning(a.win.QWidget, Title, err.Error())
			return
		}
		qt.QDesktopServices_OpenUrl(qt.QUrl_FromLocalFile(filepath.Clean(dir)))
	})
}
