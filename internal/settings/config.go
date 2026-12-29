package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// FileName is the settings file of a project.
const FileName = "failsweep.json"

// Config is what the settings file holds. Every part is optional.
type Config struct {
	Command    []string          `json:"command,omitempty"`    // "{test}" stands for the name of the test
	Tests      []string          `json:"tests,omitempty"`      // the names, when they are fixed
	List       []string          `json:"list,omitempty"`       // a command that prints the names
	ListMatch  string            `json:"listMatch,omitempty"`  // which lines of it are names
	Database   string            `json:"database,omitempty"`   // an address, or "$NAME" for a variable
	Port       int               `json:"port,omitempty"`       // where to listen; 0 means any free port
	Env        map[string]string `json:"env,omitempty"`        // more variables for the tests
	AllowHosts []string          `json:"allowHosts,omitempty"` // test databases on other computers
	Ignore     []string          `json:"ignore,omitempty"`     // statements to leave alone
	Budget     string            `json:"budget,omitempty"`     // such as "20m"
	Accepted   []Accepted        `json:"accepted,omitempty"`   // findings that are fine as they are
}

// Accepted is a finding that the team decided to live with.
type Accepted struct {
	ID      string `json:"id"`
	Finding string `json:"finding,omitempty"`
	SQL     string `json:"sql,omitempty"`
	Reason  string `json:"reason"`
}

// Load reads the settings. A missing file is fine unless must is true.
func Load(path string, must bool) (Config, error) {
	var c Config
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && !must {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		line := 1 + bytes.Count(raw[:min(int(dec.InputOffset()), len(raw))], []byte("\n"))
		return c, fmt.Errorf("%s, near line %d: %w", path, line, err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return c, fmt.Errorf("%s: there is more text after the settings", path)
	}
	for _, a := range c.Accepted {
		if a.ID == "" || strings.TrimSpace(a.Reason) == "" {
			return c, fmt.Errorf("%s: every accepted finding needs an id and a reason", path)
		}
	}
	return c, nil
}

// Save writes the settings, or leaves the old file as it was.
func (c Config) Save(path string) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return err
	}
	return WriteFile(path, b.Bytes())
}

// WriteFile replaces a file in one step.
func WriteFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".failsweep-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err2 := tmp.Close(); err == nil {
		err = err2
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o644)
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Compile turns the ignore list into patterns.
func Compile(patterns []string) ([]*regexp.Regexp, error) {
	var out []*regexp.Regexp
	for _, p := range patterns {
		r, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("ignore: %w", err)
		}
		out = append(out, r)
	}
	return out, nil
}

// TimeBudget reads the budget from the settings.
func (c Config) TimeBudget(usual time.Duration) (time.Duration, error) {
	if c.Budget == "" {
		return usual, nil
	}
	d, err := time.ParseDuration(c.Budget)
	if err != nil {
		return 0, fmt.Errorf(`budget: %q is not a time such as "20m"`, c.Budget)
	}
	return d, nil
}

// Names picks the test names out of what the list command printed. When the
// pattern has a group called "name", only that part counts.
func Names(output, match string) ([]string, error) {
	r, err := regexp.Compile(match)
	if err != nil {
		return nil, fmt.Errorf("listMatch: %w", err)
	}
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		m := r.FindStringSubmatch(line)
		if line == "" || m == nil {
			continue
		}
		if i := r.SubexpIndex("name"); i > 0 {
			line = m[i]
		}
		if !seen[line] {
			seen[line] = true
			out = append(out, line)
		}
	}
	return out, nil
}
