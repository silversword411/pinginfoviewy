# Contributing to PingInfoViewY

Bug reports, fixes and features are welcome.

## Reporting a problem

Open an issue with the host list (anonymised if needed), the options you
used, your operating system, Qt version and the output of
`pinginfoviewy --version`. If pings look stuck, add the text from
**Help > Copy Diagnostics Report**.

Please report security problems privately; see [SECURITY.md](SECURITY.md).

## Building

You need Go (the version in `go.mod` or newer), a C++ compiler, pkg-config
and the Qt 6 development files for Widgets and Multimedia.

| System | Packages |
| --- | --- |
| Arch | `go qt6-base qt6-multimedia base-devel` |
| Debian / Ubuntu | `golang build-essential pkg-config qt6-base-dev qt6-multimedia-dev` |
| Fedora | `golang gcc-c++ qt6-qtbase-devel qt6-qtmultimedia-devel` |
| macOS | `brew install go qt pkg-config` |
| Windows (MSYS2 UCRT64) | `make git mingw-w64-ucrt-x86_64-{go,gcc,pkgconf,qt6-base,qt6-multimedia}` |

```sh
make build     # bin/pinginfoviewy
make vet test  # formatting, go vet and unit tests
make smoke     # opens the window offscreen and pings loopback
```

The first build compiles the Qt binding and takes several minutes; later
builds are fast.

## Layout

| Path | Contents |
| --- | --- |
| `cmd/pinginfoviewy` | Command line and program entry |
| `internal/hosts` | Host list parser |
| `internal/ping` | One ICMP or TCP probe |
| `internal/monitor` | Scheduling, statistics, table columns |
| `internal/export` | File formats |
| `internal/actions` | Commands, log file, alert sound |
| `internal/config` | Settings, INI file, flag definitions |
| `internal/arp` | MAC address lookup |
| `internal/gui` | The Qt window |
| `packaging` | AUR, `.deb`, `.rpm` and portable Windows builds, release notes |
| `docs` | Man page, screenshot, [release instructions](docs/RELEASING.md) |

Code that differs by system lives in files named for it (`_linux.go`,
`_darwin.go`, `_windows.go`, `_unix.go`). Everything outside
`internal/gui` is free of Qt and has unit tests. Keep
logic there when you can, so it can be tested without a display.

## Pull requests

- One topic per pull request, with a short description of what changed
  and how you tested it.
- Run `make vet test` before pushing. Add a test for behaviour you add or
  fix outside the window code.
- A new setting is one field in `internal/config/config.go`; its
  command-line flag and INI key follow from the field.
- Update `README.md` and `CHANGELOG.md` when behaviour changes.
- A new or changed command-line option also goes in the man page,
  `docs/pinginfoviewy.1`.
- Add yourself to `AUTHORS`.

## Releases

Maintainers: pushing a `vX.Y.Z` tag builds and publishes a release. The
steps, and how to update the AUR package, are in
[docs/RELEASING.md](docs/RELEASING.md).

## Licence of contributions

The project is licensed under the GNU General Public License, version 3
or later. By submitting a contribution you agree to license it under the
same terms. New source files start with:

```go
// SPDX-License-Identifier: GPL-3.0-or-later
```

Do not copy code, icons or text from NirSoft PingInfoView or any other
program whose licence does not allow it. This project reproduces
behaviour, not material.
