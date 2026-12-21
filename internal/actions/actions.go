// SPDX-License-Identifier: GPL-3.0-or-later

// Package actions holds what happens around a ping result besides showing
// it: running commands, logging and naming automatic export files.
package actions

import (
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/silversword411/pinginfoviewy/internal/monitor"
)

var varRE = regexp.MustCompile(`%([A-Za-z0-9]+)%`)

// Expand replaces %Variable% references with values quoted for the
// system's command interpreter, so a hostile host name or description
// cannot add commands or arguments of its own.
func Expand(command string, vars map[string]string) string {
	return varRE.ReplaceAllStringFunc(command, func(m string) string {
		v, ok := vars[strings.Trim(m, "%")]
		if !ok {
			return m
		}
		return quote(v)
	})
}

// ShellExecutePrefix marks a custom command that opens a file or URL.
const ShellExecutePrefix = "ShellExecute:"

// Run starts a command line without waiting for it: through /bin/sh on
// Unix, as a plain program with arguments on Windows. A command starting
// with "ShellExecute:" is opened with the default application instead.
func Run(command string, vars map[string]string) error {
	command = strings.TrimSpace(command)
	if command == "" {
		return nil
	}
	var cmd *exec.Cmd
	if len(command) >= len(ShellExecutePrefix) && strings.EqualFold(command[:len(ShellExecutePrefix)], ShellExecutePrefix) {
		target := varRE.ReplaceAllStringFunc(strings.TrimSpace(command[len(ShellExecutePrefix):]), func(m string) string {
			if v, ok := vars[strings.Trim(m, "%")]; ok {
				return v
			}
			return m
		})
		cmd = openCommand(target)
	} else {
		cmd = shellCommand(Expand(command, vars))
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// Logger appends ping results to a delimited text file.
type Logger struct {
	mu   sync.Mutex
	path string
	tab  bool
	f    *os.File
}

// Log appends one result. The file is opened on first use and reopened
// when the path changes; an empty path closes it.
func (l *Logger) Log(path string, tab, header bool, row monitor.Row, rec monitor.Record, d monitor.Display) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if path != l.path || tab != l.tab {
		if l.f != nil {
			l.f.Close()
			l.f = nil
		}
		l.path, l.tab = path, tab
	}
	if path == "" {
		return nil
	}
	fields := []string{d.Time(rec.Time), row.HostName, row.Address(), rec.ReplyIP,
		rec.Status, "", "", row.Description}
	if rec.OK {
		fields[5] = monitor.FormatRTT(rec.RTT, d.HiRes)
		if rec.TTL > 0 {
			fields[6] = strconv.Itoa(rec.TTL)
		}
	}
	if l.f == nil {
		st, statErr := os.Stat(path)
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		l.f = f
		if header && (statErr != nil || st.Size() == 0) {
			l.f.WriteString(l.line([]string{"Sent On", "Host Name", "IP Address", "Reply IP Address",
				"Status", "Ping Time", "TTL", "Description"}))
		}
	}
	_, err := l.f.WriteString(l.line(fields))
	return err
}

// Close closes the log file.
func (l *Logger) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		l.f.Close()
		l.f, l.path = nil, ""
	}
}

func (l *Logger) line(fields []string) string {
	if l.tab {
		return strings.Join(fields, "\t") + "\n"
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	w.Write(fields)
	w.Flush()
	return b.String()
}

// ExportName returns the file to write for an automatic export. With
// newFile each save gets its own file, numbered when numeric and named
// after the date and time otherwise; n counts the saves of this session
// from 1.
func ExportName(path string, newFile, numeric bool, n int, now time.Time) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	switch {
	case !newFile:
		return path
	case numeric:
		return fmt.Sprintf("%s_%04d%s", base, n, ext)
	}
	return base + "_" + now.Format("20060102_150405") + ext
}

// tones are the two notes, in Hz, of each built-in sound type.
var tones = [][2]float64{{880, 660}, {660, 880}, {1047, 1047}, {523, 392}, {784, 988}, {440, 440}}

// WriteBeep writes a short two-note WAV file, used for the built-in alert
// sounds because the system bell is silent on many desktops. tone is the
// sound type, from 1; an unknown type gets the first.
func WriteBeep(path string, tone int) error {
	if tone < 1 || tone > len(tones) {
		tone = 1
	}
	notes := tones[tone-1]
	const rate = 22050
	n := rate * 3 / 10
	data := make([]byte, 0, 44+n*2)
	le := binary.LittleEndian
	data = append(data, "RIFF"...)
	data = le.AppendUint32(data, uint32(36+n*2))
	data = append(data, "WAVEfmt "...)
	data = le.AppendUint32(data, 16)
	data = le.AppendUint16(data, 1) // PCM
	data = le.AppendUint16(data, 1) // mono
	data = le.AppendUint32(data, rate)
	data = le.AppendUint32(data, rate*2)
	data = le.AppendUint16(data, 2)
	data = le.AppendUint16(data, 16)
	data = append(data, "data"...)
	data = le.AppendUint32(data, uint32(n*2))
	for i := 0; i < n; i++ {
		freq := notes[0]
		if i > n/2 {
			freq = notes[1]
		}
		fade := math.Min(1, math.Min(float64(i), float64(n-i))/300)
		v := math.Sin(2*math.Pi*freq*float64(i)/rate) * 0.5 * fade
		data = le.AppendUint16(data, uint16(int16(v*math.MaxInt16)))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
