// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/pflag"
)

// completionShells are the shells --completion can write a script for.
var completionShells = []string{"bash", "zsh", "fish"}

// What a flag's value is, which decides how the shell completes it.
const (
	argNone  = iota // a boolean: no value
	argFile         // a file name
	argShell        // one of completionShells
	argOther        // a number or text: nothing to offer
)

type completionFlag struct {
	name, short, help string
	arg               int
}

// completionFlags lists the visible flags of fs in the order of --help.
func completionFlags(fs *pflag.FlagSet) []completionFlag {
	var out []completionFlag
	fs.VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}
		value, help := pflag.UnquoteUsage(f)
		c := completionFlag{name: f.Name, short: f.Shorthand, help: help, arg: argOther}
		switch {
		case f.Value.Type() == "bool":
			c.arg = argNone
		case f.Name == "completion":
			c.arg = argShell
		case value == "FILE" || strings.HasSuffix(f.Name, "-file"):
			c.arg = argFile
		}
		out = append(out, c)
	})
	return out
}

// writeCompletion writes the completion script of shell for the flags of fs.
// The script is made from the flags themselves, so it always matches the
// program it came from.
func writeCompletion(w io.Writer, shell, app string, fs *pflag.FlagSet) error {
	flags := completionFlags(fs)
	switch shell {
	case "bash":
		bashCompletion(w, app, flags)
	case "zsh":
		zshCompletion(w, app, flags)
	case "fish":
		fishCompletion(w, app, flags)
	default:
		return fmt.Errorf("no completion for shell %q; use %s", shell, strings.Join(completionShells, ", "))
	}
	return nil
}

func bashCompletion(w io.Writer, app string, flags []completionFlag) {
	var all, files, others []string
	for _, f := range flags {
		names := []string{"--" + f.name}
		if f.short != "" {
			names = append(names, "-"+f.short)
		}
		all = append(all, names...)
		switch f.arg {
		case argFile:
			files = append(files, names...)
		case argOther:
			others = append(others, names...)
		}
	}
	fmt.Fprintf(w, `# bash completion for %[1]s
# Written by "%[1]s --completion bash".

_%[1]s() {
    local cur prev
    cur=${COMP_WORDS[COMP_CWORD]}
    prev=${COMP_WORDS[COMP_CWORD-1]}
    # --option=value arrives as three words: --option, = and value.
    if [[ $cur == "=" ]]; then
        cur=
    elif [[ $prev == "=" && COMP_CWORD -ge 2 ]]; then
        prev=${COMP_WORDS[COMP_CWORD-2]}
    fi
    case $prev in
        %[2]s)
            compopt -o filenames
            COMPREPLY=($(compgen -f -- "$cur"))
            return
            ;;
        --completion)
            COMPREPLY=($(compgen -W '%[3]s' -- "$cur"))
            return
            ;;
        %[4]s)
            return
            ;;
    esac
    if [[ $cur == -* ]]; then
        COMPREPLY=($(compgen -W '%[5]s' -- "$cur"))
    else
        COMPREPLY=($(compgen -A hostname -- "$cur"))
    fi
}

complete -F _%[1]s %[1]s
`, app, strings.Join(files, "|"), strings.Join(completionShells, " "),
		strings.Join(others, "|"), strings.Join(all, " "))
}

func zshCompletion(w io.Writer, app string, flags []completionFlag) {
	// Inside a single-quoted _arguments spec.
	quote := strings.NewReplacer(`\`, `\\`, `'`, `'\''`, `[`, `\[`, `]`, `\]`, `:`, `\:`).Replace
	fmt.Fprintf(w, "#compdef %[1]s\n# zsh completion for %[1]s\n# Written by \"%[1]s --completion zsh\".\n\n_arguments -s \\\n", app)
	for _, f := range flags {
		spec := "'--" + f.name
		if f.short != "" {
			spec = fmt.Sprintf("'(-%[1]s --%[2]s)'{-%[1]s,--%[2]s}'", f.short, f.name)
		}
		spec += "[" + quote(f.help) + "]"
		switch f.arg {
		case argFile:
			spec += ":file:_files"
		case argShell:
			spec += ":shell:(" + strings.Join(completionShells, " ") + ")"
		case argOther:
			spec += ":value:"
		}
		fmt.Fprintf(w, "  %s' \\\n", spec)
	}
	fmt.Fprint(w, "  '*:host:_hosts'\n")
}

func fishCompletion(w io.Writer, app string, flags []completionFlag) {
	quote := strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace
	fmt.Fprintf(w, "# fish completion for %[1]s\n# Written by \"%[1]s --completion fish\".\n\n", app)
	// Hosts, not files, unless an option asks for a file.
	fmt.Fprintf(w, "complete -c %s -f -a '(__fish_print_hostnames)'\n", app)
	for _, f := range flags {
		line := fmt.Sprintf("complete -c %s -l %s", app, f.name)
		if f.short != "" {
			line += " -s " + f.short
		}
		switch f.arg {
		case argFile:
			line += " -r -F"
		case argShell:
			line += " -x -a '" + strings.Join(completionShells, " ") + "'"
		case argOther:
			line += " -x"
		}
		fmt.Fprintf(w, "%s -d '%s'\n", line, quote(f.help))
	}
}
