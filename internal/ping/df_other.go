// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix && !linux && !darwin

package ping

import "errors"

func setDontFragment(fd int, v6 bool) error {
	return errors.New("don't fragment is not supported on this system")
}
