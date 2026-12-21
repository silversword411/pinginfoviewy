// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windowsqtstatic

#include <QtPlugin>

// Windows Media Foundation backend of Qt Multimedia: plays WAV and MP3.
Q_IMPORT_PLUGIN(QWindowsMediaPlugin)
