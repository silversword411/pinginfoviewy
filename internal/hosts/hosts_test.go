// SPDX-License-Identifier: GPL-3.0-or-later

package hosts

import (
	"strings"
	"testing"
)

func labels(es []Entry) string {
	var s []string
	for _, e := range es {
		s = append(s, e.Label())
	}
	return strings.Join(s, " ")
}

func TestParsePlain(t *testing.T) {
	es, errs := Parse("\ufeff# comment\n8.8.8.8, example.com\n\n192.168.0.10-192.168.0.12\nmy-host.lan:443\n", Options{})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	want := "8.8.8.8 example.com 192.168.0.10 192.168.0.11 192.168.0.12 my-host.lan:443"
	if got := labels(es); got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if es[5].Port != 443 || es[5].Order != 6 {
		t.Errorf("bad entry %+v", es[5])
	}
}

func TestParseDescFormat(t *testing.T) {
	in := "192.168.1.30:443 HTTPS Web Site\nGroup: Routers\n10.0.0.1\tCore router\n[2001:db8::1]:22 ssh\n2001:db8::2\n"
	es, errs := Parse(in, Options{DescFormat: true})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if len(es) != 4 {
		t.Fatalf("got %d entries", len(es))
	}
	if es[0].Description != "HTTPS Web Site" || es[0].Port != 443 || es[0].Group != "" {
		t.Errorf("bad entry %+v", es[0])
	}
	if es[1].Group != "Routers" || es[1].Description != "Core router" {
		t.Errorf("bad entry %+v", es[1])
	}
	if es[2].Target != "2001:db8::1" || es[2].Port != 22 || es[2].Label() != "[2001:db8::1]:22" {
		t.Errorf("bad entry %+v", es[2])
	}
	if es[3].Target != "2001:db8::2" || es[3].Port != 0 {
		t.Errorf("bad entry %+v", es[3])
	}
}

func TestParseCIDR(t *testing.T) {
	es, _ := Parse("10.0.0.0/30", Options{})
	if got := labels(es); got != "10.0.0.0 10.0.0.1 10.0.0.2 10.0.0.3" {
		t.Errorf("got %q", got)
	}
	es, _ = Parse("10.0.0.5/30:80", Options{SkipFirst: true, SkipLast: true})
	if got := labels(es); got != "10.0.0.5:80 10.0.0.6:80" {
		t.Errorf("got %q", got)
	}
	es, _ = Parse("10.0.0.7/32", Options{SkipFirst: true, SkipLast: true})
	if got := labels(es); got != "10.0.0.7" {
		t.Errorf("got %q", got)
	}
}

func TestParseErrors(t *testing.T) {
	for _, in := range []string{"10.0.0.0/8", "host:99999", "10.0.0.9-10.0.0.1", "[::1", "1.2.3.4/xx", "::/64"} {
		es, errs := Parse(in, Options{})
		if len(errs) != 1 || len(es) != 0 {
			t.Errorf("%q: entries=%v errs=%v", in, es, errs)
		}
	}
}
