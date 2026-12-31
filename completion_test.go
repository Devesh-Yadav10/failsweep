package main

import (
	"bytes"
	"io"
	"regexp"
	"strings"
	"testing"
)

func TestCompletion(t *testing.T) {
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
		for _, flag := range flags {
			prefix := "--"
			if shell == "fish" {
				prefix = "-l "
			}
			if !strings.Contains(out.String(), prefix+flag[1]) {
				t.Errorf("%s missing %s", shell, flag[1])
			}
		}
		for _, cmd := range []string{"init", "replay", "accept", "show", "version", "completion"} {
			if !strings.Contains(out.String(), cmd) {
				t.Errorf("%s missing %s", shell, cmd)
			}
		}
	}
	for _, args := range [][]string{{"completion"}, {"completion", "unknown"}, {"completion", "bash", "fish"}} {
		if run(args, io.Discard, io.Discard) != exitTrouble {
			t.Errorf("accepted %v", args)
		}
	}
}
