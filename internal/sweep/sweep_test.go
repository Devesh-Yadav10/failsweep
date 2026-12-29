package sweep

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/OMD-123/failsweep/internal/fakepg"
	"github.com/OMD-123/failsweep/internal/pgproxy"
)

// The test program stands in for someone's test suite when SHOP is set.
func TestMain(m *testing.M) {
	if addr := os.Getenv("SHOP"); addr != "" {
		if err := shop(addr, os.Args[1]); err != nil {
			fmt.Println("FAIL:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func shop(addr, test string) error {
	try := func(sql string) error {
		c, err := fakepg.Dial(addr)
		if err != nil {
			return err
		}
		defer c.Conn.Close()
		if got := c.Query(sql); strings.Contains(got, "E57014") {
			return errors.New("canceling statement")
		} else if !strings.HasSuffix(got, "Z") || strings.Contains(got, "E") {
			return errors.New("database: " + got)
		}
		return nil
	}
	const charge = "insert into charges values (500)"
	switch test {
	case "good":
		return try(charge)
	case "retries":
		if try(charge) != nil {
			return try(charge)
		}
		return nil
	case "forgets":
		try("insert into audit values (1)")
		return nil
	case "hides":
		if try("select name from users") != nil {
			return errors.New("name already taken")
		}
		return nil
	case "slow":
		if err := try("insert into slow values (1)"); err != nil {
			time.Sleep(time.Minute)
		}
		return nil
	case "nothing":
		return nil
	}
	return errors.New("always fails")
}

type quiet struct{}

func (quiet) Test(string, time.Duration, int, []Step) {}
func (quiet) Skipped(Skip)                            {}
func (quiet) Trying(int, int, Step)                   {}
func (quiet) Found(Finding)                           {}

func newSweep(t *testing.T, tests ...string) *Sweep {
	t.Helper()
	f := fakepg.Start(t)
	p, err := pgproxy.Start("127.0.0.1:0", pgproxy.Address{Network: "tcp", Addr: f.Addr()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return &Sweep{Command: []string{os.Args[0], "{test}"}, Env: append(os.Environ(), "SHOP="+p.Addr()), Tests: tests,
		Proxy: p, Planner: &Planner{}, Patience: 4, Longest: time.Minute, Log: quiet{}}
}

func brief(r *Report) string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, fmt.Sprintf("%s %s %s", f.Test, f.Step.Fault, f.Verdict))
	}
	return strings.Join(out, ", ")
}

func TestSweep(t *testing.T) {
	s := newSweep(t, "nothing", "broken", "retries", "good", "forgets", "hides")
	id := ID(SilentLoss, "insert into audit values (?)")
	s.Accepted = map[string]string{id: "only a log"}
	r, err := s.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := "retries lost-reply duplicate-write, forgets error silent-loss, hides error hidden-error"
	if got := brief(r); got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	if r.Tests != 4 || len(r.Skipped) != 2 || r.Left != 0 || r.Stopped != "" || r.Seconds == 0 {
		t.Errorf("got %+v", r)
	}
	if also := r.Findings[1].Also; len(also) != 1 || also[0] != pgproxy.Drop {
		t.Errorf("the same problem must be listed once, got %+v", r.Findings[1])
	}
	for _, f := range r.Findings {
		if (f.Accepted != "") != (f.ID == id) || len(f.Calls) == 0 {
			t.Errorf("got %+v", f)
		}
	}
	if !strings.Contains(r.Skipped[1].Output, "always fails") {
		t.Errorf("got %+v", r.Skipped)
	}
}

func TestLimits(t *testing.T) {
	s := newSweep(t, "retries", "forgets")
	s.Max = 1
	if r, err := s.Run(context.Background()); err != nil || len(r.Tries) != 1 || r.Left == 0 || r.Stopped == "" || len(r.Notes) != 1 {
		t.Errorf("got %+v, %v", r, err)
	}
	s = newSweep(t, "retries")
	s.DryRun = true
	if r, err := s.Run(context.Background()); err != nil || len(r.Tries) != 0 || r.Left != 3 {
		t.Errorf("got %+v, %v", r, err)
	}
	s = newSweep(t, "nothing")
	if _, err := s.Run(context.Background()); !errors.Is(err, ErrNoCalls) {
		t.Errorf("got %v", err)
	}
	s = newSweep(t, "broken")
	if _, err := s.Run(context.Background()); err == nil || errors.Is(err, ErrNoCalls) {
		t.Errorf("got %v", err)
	}
	s = newSweep(t, "good")
	s.Command = []string{"failsweep-no-such-program"}
	if _, err := s.Run(context.Background()); err == nil {
		t.Error("a missing program must be an error")
	}
}

// A test that is stopped must stop at once, and the sweep keeps what it has.
func TestStop(t *testing.T) {
	s := newSweep(t, "good", "slow")
	s.Planner.Faults = []pgproxy.Fault{pgproxy.Drop}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	start := time.Now()
	r, err := s.Run(ctx)
	if err != nil || r.Stopped != "interrupted" || len(r.Tries) != 1 || time.Since(start) > 20*time.Second {
		t.Errorf("after %s got %+v, %v", time.Since(start), r, err)
	}
	o, err := s.Once(context.Background(), "slow", &pgproxy.Target{Shape: "insert into slow values (?)", Nth: 1, Fault: pgproxy.Drop}, 2*time.Second)
	if err != nil || !o.TimedOut || o.Passed || o.Took > 15*time.Second {
		t.Errorf("got %+v, %v", o, err)
	}
}
