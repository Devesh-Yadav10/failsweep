package main

import (
	"fmt"
	"io"
	"strings"
)

// Only fixed command names and flags go into the scripts. Never read project
// settings or start a sweep when a shell asks for completions.
func completion(args []string, out io.Writer) (int, error) {
	if len(args) != 1 {
		return 0, fmt.Errorf("usage: failsweep completion bash|zsh|fish")
	}
	const commands = "init run replay accept show version help completion"
	const flags = "allow-host budget config db dry-run env fail-on faults hangs json markdown max no-color only patience port test test-timeout help version"
	words := commands
	for _, name := range strings.Fields(flags) {
		words += " -" + name + " --" + name
	}
	switch args[0] {
	case "bash":
		fmt.Fprintf(out, "complete -W '%s' failsweep\n", words)
	case "zsh":
		fmt.Fprintf(out, "_failsweep() { compadd -- %s }\ncompdef _failsweep failsweep\n", words)
	case "fish":
		fmt.Fprintf(out, "complete -c failsweep -f -a '%s'\n", commands)
		for _, name := range strings.Fields(flags) {
			fmt.Fprintf(out, "complete -c failsweep -o %s -l %s\n", name, name)
		}
	default:
		return 0, fmt.Errorf("unknown shell %q: choose bash, zsh or fish", args[0])
	}
	return exitClean, nil
}
