// SPDX-License-Identifier: GPL-3.0-or-later

package netinfo

import (
	"os/exec"
	"syscall"
)

func gateway() string {
	cmd := exec.Command("route", "print", "-4", "0.0.0.0")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} // no console flash
	b, err := cmd.Output()
	if err != nil {
		return ""
	}
	return parseRoutePrint(string(b))
}
