package main

import (
	"bytes"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestCompletion(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("failsweep.json", []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	var help bytes.Buffer
	run([]string{"--help"}, io.Discard, &help)
	flags := regexp.MustCompile(`(?m)^  -([a-z-]+)`).FindAllStringSubmatch(help.String(), -1)
	if len(flags) == 0 {
		t.Fatal("no flags in help")
	}
	for _, shell := range []string{"bash", "zsh", "fish"} {
		var out bytes.Buffer
		if run([]string{"completion", shell}, &out, io.Discard) != exitClean {
			t.Fatal(shell)
		}
		script := " " + strings.Join(strings.Fields(strings.ReplaceAll(out.String(), "'", " ")), " ") + " "
		check := func(word string) {
			t.Helper()
			if !strings.Contains(script, " "+word+" ") {
				t.Errorf("%s missing %s", shell, word)
			}
		}
		short, long := "-", "--"
		if shell == "fish" {
			short, long = "-o ", "-l "
			check("-s h")
		} else {
			check("-h")
		}
		names := []string{"reason", "help", "version"}
		for _, flag := range flags {
			names = append(names, flag[1])
		}
		for _, name := range names {
			check(short + name)
			check(long + name)
		}
		for _, cmd := range []string{"init", "run", "replay", "accept", "show", "version", "help", "completion"} {
			check(cmd)
		}
	}
	for _, args := range [][]string{{"completion"}, {"completion", "unknown"}, {"completion", "bash", "fish"}} {
		if run(args, io.Discard, io.Discard) != exitTrouble {
			t.Errorf("accepted %v", args)
		}
	}
}
