# PingInfoViewY

Ping many hosts at once and watch the results in a table. For Linux,
macOS and Windows, written in Go with a Qt 6 window.

![Main window](docs/screenshot.png)

PingInfoViewY reproduces the behaviour of NirSoft's Windows utility
[PingInfoView](https://www.nirsoft.net/utils/multiple_ping_tool.html). It
is an independent program written from scratch: it shares no code with the
original and is not affiliated with or endorsed by NirSoft.

## Features

- ICMP pings over IPv4 and IPv6, and TCP connection tests (`host:port`),
  without root on most systems.
- Host lists with IP ranges, CIDR blocks, descriptions, comments and
  named, collapsible groups.
- Per-host statistics: succeeded and failed counts, % failed, consecutive
  failures (current, maximum and longest duration), last, average, minimum
  and maximum ping time, TTL, last success and failure times, reply
  address, host name and MAC address.
- A Ping Graph column: a sparkline of each host's last pings, with bar
  height showing the ping time and red bars marking failures.
- A lower pane with the ping history of the selected host: every ping,
  failed pings only, or one line per change of status. It shows every
  ping kept in memory, however many, and reads only the rows on screen.
- Sort by any column in either pane, show only
  succeeded or failed hosts, enable or disable hosts, dark background,
  striped rows, grid lines, failed hosts in red, tooltips, times in GMT,
  three MAC address formats, custom font.
- Reads and writes the original's `PingInfoView.cfg` and host list file,
  so one configuration works in both programs.
- Column Settings (F4): choose which columns are shown, in what order and
  how wide. Right-clicking the column header or a host opens the same menu.
- Save or copy the table as text, tab-delimited, CSV, aligned text, HTML
  (two layouts) or XML. Periodic automatic export and a ping log.
- A sound and a shell command when a host fails or recovers, after a
  chosen number of consecutive failures or successes. Each sound is a
  built-in beep or a WAV or MP3 file of your own.
- System tray icon, start hidden, always on top, drag a host file onto the
  window, your own context-menu commands.
- A command line that can also ping once without a window and save the
  result, for scripts and cron.

## Install

Every release has ready-made downloads on the
[releases page](https://github.com/silversword411/pinginfoviewy/releases/latest).

| System | Install |
| --- | --- |
| Windows 10 and 11 | Download `pinginfoviewy-<version>-windows-amd64.zip`, unzip it and run `pinginfoviewy.exe`. It is one portable file: nothing to install, no administrator rights. |
| Ubuntu 24.04 and newer | Download `pinginfoviewy_<version>_ubuntu24.04_amd64.deb`, then `sudo apt install ./pinginfoviewy_<version>_ubuntu24.04_amd64.deb` |
| Debian 13 and newer | Download `pinginfoviewy_<version>_debian13_amd64.deb`, then `sudo apt install ./pinginfoviewy_<version>_debian13_amd64.deb` |
| Fedora 45 | Download `pinginfoviewy-<version>-1.fc45.x86_64.rpm`, then `sudo dnf install ./pinginfoviewy-<version>-1.fc45.x86_64.rpm` |
| Arch Linux | Download `pinginfoviewy-<version>-1-x86_64.pkg.tar.zst`, then `sudo pacman -U pinginfoviewy-<version>-1-x86_64.pkg.tar.zst`. Or from the AUR: `yay -S pinginfoviewy` (or any other AUR helper) |
| Other Linux | Install Qt 6 (Widgets and Multimedia), download `pinginfoviewy-<version>-linux-amd64.tar.gz`, unpack it and run `./pinginfoviewy` |
| macOS | `brew install qt`, download `pinginfoviewy-<version>-macos-arm64.tar.gz` (Apple silicon) or `pinginfoviewy-<version>-macos-amd64.tar.gz` (Intel), unpack it and run `./pinginfoviewy` from a terminal |

The Windows and macOS programs are not code-signed. Windows SmartScreen may
warn the first time: choose **More info**, then **Run anyway**. If macOS
blocks the program, run `xattr -d com.apple.quarantine pinginfoviewy` once.
The macOS download is a plain executable, not an `.app` bundle, and has had
less testing than Linux and Windows.

`SHA256SUMS` on the releases page holds the checksum of every download;
`sha256sum --check --ignore-missing SHA256SUMS` checks the ones you have. A
release that also has `SHA256SUMS.asc` is signed, and its notes say how to
check the signature.

The `.deb` and `.rpm` packages are not in a package repository, so
`apt upgrade` and `dnf upgrade` do not update them; install the newer file
the same way.

## Build from source

### Requirements

Go 1.26 or newer, a C++ compiler, pkg-config and Qt 6 (Widgets and
Multimedia).

| System | Command |
| --- | --- |
| Arch | `sudo pacman -S go qt6-base qt6-multimedia base-devel` |
| Debian / Ubuntu | `sudo apt install golang build-essential pkg-config qt6-base-dev qt6-multimedia-dev` |
| Fedora | `sudo dnf install golang gcc-c++ qt6-qtbase-devel qt6-qtmultimedia-devel` |
| macOS | `brew install go qt pkg-config` |
| Windows | [MSYS2](https://www.msys2.org/), then in its **UCRT64** shell: `pacman -S make git mingw-w64-ucrt-x86_64-{go,gcc,pkgconf,qt6-base,qt6-multimedia}` |

### Build

```sh
git clone https://github.com/silversword411/pinginfoviewy.git
cd pinginfoviewy
make build                 # creates bin/pinginfoviewy
sudo make install          # optional: /usr/local, with menu entry, icon, man page and completions
```

The first build compiles the Qt binding and takes several minutes.

On macOS `make build` gives a plain executable, not an `.app` bundle; run
it from a terminal.

On Windows build in the MSYS2 UCRT64 shell with
`GOROOT=/ucrt64/lib/go make build`, which creates `bin\pinginfoviewy.exe`.
That program uses Qt's DLLs and runs from the MSYS2 shell; it is the build
for working on the code. The Windows build needs no administrator rights to
ping.

The portable `pinginfoviewy.exe` of the releases has Qt linked in. It is
cross-compiled on Linux, in a container, with podman or docker:

```sh
make windows-static        # creates dist/pinginfoviewy-<version>-windows-amd64.zip
```

`make deb` builds the `.deb` package on Debian or Ubuntu, `make rpm` the
`.rpm` package on Fedora (it needs `rpm-build`), and `make tarball` the
`.tar.gz` on Linux or macOS. [docs/RELEASING.md](docs/RELEASING.md)
describes how a release is made.

### Ping permission on Linux

The program uses unprivileged ICMP sockets. Most distributions allow them
for every user. If every ping fails with "Cannot open ICMP socket", allow
them:

```sh
sudo sysctl -w net.ipv4.ping_group_range="0 2147483647"
```

To keep that after a reboot, put `net.ipv4.ping_group_range = 0 2147483647`
in a file under `/etc/sysctl.d/`. Alternatively give the binary the raw
socket capability: `sudo setcap cap_net_raw+ep "$(command -v pinginfoviewy)"`.
TCP pings never need any of this.

## Usage

Start `pinginfoviewy`, type or paste the hosts into **Ping Options** and
press Start. The dialog is laid out like the original's, with the same
defaults: 1000 ms timeout, ping again every second, 32-byte pings. **Update Settings** applies changes to a running session without
clearing the statistics.

### Host list

One entry per line:

```
# a comment
192.168.1.1                      a single address
router.lan                       a host name
192.168.1.10-192.168.1.20        an IPv4 range
192.168.2.0/24                   a CIDR block
192.168.1.30:443                 TCP ping of a port
[2001:db8::1]:22                 TCP ping of an IPv6 address
```

With **Use IP-Host Description format** the rest of each line is the
host's description. In either format a `Group: name` line starts a group
that holds the hosts after it, and a bare `Group:` line ends it:

```
192.168.1.1        Router
192.168.1.30:443   HTTPS web site
Group: Printers
192.168.1.50       Office
192.168.1.51       Warehouse
```

Without that option a line may hold several hosts separated by spaces or
commas.

### Command line

```
pinginfoviewy [OPTION]... [HOST]...
```

Hosts given on the command line (or with `--load-file`) are pinged at once
in place of the saved list. They and any setting options apply to that run
only: the configuration file keeps its own list and values unless you
change them in the window.

| Option | Meaning |
| --- | --- |
| `-f`, `--load-file FILE` | Read the host list from FILE (`-` for standard input) |
| `--config NAME` | Use a saved configuration by name, or a configuration file by path |
| `-h`, `--help` | Show every option |
| `--completion SHELL` | Print the completion script for bash, zsh or fish |
| `-V`, `--version` | Show the version |

With a save option the program opens no window: it pings every host,
writes the file and exits. Use `-` as FILE for standard output.

| Option | Format |
| --- | --- |
| `--text FILE` | One block of `Name : Value` lines per host |
| `--tab FILE` | Tab-delimited |
| `--csv FILE` | Comma-delimited |
| `--tabular FILE` | Aligned columns |
| `--html FILE` | HTML table, one row per host |
| `--vhtml FILE` | HTML, one small table per host |
| `--xml FILE` | XML |
| `-c`, `--count N` | Ping each host N times before saving (default 1) |

Every setting is also an option that overrides the configuration file for
that run, for example `--interval 2`, `--ping-timeout 1000`,
`--desc-format`, `--ipv6`, `--ping-size 64`, `--ttl 32`,
`--max-concurrent-pings 100`. Boolean options are switched off with
`--name=false`. `pinginfoviewy --help` lists all of them.

The packages and `make install` set up Tab completion of options, files and
host names for bash, zsh and fish. For the tarball, write the script
yourself, for example in bash:

```sh
pinginfoviewy --completion bash > ~/.local/share/bash-completion/completions/pinginfoviewy
```

Examples:

```sh
pinginfoviewy 192.168.1.0/24
pinginfoviewy -f hosts.txt --desc-format --interval 2
pinginfoviewy --csv - --count 3 --ping-timeout 1000 example.com 1.1.1.1:443
```

The exit status is 0 on success, 1 on an error and 2 on invalid usage. A
host that does not answer is a result, not an error.

#### Coming from PingInfoView on Windows

| PingInfoView | PingInfoViewY |
| --- | --- |
| `/loadfile FILE` | `--load-file FILE` |
| `/stext`, `/stab`, `/scomma`, `/stabular`, `/shtml`, `/sverhtml`, `/sxml` | `--text`, `--tab`, `--csv`, `--tabular`, `--html`, `--vhtml`, `--xml` |
| `/PingTimeout 500` | `--ping-timeout 500` |
| `/PingEvery 1`, `/PingEverySeconds 5` | `--ping-every`, `--interval 5` |
| `/IPHostDescFormat 1` | `--desc-format` |
| `/StartPingImmediately 1` | `--start-immediately` |
| `/IPv6 1`, `/IPv6SourceAddress ADDR` | `--ipv6`, `--source-ipv6 ADDR` |
| `/ResolveEveryPing 1`, `/ResolveAddresses 1` | `--resolve-every-ping`, `--resolve-addresses` |
| `/WindowTitle TEXT`, `/PingSize 32` | `--window-title TEXT`, `--ping-size 32` |
| `/MaxConcurrentPings 500` | `--max-concurrent-pings 500` |

### Alerts and commands

**Options > Advanced Options** (F9) sets the sounds for failure and for
recovery, the number of consecutive failures and successes before
alerting, and commands to run when a host starts failing or answers again.
**Sound Test** plays the sound as currently chosen. The beeps themselves
are switched on in the Options menu. The same window holds the ping log,
the lower pane mode, the ping history limit and the automatic export.
The limit is the total for all hosts, shared out evenly (at least 100
pings a host); it is also how far back the lower pane goes. Each ping
kept takes roughly 250 bytes while its host is selected and half that
otherwise.
The Options menu and this window are laid out like the original's.
MP3 files need Qt's multimedia codecs; WAV files always play.

Commands run through `/bin/sh` on Linux
and macOS. On Windows the program named first is started directly with the
rest as its arguments; begin the command with `cmd /c` if you need
`cmd.exe` features. Commands may use these variables:

`%HostName%` `%IPAddress%` `%Port%` `%ReplyIPAddress%` `%Description%`
`%SucceedCount%` `%FailedCount%` `%ConsecutiveFailedCount%`
`%MaxConsecutiveFailedCount%` `%MaxConsecutiveFailedTime%`
`%PercentFailed%` `%TotalSentPings%` `%LastPingStatus%` `%LastPingTime%`
`%LastPingTTL%` `%AveragePingTime%` `%MinimumPingTime%`
`%MaximumPingTime%` `%LastSucceedOn%` `%LastFailedOn%` `%Order%`
`%MACAddress%` `%Disabled%`

Each value is inserted already quoted as one argument, so write the
variable bare and do not put quotes around it:

```sh
notify-send "Host down" %HostName%
```

The failure sound plays on every failed ping once the threshold is
reached; the failure command runs once, when the threshold is reached.

### Configuration file

Settings live in `pinginfoviewy.cfg` in the per-user configuration
directory (`~/.config/pinginfoviewy/` on Linux,
`~/Library/Application Support/pinginfoviewy/` on macOS,
`%AppData%\pinginfoviewy\` on Windows), and the host list, exactly as
typed, in `pinginfoviewy_hosts.txt` beside it. Both are rewritten when the
program exits, so edit them while the program is closed. On the first
launch, when no host list or ping profile has been saved yet, the list
starts with a **LAN** group (the loopback addresses, this computer's
address and its default gateway) and an **Internet** group (`1.1.1.1`).
Untick
**Remember addresses list** in Ping Options to leave the host list file
alone.

#### Sharing a file with the original PingInfoView

The file is the original's `PingInfoView.cfg`: the same `[General]`
section, key names and values, with the host list in
`PingInfoView_hosts.txt` beside it. Copy the pair from Windows and open
it with **Options > Settings Sets > Load...** or
`pinginfoviewy --config /path/to/PingInfoView.cfg`; copy it back and the
original reads what this program saved.

Three things are not shared:

- **Window layout.** The original's `WinPos`, `Columns`, `PingsColumns`
  and `MainFont` are left exactly as found, and this program keeps its own
  layout in `QtWindowState`, `QtHeaderState`, `QtSplitterState` and
  `QtFont`, which the original ignores. `Sort` and `PingsSort` are shared,
  but the two programs number their columns differently.
- **Custom menu entries**, in a `[CustomMenu]` section of this program's
  own (below).
- **Audio files.** A sound file that does not exist on this machine, such
  as `C:\Windows\Media\tada.wav`, is replaced by a built-in tone when
  played; the setting itself is kept.

Lines the program does not recognise, such as keys of a newer version of
the original, are written back untouched.

A file from an earlier version of this program, with the host list in a
`[Hosts]` section, is still read and is converted the next time it is
saved.

#### Several configurations (settings sets)

Each configuration is a `.cfg` file with its `_hosts.txt`, so you can keep
one per site or task. The window calls them settings sets, under
**Options > Settings Sets**:

- The submenu lists the files in the configuration directory; pick one to
  switch.
- **Save As...** (Ctrl+Shift+S) writes the current settings, layout and
  host list to a new file and switches to it.
- **Load...** (Ctrl+Shift+L) opens a file from anywhere.
- `pinginfoviewy --config office` starts with `office.cfg` from the
  configuration directory; `--config /path/to/file.cfg` uses any file.

A configuration swaps everything: settings, layout and host list. To
change only the hosts, use ping profiles.

#### Ping profiles

A ping profile is a named host list. Switching profiles changes what is
pinged and nothing else: the settings and the window layout stay as they
are, and every configuration sees the same profiles.

- Pick a profile from the **Profile** box on the toolbar or from
  **File > Profiles**. **Default list** is the configuration's own
  host list, which a profile never overwrites.
- **New From File...** (Ctrl+L) copies in a host list file, such as a
  `PingInfoView_hosts.txt`, as a profile and switches to it; give it the
  name of the profile in use to replace that profile's hosts.
  **Save As...** saves the hosts on screen under a name and switches to
  it. **Rename...** and **Delete...** act on the profile in use.
- To change the default list, edit it in Ping Options.
- The host list in Ping Options is the active profile's, and changes to it
  are saved to that profile.
- `pinginfoviewy --profile office` starts with the profile `office` for
  that run, in the window or on the command line.

Each profile is a text file, `profiles/<name>.txt` in the configuration
directory, in the same format as the host list file: one host per line,
exactly as typed. Files you put there yourself appear in the list;
**Open Profiles Folder** shows the directory.
  With a save option it pings that configuration's hosts without a window:
  `pinginfoviewy --config office --csv office.csv`.

Switching saves the configuration you leave, then restarts pinging with
the new one. The window title shows the name of a non-default
configuration. The program always starts with the default configuration
unless `--config` says otherwise.

Up to ten extra entries for the table's context menu go in a
`[CustomMenu]` section. A caption of `-` is a separator, and a command
starting with `ShellExecute:` opens a file or URL with the default
application:

```ini
[CustomMenu]
Caption0=Ping in a terminal
Command0=xterm -hold -e ping %IPAddress%
Caption1=-
Caption2=Open in browser
Command2=ShellExecute:http://%IPAddress%/
```

## Differences from the original

- On Windows, the hop limit (TTL) of IPv6 replies is not shown, and the
  MAC address is found for IPv4 hosts only.
- Command-line options use the GNU `--long-option` style.
- The MAC address is read from the system's neighbour table after a
  successful ping. Nothing extra is sent to find it.
- The Ping Graph column is an addition; the original has no graph. It is
  drawn in the window only and is not part of exports or sorting.
- Export file layouts are similar to the original's but not byte-identical.
- There are no translation files yet; the interface is in English.
- "Copy Stuck Threads Report" is "Copy Diagnostics Report".
- Always On Top depends on the window manager; Wayland compositors may
  ignore it. The tray icon needs a desktop with a system tray.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Contributors are listed in
[AUTHORS](AUTHORS).

## Licence

Copyright © 2026 silversword411 and contributors.

This program is free software: you can redistribute it and/or modify it
under the terms of the GNU General Public License as published by the Free
Software Foundation, either version 3 of the License, or (at your option)
any later version. It is distributed WITHOUT ANY WARRANTY. See
[LICENSE](LICENSE).

It links to [Qt 6](https://www.qt.io/) (LGPL-3.0) and uses
[miqt](https://github.com/mappu/miqt) (MIT),
[pflag](https://github.com/spf13/pflag) (BSD-3-Clause) and
[golang.org/x/net](https://pkg.go.dev/golang.org/x/net) (BSD-3-Clause).

"PingInfoView" and "NirSoft" are names of their owner, used here only to
describe what this program is modelled on.
