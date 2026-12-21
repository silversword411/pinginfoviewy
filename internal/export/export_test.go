// SPDX-License-Identifier: GPL-3.0-or-later

package export

import (
	"strings"
	"testing"
)

var sample = Table{
	Title:   "Report",
	Headers: []string{"Host Name", "% Failed", "Description"},
	Rows:    [][]string{{"a.example", "0.00%", "x, <y> & \"z\""}, {"b", "50.00%", ""}},
}

func render(t *testing.T, f Format, tb Table) string {
	t.Helper()
	var b strings.Builder
	if err := Write(&b, f, tb); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestFormats(t *testing.T) {
	if got := render(t, CSV, sample); got != "Host Name,% Failed,Description\na.example,0.00%,\"x, <y> & \"\"z\"\"\"\nb,50.00%,\n" {
		t.Errorf("csv:\n%s", got)
	}
	noHead := sample
	noHead.NoHeader = true
	if got := render(t, Tab, noHead); got != "a.example\t0.00%\tx, <y> & \"z\"\nb\t50.00%\t\n" {
		t.Errorf("tab:\n%q", got)
	}
	if got := render(t, Tabular, sample); !strings.HasPrefix(got, "Host Name  % Failed  Description\n=========  ========  ============\na.example  0.00%  ") {
		t.Errorf("tabular:\n%s", got)
	}
	if got := render(t, Text, sample); !strings.Contains(got, "Host Name   : a.example\n% Failed    : 0.00%\n") {
		t.Errorf("text:\n%s", got)
	}
	if got := render(t, XML, sample); !strings.Contains(got, "<percent_failed>50.00%</percent_failed>") ||
		!strings.Contains(got, "<description>x, &lt;y&gt; &amp; &#34;z&#34;</description>") {
		t.Errorf("xml:\n%s", got)
	}
	if got := render(t, HTML, sample); !strings.Contains(got, "<td>x, &lt;y&gt; &amp; &#34;z&#34;</td>") || strings.Count(got, "<tr>") != 3 {
		t.Errorf("html:\n%s", got)
	}
	if got := render(t, VHTML, sample); strings.Count(got, "<table>") != 2 {
		t.Errorf("vhtml:\n%s", got)
	}
}

func TestFromPath(t *testing.T) {
	for path, want := range map[string]Format{"a.CSV": CSV, "a.tsv": Tab, "a.html": HTML, "a.xml": XML, "a.txt": Text, "a": Text} {
		if got := FromPath(path); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
}
