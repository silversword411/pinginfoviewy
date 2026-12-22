# Changelog

All notable changes are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project
uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- ICMP (IPv4 and IPv6) and TCP pings of many hosts at once, without root.
- Host lists with ranges, CIDR blocks, `host:port`, descriptions, comments
  and named groups.
- Table with per-host statistics, sorting, row filters, enable/disable,
  a per-host history pane, dark and striped rows.
- Export to text, tab-delimited, CSV, tabular text, HTML (two layouts) and
  XML; clipboard copy; HTML report.
- Sounds and shell commands on failure and recovery, a ping log,
  periodic automatic export, system tray icon, custom context-menu entries.
- GNU-style command line, including windowless one-shot runs that save
  the results to a file.
- Column Settings window (F4): show, hide, reorder and set the width of
  the columns, as in the original.
- Disabled column, between Order and MAC Address.
- One right-click menu for the rows and the column header, as in the
  original, with the main menu's shortcuts.
- Ping Graph column: a sparkline of each host's recent pings.
- Windows support: pings through the Windows ICMP API without
  administrator rights.
- Properties window (File menu, Alt+Enter) showing every field of the
  selected host.
- Several configurations: save the settings and host list under a name,
  switch between them under **Options > Settings Sets**, and pick one
  with `--config NAME`.
- Ping profiles: named host lists to switch between from the toolbar or
  **File > Profiles**, with the settings and layout left as they are;
  create them from a host list file (Ctrl+L), save, rename and delete
  them, or pick one with `--profile NAME`.
- The configuration file is the original PingInfoView's `PingInfoView.cfg`:
  same key names and values, with the host list in `<name>_hosts.txt`
  beside it, so one configuration works in both programs. Lines the
  program does not own are kept as found.
- Options the original has: grid lines, tooltips, failed pings in red,
  times in GMT, MAC address format, switching MAC lookup off, unlimited
  ping history, separate sounds for failure and recovery, consecutive
  successes before the recovery alert, automatic export only on change and
  with a chosen file type, sorting the lower pane.
- The Options menu and the Advanced Options window follow the original's
  layout item for item, with a Sound Test button for each alert sound and
  MP3 as well as WAV audio files.
- The View menu follows the original's order and adds sorting by disabled
  state, Auto Size Columns (cells only) beside Auto Size Columns+Headers,
  and Refresh (F5).
- On the first launch, with no saved host list or ping profile, the list
  starts with a LAN group (loopback, this computer's address and its
  default gateway) and an Internet group (1.1.1.1).
- Ready-made downloads with every release: a portable Windows program
  (one `pinginfoviewy.exe` in a zip, Qt linked in), `.deb` packages for
  Ubuntu 24.04 and Debian 13, an `.rpm` package for Fedora 45, a Linux
  tarball, macOS tarballs for Apple silicon and Intel, and a package for
  Arch Linux, which is also in the AUR.
- A man page, `pinginfoviewy(1)`, and AppStream metadata for software
  centres, both installed by `make install`.
- Tab completion of options, files and host names in bash, zsh and fish,
  installed by the packages and `make install`; `--completion SHELL` prints
  the script.
- Releases can carry `SHA256SUMS.asc`, a signature of the checksums made
  with the project's release key.
- The Windows program carries its icon and version details.
