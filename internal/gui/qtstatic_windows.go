// SPDX-License-Identifier: GPL-3.0-or-later

//go:build windowsqtstatic

package gui

// The portable Windows build links Qt statically (make windows-static), so
// Qt cannot load plugins from files. miqt imports the platform and style
// plugins; qtstatic_windows.cpp imports the audio backend used for alert
// sounds.

/*
#cgo CXXFLAGS: -std=c++17
#cgo pkg-config: Qt6Multimedia
*/
import "C"
