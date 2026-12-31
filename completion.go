package main

import (
	"flag"
	"fmt"
	"io"
)

// Only fixed command names and flags go into the scripts. Never read project
// settings or start a sweep when a shell asks for completions.
func completion(args []string, out io.Writer, f *flag.FlagSet) (int, error) {
	if len(args) != 1 {
		return 0, fmt.Errorf("usage: failsweep completion bash|zsh|fish")
	}
	const commands = "init run replay accept show version help completion"
	flags := []string{"help", "version", "reason"}
	f.VisitAll(func(option *flag.Flag) { flags = append(flags, option.Name) })
	words := commands + " -h"
	for _, name := range flags {
		words += " -" + name + " --" + name
	}
	switch args[0] {
	case "bash":
		fmt.Fprintf(out, "complete -W '%s' failsweep\n", words)
	case "zsh":
		fmt.Fprintf(out, "_failsweep() { compadd -- %s }\ncompdef _failsweep failsweep\n", words)
	case "fish":
		fmt.Fprintln(out, "complete -c failsweep -s h")
		fmt.Fprintf(out, "complete -c failsweep -f -a '%s'\n", commands)
		for _, name := range flags {
			fmt.Fprintf(out, "complete -c failsweep -o %s -l %s\n", name, name)
		}
	default:
		return 0, fmt.Errorf("unknown shell %q: choose bash, zsh or fish", args[0])
	}
	return exitClean, nil
}
