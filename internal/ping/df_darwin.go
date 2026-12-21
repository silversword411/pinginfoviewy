// SPDX-License-Identifier: GPL-3.0-or-later

package ping

import "syscall"

const (
	ipDontFrag   = 28 // IP_DONTFRAG
	ipv6DontFrag = 62 // IPV6_DONTFRAG
)

func setDontFragment(fd int, v6 bool) error {
	if v6 {
		return syscall.SetsockoptInt(fd, syscall.IPPROTO_IPV6, ipv6DontFrag, 1)
	}
	return syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, ipDontFrag, 1)
}
