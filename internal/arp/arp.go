// SPDX-License-Identifier: GPL-3.0-or-later

// Package arp reads the system neighbour table to find the MAC addresses
// of hosts on the local subnet. It never sends packets itself.
package arp

import "strings"

// Table maps an IP address (as text) to a MAC address.
func Table() map[string]string { return table() }

func validMAC(mac string) bool {
	return strings.Count(mac, ":") == 5 && mac != "00:00:00:00:00:00"
}
