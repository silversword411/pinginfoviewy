// SPDX-License-Identifier: GPL-3.0-or-later

package netinfo

import "os"

func gateway() string {
	b, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return ""
	}
	return parseProcRoute(string(b))
}
