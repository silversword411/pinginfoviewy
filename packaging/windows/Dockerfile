# SPDX-License-Identifier: GPL-3.0-or-later
#
# Cross-compiler image for the portable Windows build: Go, MinGW-w64 and a
# static Qt 6. Used by `make windows-static`; see docs/RELEASING.md.
#
# The Qt download and the approach follow miqt's
# docker/win64-cross-go1.26-qt6.5-static.Dockerfile (MIT licence).

FROM docker.io/library/debian:13 AS qt

RUN apt-get update && \
    apt-get install -qy --no-install-recommends ca-certificates wget libarchive-tools && \
    rm -rf /var/lib/apt/lists/*

# Static Qt for MinGW, built by Fsu0413:
# https://build-qt.fsu0413.me/6.5-series/6.5.3-for-windows/index.html
ARG QT_ARCHIVE=Qt6.5.3-Windows-x86_64-MinGW13.2.0-msvcrt-staticFull-20240527
ARG QT_SHA256=66684817adc07ff746e8f6b5d9225ea76899940876c3f6f8392df0b0a750544f
RUN wget -nv "https://sourceforge.net/projects/fsu0413-qtbuilds/files/Qt6.5/Windows-x86_64/MinGW-GCC/${QT_ARCHIVE}.7z" && \
    echo "${QT_SHA256}  ${QT_ARCHIVE}.7z" | sha256sum -c && \
    mkdir /qt && \
    bsdtar xf "${QT_ARCHIVE}.7z" -C /qt --strip-components 1 && \
    rm "${QT_ARCHIVE}.7z"

FROM docker.io/library/golang:1.26-trixie

RUN apt-get update && \
    apt-get install -qy --no-install-recommends make pkg-config zip \
        gcc-mingw-w64-x86-64 g++-mingw-w64-x86-64 mingw-w64-x86-64-dev binutils-mingw-w64-x86-64 && \
    rm -rf /var/lib/apt/lists/*

COPY --from=qt /qt /qt

ENV QT_STATIC=/qt
WORKDIR /src
