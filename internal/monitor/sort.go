// SPDX-License-Identifier: GPL-3.0-or-later

package monitor

import "sort"

func sortStable(rows []Row, c func(a, b *Row) int) {
	sort.SliceStable(rows, func(i, j int) bool { return c(&rows[i], &rows[j]) < 0 })
}
