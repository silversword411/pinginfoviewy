// SPDX-License-Identifier: GPL-3.0-or-later

package arp

import (
	"os/exec"
	"strings"
	"syscall"
)

func table() map[string]string {
	out := map[string]string{}
	// "  192.168.1.1           a4-2b-b0-0c-01-ff     dynamic"
	cmd := exec.Command("arp", "-a")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} // no console flash
	b, err := cmd.Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || strings.Count(f[1], "-") != 5 {
			continue
		}
		if mac := strings.ReplaceAll(f[1], "-", ":"); validMAC(mac) && mac != "ff:ff:ff:ff:ff:ff" {
			out[f[0]] = strings.ToUpper(mac)
		}
	}
	return out
}
