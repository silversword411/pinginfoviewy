// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"os"
	"syscall"
)

// The Windows build is a GUI program, so it starts without a console.
// When it is run from a terminal, attach to that terminal so --help and
// the save options can print. Output that is redirected to a file or a
// pipe already works and is left alone.
func init() {
	const attachParentProcess = ^uintptr(0)
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	if ok, _, _ := kernel32.NewProc("AttachConsole").Call(attachParentProcess); ok == 0 {
		return
	}
	valid := func(f *os.File) bool {
		t, err := syscall.GetFileType(syscall.Handle(f.Fd()))
		return err == nil && t != syscall.FILE_TYPE_UNKNOWN
	}
	if !valid(os.Stdout) {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stdout = f
		}
	}
	if !valid(os.Stderr) {
		if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			os.Stderr = f
		}
	}
}
