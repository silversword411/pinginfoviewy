// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

func completionTestFlags() *pflag.FlagSet {
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.SortFlags = false
	fs.StringP("load-file", "f", "", "read the host list from `FILE` (- for standard input)")
	fs.String("completion", "", "print the completion script of `SHELL`")
	fs.Int("interval", 1, "seconds between pings")
	fs.Bool("desc-format", false, "host list lines are 'host description' [x]: y")
	fs.String("log-file", "", "ping log file")
	fs.String("screenshot", "", "hidden")
	fs.MarkHidden("screenshot")
	return fs
}

func TestCompletionFlags(t *testing.T) {
	got := completionFlags(completionTestFlags())
	want := []completionFlag{
		{"load-file", "f", "read the host list from FILE (- for standard input)", argFile},
		{"completion", "", "print the completion script of SHELL", argShell},
		{"interval", "", "seconds between pings", argOther},
		{"desc-format", "", "host list lines are 'host description' [x]: y", argNone},
		{"log-file", "", "ping log file", argFile},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d flags, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("flag %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestWriteCompletion(t *testing.T) {
	wants := map[string][]string{
		"bash": {"--load-file|-f|--log-file)", "--interval)", "'--load-file -f --completion --interval --desc-format --log-file'", "complete -F _app app"},
		"zsh":  {"#compdef app", `'(-f --load-file)'{-f,--load-file}'[read the host list from FILE (- for standard input)]:file:_files'`, `'--desc-format[host list lines are '\''host description'\'' \[x\]\: y]'`, "'--interval[seconds between pings]:value:'", ":shell:(bash zsh fish)'"},
		"fish": {"complete -c app -l load-file -s f -r -F -d ", "complete -c app -l interval -x -d 'seconds between pings'", `-l desc-format -d 'host list lines are \'host description\' [x]: y'`, "-x -a 'bash zsh fish'"},
	}
	for _, shell := range completionShells {
		var b bytes.Buffer
		if err := writeCompletion(&b, shell, "app", completionTestFlags()); err != nil {
			t.Fatal(err)
		}
		script := b.String()
		for _, want := range wants[shell] {
			if !strings.Contains(script, want) {
				t.Errorf("%s: no %q in:\n%s", shell, want, script)
			}
		}
		if strings.Contains(script, "screenshot") {
			t.Errorf("%s: the hidden option is offered", shell)
		}
		// The shell itself checks the syntax, where it is installed.
		if path, err := exec.LookPath(shell); err == nil {
			file := filepath.Join(t.TempDir(), "completion")
			if err := os.WriteFile(file, b.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(path, "-n", file).CombinedOutput(); err != nil {
				t.Errorf("%s -n: %v\n%s", shell, err, out)
			}
		}
	}
	if err := writeCompletion(&bytes.Buffer{}, "csh", "app", completionTestFlags()); err == nil {
		t.Error("an unknown shell is accepted")
	}
}
