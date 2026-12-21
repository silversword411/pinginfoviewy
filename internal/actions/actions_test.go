// SPDX-License-Identifier: GPL-3.0-or-later

package actions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/silversword411/pinginfoviewy/internal/monitor"
)

func TestLogger(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ping.log")
	var l Logger
	row := monitor.Row{HostName: "h", IP: "10.0.0.1", Port: 80, Description: "a, b"}
	ts := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	l.Log(path, false, true, row, monitor.Record{Time: ts, OK: true, RTT: 2351 * time.Microsecond, TTL: 64, ReplyIP: "10.0.0.1", Status: "Succeeded"}, monitor.Display{HiRes: true})
	l.Log(path, false, true, row, monitor.Record{Time: ts, Status: "Request timed out"}, monitor.Display{HiRes: true})
	l.Close()
	b, _ := os.ReadFile(path)
	want := "Sent On,Host Name,IP Address,Reply IP Address,Status,Ping Time,TTL,Description\n" +
		"2026-01-02 03:04:05,h,10.0.0.1:80,10.0.0.1,Succeeded,2.351,64,\"a, b\"\n" +
		"2026-01-02 03:04:05,h,10.0.0.1:80,,Request timed out,,,\"a, b\"\n"
	if string(b) != want {
		t.Errorf("got:\n%s", b)
	}
}

func TestExportName(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	for _, c := range []struct {
		newFile, numeric bool
		want             string
	}{
		{false, true, "/x/out.csv"},
		{true, true, "/x/out_0007.csv"},
		{true, false, "/x/out_20260102_030405.csv"},
	} {
		if got := ExportName("/x/out.csv", c.newFile, c.numeric, 7, now); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
}

func TestWriteBeep(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beep.wav")
	if err := WriteBeep(path, 1); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(b), "RIFF") || len(b) != 44+22050*3/10*2 {
		t.Errorf("bad wav, %d bytes", len(b))
	}
}
