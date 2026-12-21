#!/bin/sh
# SPDX-License-Identifier: GPL-3.0-or-later
#
# Builds the portable Windows program: one pinginfoviewy.exe with Qt linked
# in. Runs inside the image of packaging/windows/Dockerfile, started by
# `make windows-static`, with the source tree as the working directory.
#
#   VERSION  version to report (default 0.1.0); a leading "v" is dropped
#
# Writes dist/windows/pinginfoviewy.exe and, for the release,
# dist/pinginfoviewy-<version>-windows-amd64.zip with the program and the
# licence.
set -eu

QT=${QT_STATIC:-/qt}
VERSION=${VERSION:-0.1.0}
VERSION=${VERSION#v}
OUT=dist/windows/pinginfoviewy.exe
ZIP=dist/pinginfoviewy-$VERSION-windows-amd64.zip
HOST=x86_64-w64-mingw32
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# --- pkg-config files -------------------------------------------------------
# This Qt build ships none. cgo only needs the include paths from them; the
# libraries are listed once, in CGO_LDFLAGS below.
pc() { # name, description, requires, include directories...
    name=$1 desc=$2 requires=$3
    shift 3
    cflags=
    for dir in "$@"; do cflags="$cflags -I$QT/$dir"; done
    {
        echo "Name: $name"
        echo "Description: $desc"
        echo "Version: 6"
        echo "Requires: $requires"
        echo "Cflags:$cflags"
    } > "$work/$name.pc"
}
pc Qt6Platform "Qt platform" "" mkspecs/win32-g++ include
pc Qt6Core "Qt Core" Qt6Platform include/QtCore
pc Qt6Gui "Qt Gui" Qt6Core include/QtGui
pc Qt6Widgets "Qt Widgets" Qt6Gui include/QtWidgets
pc Qt6Network "Qt Network" Qt6Core include/QtNetwork
pc Qt6Multimedia "Qt Multimedia" "Qt6Gui Qt6Network" include/QtMultimedia
pc Qt6MultimediaWidgets "Qt Multimedia Widgets" "Qt6Multimedia Qt6Widgets" include/QtMultimediaWidgets
export PKG_CONFIG_PATH="$work"
export PKG_CONFIG_LIBDIR="$work"

# --- libraries --------------------------------------------------------------
# Every Qt library and plugin has a .prl file that lists what it must be
# linked with. Collect them for the modules and plugins the program uses.
prl_libs() {
    for prl in "$@"; do
        sed -n 's/^QMAKE_PRL_LIBS = //p' "$prl"
    done | tr ' ' '\n' | sed \
        -e "s|\\\$\\\$\\[QT_INSTALL_PREFIX\\]|$QT|" \
        -e "s|\\\$\\\$\\[QT_INSTALL_LIBS\\]|$QT/lib|" \
        -e "s|\\\$\\\$\\[QT_INSTALL_PLUGINS\\]|$QT/plugins|"
}
libs=$(prl_libs \
    "$QT/lib/Qt6MultimediaWidgets.prl" \
    "$QT/plugins/platforms/qwindows.prl" \
    "$QT/plugins/styles/qwindowsvistastyle.prl" \
    "$QT/plugins/multimedia/windowsmediaplugin.prl")
objects=$(echo "$libs" | grep '\.obj$' | sort -u | tr '\n' ' ')
archives=$(echo "$libs" | grep '\.a$' | sort -u | tr '\n' ' ')
system=$(echo "$libs" | grep '^-l' | sort -u | tr '\n' ' ')

# The resource objects are named by more than one cgo package, hence
# --allow-multiple-definition.
export CGO_LDFLAGS="-static -static-libgcc -static-libstdc++ -Wl,--allow-multiple-definition $objects -Wl,--start-group $archives -Wl,--end-group $system -lwinpthread"
export CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=$HOST-gcc CXX=$HOST-g++

# --- icon and version details -----------------------------------------------
syso=cmd/pinginfoviewy/resource_windows_amd64.syso
numbers=$(echo "$VERSION" | sed 's/[^0-9.].*//')
v1=$(echo "$numbers" | cut -d. -f1) v2=$(echo "$numbers" | cut -d. -f2) v3=$(echo "$numbers" | cut -d. -f3)
sed -e "s/@VERSION@/$VERSION/g" -e "s/@V1@/${v1:-0}/g" -e "s/@V2@/${v2:-0}/g" -e "s/@V3@/${v3:-0}/g" \
    packaging/windows/pinginfoviewy.rc.in > "$work/pinginfoviewy.rc"
$HOST-windres -I packaging/windows -O coff -o "$syso" "$work/pinginfoviewy.rc"

# --- build ------------------------------------------------------------------
mkdir -p "$(dirname "$OUT")"
go build -trimpath -buildvcs=false -tags windowsqtstatic \
    -ldflags "-s -w -H windowsgui -X main.version=$VERSION" \
    -o "$OUT" ./cmd/pinginfoviewy

# --- check that the program is self-contained --------------------------------
# It may only import DLLs that are part of Windows.
imports=$($HOST-objdump -p "$OUT" | sed -n 's/^[[:space:]]*DLL Name: //p' | tr '[:upper:]' '[:lower:]' | sort -u)
foreign=$(echo "$imports" | grep -E '^(qt6|lib|msys|mingw|zlib|icu)' || true)
if [ -n "$foreign" ]; then
    echo "error: $OUT needs DLLs that Windows does not provide:" >&2
    echo "$foreign" >&2
    exit 1
fi
echo "$OUT: $(wc -c < "$OUT") bytes, imports only Windows DLLs:"
echo "$imports" | tr '\n' ' '
echo

# --- zip ---------------------------------------------------------------------
cp LICENSE dist/windows/LICENSE.txt
rm -f "$ZIP"
(cd dist/windows && zip -q "../$(basename "$ZIP")" pinginfoviewy.exe LICENSE.txt)
echo "$ZIP: $(wc -c < "$ZIP") bytes"
