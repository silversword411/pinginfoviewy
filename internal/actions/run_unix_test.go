// SPDX-License-Identifier: GPL-3.0-or-later

//go:build unix

package actions

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExpandQuotes(t *testing.T) {
	vars := map[string]string{"HostName": "x'; rm -rf ~; '", "IPAddress": "10.0.0.1"}
	got := Expand("notify %IPAddress% %HostName% %Unknown% 100%", vars)
	want := `notify '10.0.0.1' 'x'\''; rm -rf ~; '\''' %Unknown% 100%`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestRunPassesValuesSafely(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out")
	err := Run("printf %s %Description% > "+out, map[string]string{"Description": "$(echo pwned) `id`"})
	if err != nil {
		t.Fatal(err)
	}
	var b []byte
	for i := 0; i < 100 && len(b) == 0; i++ {
		time.Sleep(20 * time.Millisecond)
		b, _ = os.ReadFile(out)
	}
	if string(b) != "$(echo pwned) `id`" {
		t.Errorf("got %q", b)
	}
}
