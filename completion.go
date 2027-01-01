package main

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// Only fixed command names and registered flags enter these scripts.
func completion(args []string, out io.Writer, f *flag.FlagSet) (int, error) {
	if len(args) != 1 {
		return 0, fmt.Errorf("usage: failsweep completion bash|zsh|fish")
	}
	const commands = "init run replay accept show version help completion"
	const help = "-h -help --help"
	flags := func(names ...string) string {
		words := help
		for _, name := range names {
			words += " -" + name + " --" + name
		}
		return words
	}
	var names []string
	f.VisitAll(func(option *flag.Flag) { names = append(names, option.Name) })
	sweep := flags(names...)
	type group struct{ verb, words string }
	groups := []group{
		{"accept", flags("config", "reason")},
		{"show", flags("no-color")},
		{"replay", flags("config", "db", "port", "env", "allow-host", "patience", "test-timeout", "no-color")},
		{"init", help},
		{"completion", "bash zsh fish"},
	}
	root := commands + " -version --version " + sweep
	switch args[0] {
	case "bash", "zsh":
		bash := args[0] == "bash"
		fmt.Fprintln(out, "_failsweep() {")
		fmt.Fprintln(out, "  local first choices")
		if bash {
			fmt.Fprintln(out, "  if (( COMP_CWORD == 1 )); then first=root; else first=${COMP_WORDS[1]}; fi")
		} else {
			fmt.Fprintln(out, "  if (( CURRENT == 2 )); then first=root; else first=${words[2]}; fi")
		}
		fmt.Fprintln(out, "  case \"$first\" in")
		fmt.Fprintf(out, "    root) choices='%s' ;;\n", root)
		fmt.Fprintf(out, "    run|-*) choices='%s' ;;\n", sweep)
		for _, g := range groups {
			fmt.Fprintf(out, "    %s) choices='%s' ;;\n", g.verb, g.words)
		}
		fmt.Fprintln(out, "    *) return 1 ;;")
		fmt.Fprintln(out, "  esac")
		if bash {
			fmt.Fprintln(out, `  COMPREPLY=( $(compgen -W "$choices" -- "${COMP_WORDS[COMP_CWORD]}") )`)
			fmt.Fprintln(out, "}\ncomplete -F _failsweep failsweep")
		} else {
			fmt.Fprintln(out, "  compadd -- ${=choices}")
			fmt.Fprintln(out, "}\ncompdef _failsweep failsweep")
		}
	case "fish":
		fmt.Fprintln(out, "complete -c failsweep -f")
		fmt.Fprintf(out, "complete -c failsweep -n 'test (count (commandline -opc)) -eq 1' -a '%s'\n", commands)
		emit := func(condition, words string) {
			for _, word := range strings.Fields(words) {
				if word == "-h" {
					fmt.Fprintf(out, "complete -c failsweep -n '%s' -s h\n", condition)
				} else if name, ok := strings.CutPrefix(word, "--"); ok {
					fmt.Fprintf(out, "complete -c failsweep -n '%s' -o %s -l %s\n", condition, name, name)
				}
			}
		}
		emit("test (count (commandline -opc)) -eq 1", "--version")
		emit("test (count (commandline -opc)) -eq 1; or test (commandline -opc)[2] = run; or string match -q -- \"-*\" (commandline -opc)[2]", sweep)
		for _, g := range groups {
			condition := "test (count (commandline -opc)) -ge 2; and test (commandline -opc)[2] = " + g.verb
			if g.verb == "completion" {
				fmt.Fprintf(out, "complete -c failsweep -n '%s' -a '%s'\n", condition, g.words)
			} else {
				emit(condition, g.words)
			}
		}
	default:
		return 0, fmt.Errorf("unknown shell %q: choose bash, zsh or fish", args[0])
	}
	return exitClean, nil
}
