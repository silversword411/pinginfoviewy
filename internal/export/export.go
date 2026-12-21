// SPDX-License-Identifier: GPL-3.0-or-later

// Package export writes a table of text cells in the supported file formats.
package export

import (
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Format is an output file format.
type Format string

const (
	Text    Format = "text"    // one "Name : Value" block per row
	Tab     Format = "tab"     // tab-delimited
	CSV     Format = "csv"     // comma-delimited
	Tabular Format = "tabular" // aligned columns
	HTML    Format = "html"    // one table, a row per item
	VHTML   Format = "vhtml"   // one small table per item
	XML     Format = "xml"
)

// Formats lists every format with a description, in menu order.
var Formats = []struct {
	Format Format
	Name   string
	Ext    string
}{
	{Text, "Text file", "txt"},
	{Tab, "Tab-delimited text file", "tsv"},
	{Tabular, "Tabular text file", "txt"},
	{CSV, "Comma-delimited text file", "csv"},
	{HTML, "HTML file - horizontal", "html"},
	{VHTML, "HTML file - vertical", "html"},
	{XML, "XML file", "xml"},
}

// FromPath guesses the format from a file extension.
func FromPath(path string) Format {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv":
		return CSV
	case ".tsv", ".tab":
		return Tab
	case ".htm", ".html":
		return HTML
	case ".xml":
		return XML
	}
	return Text
}

// Table is the data to export.
type Table struct {
	Title   string
	Headers []string
	Rows    [][]string
	// NoHeader omits the header line of CSV and tab-delimited output.
	NoHeader bool
}

// File writes the table to path; "-" means standard output.
func File(path string, f Format, t Table) error {
	if path == "-" {
		return Write(os.Stdout, f, t)
	}
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := Write(out, f, t); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Write writes the table in the given format.
func Write(w io.Writer, f Format, t Table) error {
	var b strings.Builder
	switch f {
	case CSV:
		cw := csv.NewWriter(&b)
		if !t.NoHeader {
			cw.Write(t.Headers)
		}
		cw.WriteAll(t.Rows)
		if err := cw.Error(); err != nil {
			return err
		}
	case Tab:
		clean := strings.NewReplacer("\t", " ", "\n", " ", "\r", "")
		line := func(cells []string) {
			for i, c := range cells {
				if i > 0 {
					b.WriteByte('\t')
				}
				b.WriteString(clean.Replace(c))
			}
			b.WriteByte('\n')
		}
		if !t.NoHeader {
			line(t.Headers)
		}
		for _, r := range t.Rows {
			line(r)
		}
	case Tabular:
		width := make([]int, len(t.Headers))
		for i, h := range t.Headers {
			width[i] = utf8.RuneCountInString(h)
		}
		for _, r := range t.Rows {
			for i, c := range r {
				width[i] = max(width[i], utf8.RuneCountInString(c))
			}
		}
		line := func(cells []string) {
			var l strings.Builder
			for i, c := range cells {
				fmt.Fprintf(&l, "%-*s  ", width[i], c)
			}
			b.WriteString(strings.TrimRight(l.String(), " ") + "\n")
		}
		line(t.Headers)
		rule := make([]string, len(width))
		for i, n := range width {
			rule[i] = strings.Repeat("=", n)
		}
		line(rule)
		for _, r := range t.Rows {
			line(r)
		}
	case HTML:
		htmlHead(&b, t.Title)
		b.WriteString("<table>\n<tr>")
		for _, h := range t.Headers {
			b.WriteString("<th>" + html.EscapeString(h) + "</th>")
		}
		b.WriteString("</tr>\n")
		for _, r := range t.Rows {
			b.WriteString("<tr>")
			for _, c := range r {
				b.WriteString("<td>" + html.EscapeString(c) + "</td>")
			}
			b.WriteString("</tr>\n")
		}
		b.WriteString("</table>\n</body>\n</html>\n")
	case VHTML:
		htmlHead(&b, t.Title)
		for _, r := range t.Rows {
			b.WriteString("<table>\n")
			for i, c := range r {
				b.WriteString("<tr><th>" + html.EscapeString(t.Headers[i]) + "</th><td>" + html.EscapeString(c) + "</td></tr>\n")
			}
			b.WriteString("</table>\n<br>\n")
		}
		b.WriteString("</body>\n</html>\n")
	case XML:
		b.WriteString(xml.Header + "<ping_results>\n")
		names := make([]string, len(t.Headers))
		for i, h := range t.Headers {
			names[i] = xmlName(h)
		}
		for _, r := range t.Rows {
			b.WriteString("  <item>\n")
			for i, c := range r {
				b.WriteString("    <" + names[i] + ">")
				xml.EscapeText(&b, []byte(c))
				b.WriteString("</" + names[i] + ">\n")
			}
			b.WriteString("  </item>\n")
		}
		b.WriteString("</ping_results>\n")
	default: // Text
		width := 0
		for _, h := range t.Headers {
			width = max(width, utf8.RuneCountInString(h))
		}
		rule := strings.Repeat("=", 50) + "\n"
		for _, r := range t.Rows {
			b.WriteString(rule)
			for i, c := range r {
				fmt.Fprintf(&b, "%-*s : %s\n", width, t.Headers[i], c)
			}
			b.WriteString(rule + "\n")
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func htmlHead(b *strings.Builder, title string) {
	t := html.EscapeString(title)
	b.WriteString("<!DOCTYPE html>\n<html>\n<head>\n<meta charset=\"utf-8\">\n<title>" + t + "</title>\n" +
		"<style>body{font-family:sans-serif}table{border-collapse:collapse}" +
		"th,td{border:1px solid #999;padding:2px 6px;text-align:left}th{background:#e0e0e0}</style>\n" +
		"</head>\n<body>\n<h3>" + t + "</h3>\n")
}

// xmlName turns a column title into an element name: "% Failed" becomes
// "percent_failed".
func xmlName(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.ReplaceAll(title, "%", "percent")) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}
