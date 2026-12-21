// SPDX-License-Identifier: GPL-3.0-or-later

package arp

import (
	"fmt"
	"os/exec"
	"strings"
)

func table() map[string]string {
	out := map[string]string{}
	// "? (192.168.1.1) at a4:2b:b0:c:1:ff on en0 ifscope [ethernet]"
	b, err := exec.Command("arp", "-an").Output()
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 4 || f[2] != "at" {
			continue
		}
		parts := strings.Split(f[3], ":")
		if len(parts) != 6 {
			continue
		}
		for i, p := range parts { // macOS drops leading zeros
			parts[i] = fmt.Sprintf("%02s", p)
		}
		if mac := strings.Join(parts, ":"); validMAC(mac) {
			out[strings.Trim(f[1], "()")] = strings.ToUpper(mac)
		}
	}
	return out
}
