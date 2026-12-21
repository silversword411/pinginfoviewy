// SPDX-License-Identifier: GPL-3.0-or-later

package actions

import (
	"os/exec"
	"strings"
	"syscall"
)

// quote makes a value a single program argument. Commands are started
// directly, not through cmd.exe, so only argument splitting matters.
func quote(v string) string {
	if v == "" {
		return `""`
	}
	return syscall.EscapeArg(v)
}

// shellCommand starts the program named by the first word of line and
// hands it the whole line unchanged, as Windows programs expect. Use
// "cmd /c ..." in the command when you need cmd.exe features.
func shellCommand(line string) *exec.Cmd {
	program := line
	if strings.HasPrefix(line, `"`) {
		if end := strings.Index(line[1:], `"`); end >= 0 {
			program = line[1 : end+1]
		}
	} else if end := strings.IndexAny(line, " \t"); end >= 0 {
		program = line[:end]
	}
	cmd := exec.Command(program)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
	return cmd
}

func openCommand(target string) *exec.Cmd {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
}
