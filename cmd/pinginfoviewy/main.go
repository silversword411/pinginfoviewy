// SPDX-License-Identifier: GPL-3.0-or-later

// Command pinginfoviewy pings many hosts at once and shows the results in
// a table, or saves them to a file when run with a save option.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"syscall"

	"github.com/spf13/pflag"

	"github.com/silversword411/pinginfoviewy/internal/config"
	"github.com/silversword411/pinginfoviewy/internal/export"
	"github.com/silversword411/pinginfoviewy/internal/gui"
	"github.com/silversword411/pinginfoviewy/internal/hosts"
	"github.com/silversword411/pinginfoviewy/internal/monitor"
	"github.com/silversword411/pinginfoviewy/internal/netinfo"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func init() {
	// Qt must run on the thread that started the program.
	runtime.LockOSThread()
}

func main() { os.Exit(run(os.Args)) }

// saveFlags maps each save option to its format, in help order.
var saveFlags = []struct {
	name   string
	format export.Format
	help   string
}{
	{"text", export.Text, "save as a text file, one block per host"},
	{"tab", export.Tab, "save as a tab-delimited file"},
	{"csv", export.CSV, "save as a comma-delimited file"},
	{"tabular", export.Tabular, "save as a text file with aligned columns"},
	{"html", export.HTML, "save as an HTML table, one row per host"},
	{"vhtml", export.VHTML, "save as HTML, one small table per host"},
	{"xml", export.XML, "save as an XML file"},
}

func run(args []string) int {
	general := pflag.NewFlagSet("general", pflag.ContinueOnError)
	loadFile := general.StringP("load-file", "f", "", "read the host list from `FILE` (- for standard input)")
	cfgArg := general.String("config", "", "use the configuration `FILE`, or the saved configuration of that name")
	help := general.BoolP("help", "h", false, "display this help and exit")
	screenshot := general.String("screenshot", "", "save a picture of the window to `FILE` and exit")
	general.MarkHidden("screenshot")
	completionFor := general.String("completion", "", "print the completion script of `SHELL` (bash, zsh or fish) and exit")
	showVersion := general.BoolP("version", "V", false, "output version information and exit")

	save := pflag.NewFlagSet("save", pflag.ContinueOnError)
	saveTo := map[string]*string{}
	for _, s := range saveFlags {
		saveTo[s.name] = save.String(s.name, "", s.help+" (`FILE`, - for standard output)")
	}
	count := save.IntP("count", "c", 1, "ping every host `N` times before saving")

	// Every setting gets a flag; only the ones given override the config.
	flagVals := config.Default()
	settings := pflag.NewFlagSet("settings", pflag.ContinueOnError)
	for _, f := range config.Fields(&flagVals) {
		if f.Flag == "" {
			continue
		}
		switch p := f.Value.Addr().Interface().(type) {
		case *bool:
			settings.BoolVar(p, f.Flag, *p, f.Help)
		case *int:
			settings.IntVar(p, f.Flag, *p, f.Help)
		case *string:
			settings.StringVar(p, f.Flag, *p, f.Help)
		}
	}

	all := pflag.NewFlagSet(config.AppName, pflag.ContinueOnError)
	all.SortFlags = false
	all.SetOutput(io.Discard)
	all.AddFlagSet(general)
	all.AddFlagSet(save)
	all.AddFlagSet(settings)
	if err := all.Parse(args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\nTry '%s --help' for more information.\n", config.AppName, err, config.AppName)
		return 2
	}
	if *help {
		general.SortFlags, save.SortFlags, settings.SortFlags = false, false, false
		fmt.Printf(`Usage: %[1]s [OPTION]... [HOST]...
Ping many hosts at once and show the results in a table.

Each HOST is a host name, an IP address, an IPv4 range
(192.168.0.10-192.168.0.20), a CIDR block (192.168.0.0/24) or, for a TCP
connection test instead of an ICMP ping, HOST:PORT or [IPv6]:PORT.

Without a save option the window opens. With one or more, the hosts are
pinged without opening a window, the results are saved and the program exits.

General options:
%[2]s
Save options:
%[3]s
Settings (each overrides the configuration file for this run; booleans
take --name or --name=false):
%[4]s
Examples:
  %[1]s 192.168.1.0/24
  %[1]s -f hosts.txt --desc-format --interval 2
  %[1]s --config office
  %[1]s --csv - --count 3 --ping-timeout 1000 example.com 1.1.1.1:443

Exit status is 0 on success, 1 on an error and 2 on invalid usage. A host
that does not answer is a result, not an error.
`, config.AppName, general.FlagUsages(), save.FlagUsages(), settings.FlagUsages())
		return 0
	}
	if *showVersion {
		fmt.Printf("%s %s\nLicense GPLv3+: GNU GPL version 3 or later <https://gnu.org/licenses/gpl.html>.\n"+
			"This is free software: you are free to change and redistribute it.\n"+
			"There is NO WARRANTY, to the extent permitted by law.\n", config.AppName, version)
		return 0
	}

	if *completionFor != "" {
		if err := writeCompletion(os.Stdout, *completionFor, config.AppName, all); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", config.AppName, err)
			return 2
		}
		return 0
	}

	cfgPath := config.Resolve(*cfgArg)
	if *cfgArg != "" {
		if _, err := os.Stat(cfgPath); err != nil && filepath.Ext(*cfgArg) == "" {
			// A mistyped name must not silently create a new configuration.
			fmt.Fprintf(os.Stderr, "%s: no saved configuration named %q\n", config.AppName, *cfgArg)
			return 1
		}
	}
	cfg, savedHosts, err := config.Load(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %s: %v\n", config.AppName, cfgPath, err)
		return 1
	}
	byFlag := map[string]config.Field{}
	for _, f := range config.Fields(&cfg) {
		byFlag[f.Flag] = f
	}
	fromFlags := reflect.ValueOf(&flagVals).Elem()
	headless := false
	var overrides []config.Override
	// Only flags given on the command line are visited.
	all.Visit(func(f *pflag.Flag) {
		if settings.Lookup(f.Name) != nil {
			field := byFlag[f.Name]
			original := field.String()
			field.Value.Set(fromFlags.FieldByName(field.Name))
			overrides = append(overrides, config.Override{Name: field.Name, Original: original, Value: field.String()})
		}
		if _, ok := saveTo[f.Name]; ok {
			headless = true
		}
	})
	// Asking for a TTL or the don't-fragment flag means using IP options.
	if f := byFlag["ip-options"]; (all.Changed("ttl") || all.Changed("dont-fragment")) && !all.Changed("ip-options") {
		if !cfg.UseIPOptions {
			overrides = append(overrides, config.Override{Name: f.Name, Original: f.String(), Value: "1"})
			cfg.UseIPOptions = true
		}
	}
	cfg.Sanitize()
	if all.Changed("profile") && cfg.QtProfile != "" && !config.ProfileExists(cfg.QtProfile) {
		fmt.Fprintf(os.Stderr, "%s: no ping profile named %q\n", config.AppName, cfg.QtProfile)
		return 1
	}

	// Host list: the file first, then the hosts named on the command line.
	var text strings.Builder
	if *loadFile != "" {
		var b []byte
		if *loadFile == "-" {
			b, err = io.ReadAll(os.Stdin)
		} else {
			b, err = os.ReadFile(*loadFile)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", config.AppName, err)
			return 1
		}
		text.WriteString(config.DecodeText(b))
		text.WriteString("\n")
	}
	for _, h := range all.Args() {
		text.WriteString(h + "\n")
	}

	if !headless {
		// The first launch offers loopback, this machine, its gateway and a public
		// address instead of an empty list. A list the user emptied has a
		// hosts file, and stays empty.
		if text.Len() == 0 && cfg.RememberHosts && cfg.QtProfile == "" && config.NoHostLists(cfgPath, savedHosts) {
			savedHosts = netinfo.DefaultHosts()
		}
		return gui.Run(gui.Options{Cfg: cfg, CfgPath: cfgPath, HostText: text.String(), SavedHosts: savedHosts, Overrides: overrides, Version: version, Args: args[:1], Screenshot: *screenshot})
	}

	if *loadFile == "" && len(all.Args()) == 0 {
		// No hosts named: use the ping profile, or the configuration's list.
		// A named file that turns out empty is an error below, not a reason
		// to ping something else.
		if cfg.QtProfile == "" {
			text.WriteString(savedHosts)
		} else if profile, err := config.ReadProfile(cfg.QtProfile); err == nil {
			text.WriteString(profile)
		} else {
			fmt.Fprintf(os.Stderr, "%s: %v; using the configuration's own list\n", config.AppName, err)
			text.WriteString(savedHosts)
		}
	}
	entries, errs := hosts.Parse(text.String(), hosts.Options{
		DescFormat: cfg.IPHostDescFormat, SkipFirst: cfg.CIDRSkipFirst, SkipLast: cfg.CIDRSkipLast,
	})
	for _, e := range errs {
		fmt.Fprintf(os.Stderr, "%s: %v\n", config.AppName, e)
	}
	if len(entries) == 0 {
		fmt.Fprintf(os.Stderr, "%s: no hosts to ping; name them or use --load-file\n", config.AppName)
		return 2
	}
	cfg.LowerPaneMode = config.PaneNone // no history needed
	m := monitor.New(cfg)
	m.SetEntries(entries)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	m.Run(ctx, max(*count, 1))
	stop()

	rows := m.Rows()
	col, desc := config.SplitSort(cfg.Sort)
	monitor.Sort(rows, col, desc)
	table := export.Table{Title: "Ping results", Headers: monitor.Titles(), NoHeader: !cfg.AddExportHeaderLine}
	for i := range rows {
		table.Rows = append(table.Rows, monitor.Cells(&rows[i], monitor.DisplayOf(&cfg)))
	}
	status := 0
	for _, s := range saveFlags {
		if path := *saveTo[s.name]; path != "" {
			if err := export.File(path, s.format, table); err != nil {
				fmt.Fprintf(os.Stderr, "%s: %v\n", config.AppName, err)
				status = 1
			}
		}
	}
	return status
}
