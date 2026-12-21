// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package actions

import (
	"os/exec"
	"runtime"
	"strings"
)

// quote makes a value a single shell word.
func quote(v string) string {
	return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
}

func shellCommand(line string) *exec.Cmd { return exec.Command("/bin/sh", "-c", line) }

func openCommand(target string) *exec.Cmd {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", target)
	}
	return exec.Command("xdg-open", target)
}
