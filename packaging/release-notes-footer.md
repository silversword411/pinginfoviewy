## Downloads

| System | File | How to use it |
| --- | --- | --- |
| Windows 10 and 11, 64-bit | [`pinginfoviewy-@VERSION@-windows-amd64.zip`](https://github.com/silversword411/pinginfoviewy/releases/download/v@VERSION@/pinginfoviewy-@VERSION@-windows-amd64.zip) | Unzip and run `pinginfoviewy.exe`. One portable file, nothing to install. |
| Ubuntu 24.04 and newer | [`pinginfoviewy_@VERSION@_ubuntu24.04_amd64.deb`](https://github.com/silversword411/pinginfoviewy/releases/download/v@VERSION@/pinginfoviewy_@VERSION@_ubuntu24.04_amd64.deb) | `sudo apt install ./pinginfoviewy_@VERSION@_ubuntu24.04_amd64.deb` |
| Debian 13 and newer | [`pinginfoviewy_@VERSION@_debian13_amd64.deb`](https://github.com/silversword411/pinginfoviewy/releases/download/v@VERSION@/pinginfoviewy_@VERSION@_debian13_amd64.deb) | `sudo apt install ./pinginfoviewy_@VERSION@_debian13_amd64.deb` |
| Fedora 45 | [`pinginfoviewy-@VERSION@-1.fc45.x86_64.rpm`](https://github.com/silversword411/pinginfoviewy/releases/download/v@VERSION@/pinginfoviewy-@VERSION@-1.fc45.x86_64.rpm) | `sudo dnf install ./pinginfoviewy-@VERSION@-1.fc45.x86_64.rpm` |
| Arch Linux | [`pinginfoviewy-@VERSION@-1-x86_64.pkg.tar.zst`](https://github.com/silversword411/pinginfoviewy/releases/download/v@VERSION@/pinginfoviewy-@VERSION@-1-x86_64.pkg.tar.zst) | `sudo pacman -U pinginfoviewy-@VERSION@-1-x86_64.pkg.tar.zst` |
| Other Linux, x86-64 | [`pinginfoviewy-@VERSION@-linux-amd64.tar.gz`](https://github.com/silversword411/pinginfoviewy/releases/download/v@VERSION@/pinginfoviewy-@VERSION@-linux-amd64.tar.gz) | Install Qt 6 (Widgets and Multimedia) from your distribution, unpack and run `./pinginfoviewy`. |
| macOS, Apple silicon | [`pinginfoviewy-@VERSION@-macos-arm64.tar.gz`](https://github.com/silversword411/pinginfoviewy/releases/download/v@VERSION@/pinginfoviewy-@VERSION@-macos-arm64.tar.gz) | `brew install qt`, unpack and run `./pinginfoviewy` from a terminal. |
| macOS, Intel | [`pinginfoviewy-@VERSION@-macos-amd64.tar.gz`](https://github.com/silversword411/pinginfoviewy/releases/download/v@VERSION@/pinginfoviewy-@VERSION@-macos-amd64.tar.gz) | The same. |

`SHA256SUMS` holds the checksums of these files: `sha256sum --check --ignore-missing SHA256SUMS`.

- The Windows program is not code-signed, so SmartScreen may warn the first
  time it runs: choose **More info**, then **Run anyway**.
- The macOS download is a plain executable, not an `.app` bundle, and is not
  signed. If macOS blocks it, run
  `xattr -d com.apple.quarantine pinginfoviewy` once.
- The Linux tarball was built on Ubuntu 24.04 and needs Qt 6.4 or newer.
