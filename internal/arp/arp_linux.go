// SPDX-License-Identifier: GPL-3.0-or-later

package arp

import (
	"os"
	"os/exec"
	"strings"
)

func table() map[string]string {
	out := map[string]string{}
	// IPv4: "IP address  HW type  Flags  HW address  Mask  Device"
	if b, err := os.ReadFile("/proc/net/arp"); err == nil {
		for i, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if i > 0 && len(f) >= 4 && validMAC(f[3]) {
				out[f[0]] = strings.ToUpper(f[3])
			}
		}
	}
	// IPv6: "fe80::1 dev eth0 lladdr aa:bb:cc:dd:ee:ff router REACHABLE"
	if b, err := exec.Command("ip", "-6", "neigh", "show").Output(); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			for i := 1; i+1 < len(f); i++ {
				if f[i] == "lladdr" && validMAC(f[i+1]) {
					out[f[0]] = strings.ToUpper(f[i+1])
				}
			}
		}
	}
	return out
}
