// SPDX-License-Identifier: GPL-3.0-or-later

package netinfo

import "os/exec"

func gateway() string {
	b, err := exec.Command("route", "-n", "get", "default").Output()
	if err != nil {
		return ""
	}
	return parseRouteGet(string(b))
}
