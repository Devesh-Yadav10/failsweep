// Package sweep runs a program's own tests again and again, each time with one
// database call failing, and judges what the program did.
package sweep

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/OMD-123/failsweep/internal/pgproxy"
)

// Finding is a failure that the program did not deal with well.
type Finding struct {
	ID       string          `json:"id"`
	Verdict  Verdict         `json:"verdict"`
	Test     string          `json:"test,omitempty"`
	Step     Step            `json:"step"`
	Also     []pgproxy.Fault `json:"also,omitempty"` // other failures with the same effect
	Why      string          `json:"why"`
	Accepted string          `json:"accepted,omitempty"` // why the team accepts it
	Calls    []pgproxy.Call  `json:"calls,omitempty"`    // around the failure
	Output   string          `json:"output,omitempty"`
}

// Try is one failure that was tried.
type Try struct {
	Test    string        `json:"test,omitempty"`
	Fault   pgproxy.Fault `json:"fault"`
	Site    string        `json:"site"`
	Verdict Verdict       `json:"verdict"`
	Why     string        `json:"why"`
	Seconds float64       `json:"seconds"`
}

// Skip is a test that could not be used.
type Skip struct {
	Test   string `json:"test,omitempty"`
	Why    string `json:"why"`
	Output string `json:"output,omitempty"`
}

// Report is everything that one sweep found.
type Report struct {
	Format   int       `json:"format"`
	Tool     string    `json:"tool"`
	Started  time.Time `json:"started"`
	Seconds  float64   `json:"seconds"`
	Command  []string  `json:"command"`
	Tests    int       `json:"tests"`    // tests that were used
	Calls    int       `json:"calls"`    // database calls seen in them
	Unsteady int       `json:"unsteady"` // calls left out because they differ from run to run
	Left     int       `json:"left"`     // failures that were planned and not tried
	Stopped  string    `json:"stopped,omitempty"`
	Findings []Finding `json:"findings"`
	Skipped  []Skip    `json:"skipped,omitempty"`
	Notes    []string  `json:"notes,omitempty"`
	Tries    []Try     `json:"tries"`
}

// Count says how often each verdict came up.
func (r *Report) Count() map[Verdict]int {
	n := map[Verdict]int{}
	for _, t := range r.Tries {
		n[t.Verdict]++
	}
	return n
}

// Log hears what happens during a sweep.
type Log interface {
	Test(test string, took time.Duration, calls int, steps []Step)
	Skipped(s Skip)
	Trying(i, n int, s Step)
	Found(f Finding)
}

// Sweep is the work to do.
type Sweep struct {
	Command  []string // "{test}" stands for the name of the test
	Dir      string
	Env      []string
	Tests    []string // empty: the command is run as it is
	Proxy    *pgproxy.Proxy
	Planner  *Planner
	Budget   time.Duration     // stop after this long; 0 means no limit
	Max      int               // stop after this many failures; 0 means no limit
	Patience float64           // a run may take this many times its normal time
	Longest  time.Duration     // limit for a normal run
	DryRun   bool              // plan only
	Accepted map[string]string // finding id to reason
	Log      Log
}

// ErrNoCalls means that no test used the proxy.
var ErrNoCalls = errors.New("no database calls went through failsweep")

// extra is added to every limit, because short tests vary a lot. A call that
// hangs gets longer: many programs give up only after 30 seconds.
const (
	extra     = 15 * time.Second
	extraHang = 40 * time.Second
)

func (s *Sweep) limit(n normal, f pgproxy.Fault) time.Duration {
	d := time.Duration(float64(n.took)*s.Patience) + extra
	if f == pgproxy.Hang {
		d = max(d, n.took+extraHang)
	}
	return d
}

// Run does the work. When ctx ends it returns what it has so far.
func (s *Sweep) Run(ctx context.Context) (*Report, error) {
	r := &Report{Format: 1, Started: time.Now().UTC().Truncate(time.Second), Command: s.Command,
		Findings: []Finding{}, Tries: []Try{}}
	begin := time.Now()
	defer func() { r.Seconds = time.Since(begin).Seconds() }()
	work := ctx
	if s.Budget > 0 && !s.DryRun {
		var cancel context.CancelFunc
		work, cancel = context.WithTimeout(ctx, s.Budget)
		defer cancel()
	}
	tests := s.Tests
	if len(tests) == 0 {
		tests = []string{""}
	}
	stopped := func() bool {
		switch {
		case ctx.Err() != nil:
			r.Stopped = "interrupted"
		case work.Err() != nil:
			r.Stopped = fmt.Sprintf("the time budget of %s is used up", s.Budget)
		case s.Max > 0 && len(r.Tries) >= s.Max:
			r.Stopped = fmt.Sprintf("the limit of %d failures is reached", s.Max)
		}
		return r.Stopped != ""
	}
	for i, test := range tests {
		if stopped() {
			r.Notes = append(r.Notes, fmt.Sprintf("%d of %d tests were not started", len(tests)-i, len(tests)))
			break
		}
		if err := s.one(work, r, test, stopped); err != nil {
			return r, err
		}
	}
	if r.Tests == 0 && r.Stopped == "" {
		for _, k := range r.Skipped {
			if k.Why != ErrNoCalls.Error() {
				return r, errors.New("no test could be used, because none passes without a failure")
			}
		}
		return r, ErrNoCalls
	}
	return r, nil
}

// one sweeps one test.
func (s *Sweep) one(ctx context.Context, r *Report, test string, stopped func() bool) error {
	// Two good runs in a row show what is normal. One bad run is forgiven.
	var good []Outcome
	bad := 0
	for len(good) < 2 {
		o, err := s.Once(ctx, test, nil, s.Longest)
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			stopped()
			return nil
		}
		if o.Passed {
			good = append(good, o)
			if len(o.Rec.Calls) == 0 {
				s.skip(r, Skip{Test: test, Why: ErrNoCalls.Error()})
				r.note(o.Rec.Problems...)
				return nil
			}
			continue
		}
		good = nil
		if bad++; bad == 2 {
			why := "it fails without any failure from failsweep"
			if o.TimedOut {
				why = fmt.Sprintf("a normal run takes more than %s", s.Longest)
			}
			s.skip(r, Skip{Test: test, Why: why, Output: o.Output.Tail(2000)})
			r.note(o.Rec.Problems...)
			return nil
		}
	}
	a, b := good[0], good[1]
	n := newNormal(a, b)
	steps, unsteady := s.Planner.Plan(a.Rec.Calls, b.Rec.Calls)
	r.Tests++
	r.Calls += len(b.Rec.Calls)
	r.Unsteady += unsteady
	r.note(b.Rec.Problems...)
	s.Log.Test(test, n.took, len(b.Rec.Calls), steps)
	if s.DryRun {
		r.Left += len(steps)
		return nil
	}
	for i, t := range steps {
		if stopped() {
			r.Left += len(steps) - i
			return nil
		}
		s.Log.Trying(i+1, len(steps), t)
		v, why, o, err := s.try(ctx, n, test, t)
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			stopped()
			r.Left += len(steps) - i
			return nil
		}
		r.Tries = append(r.Tries, Try{test, t.Fault, t.Site, v, why, o.Took.Seconds()})
		if v.IsFinding() {
			id := ID(v, t.Site)
			if r.known(id, t.Fault) {
				continue
			}
			f := Finding{ID: id, Verdict: v, Test: test, Step: t, Why: why, Accepted: s.Accepted[id],
				Calls: around(o.Rec.Calls), Output: o.Output.Tail(8000)}
			r.Findings = append(r.Findings, f)
			s.Log.Found(f)
		}
	}
	if len(steps) == 0 || stopped() {
		return nil
	}
	o, err := s.Once(ctx, test, nil, s.Longest)
	if err == nil && ctx.Err() == nil && !o.Passed {
		r.note(fmt.Sprintf("%s no longer passes without a failure. Something that a failure left behind in the database may be in its way, so check its findings with extra care.", Label(test)))
	}
	return err
}

// try makes one call fail. A finding counts only if it happens twice in a row.
func (s *Sweep) try(ctx context.Context, n normal, test string, t Step) (Verdict, string, Outcome, error) {
	limit := s.limit(n, t.Fault)
	o, err := s.Once(ctx, test, &t.Target, limit)
	if err != nil {
		return "", "", o, err
	}
	v, why := judge(n, o, t)
	if !v.IsFinding() || ctx.Err() != nil {
		return v, why, o, nil
	}
	again, err := s.Once(ctx, test, &t.Target, limit*3/2)
	if err != nil {
		return "", "", o, err
	}
	v2, why2 := judge(n, again, t)
	if v2 != v {
		return NotRepeated, fmt.Sprintf("first %s, then %s", v, v2), again, nil
	}
	return v, why2, again, nil
}

// Once runs the command for one test. An error means that it cannot start.
func (s *Sweep) Once(ctx context.Context, test string, t *pgproxy.Target, limit time.Duration) (Outcome, error) {
	s.Proxy.Reset(t)
	args := make([]string, len(s.Command))
	for i, a := range s.Command {
		args[i] = strings.ReplaceAll(a, "{test}", test)
	}
	timed, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(timed, args[0], args[1:]...)
	cmd.Dir, cmd.Env = s.Dir, s.Env
	out := &Output{}
	cmd.Stdout, cmd.Stderr = out, out
	ownGroup(cmd)
	killed := false
	cmd.Cancel = func() error { killed = true; return stopAll(cmd) }
	cmd.WaitDelay = 3 * time.Second
	start := time.Now()
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return Outcome{Output: out}, nil
		}
		return Outcome{}, fmt.Errorf("cannot run the test command: %w", err)
	}
	cmd.Wait() // the exit code says enough
	o := Outcome{Took: time.Since(start), Output: out, TimedOut: killed && ctx.Err() == nil}
	o.Passed = !killed && cmd.ProcessState.ExitCode() == 0
	out.search()
	o.Rec = s.Proxy.Recording()
	return o, nil
}

// known adds a failure to a finding that is already there.
func (r *Report) known(id string, f pgproxy.Fault) bool {
	for i := range r.Findings {
		if r.Findings[i].ID == id {
			r.Findings[i].Also = append(r.Findings[i].Also, f)
			return true
		}
	}
	return false
}

func (s *Sweep) skip(r *Report, k Skip) {
	r.Skipped = append(r.Skipped, k)
	s.Log.Skipped(k)
}

func (r *Report) note(notes ...string) {
	for _, n := range notes {
		known := false
		for _, old := range r.Notes {
			known = known || old == n
		}
		if !known {
			r.Notes = append(r.Notes, n)
		}
	}
}

// around cuts the recording down to what happened near the failure.
func around(calls []pgproxy.Call) []pgproxy.Call {
	for i, c := range calls {
		if c.Injected != pgproxy.None {
			return calls[max(0, i-4):min(len(calls), i+12)]
		}
	}
	return nil
}

// Label names a test for people.
func Label(test string) string {
	if test == "" {
		return "The test command"
	}
	return test
}

// Replayed is the result of running a finding again.
type Replayed struct {
	Finding Finding
	Same    bool // the same thing happened
}

// Replay runs one finding again.
func (s *Sweep) Replay(ctx context.Context, f Finding) (Replayed, error) {
	var good [2]Outcome
	for i := range good {
		o, err := s.Once(ctx, f.Test, nil, s.Longest)
		if err != nil {
			return Replayed{}, err
		}
		if ctx.Err() != nil {
			return Replayed{}, ctx.Err()
		}
		if !o.Passed {
			return Replayed{}, fmt.Errorf("%s does not pass now, even without a failure:\n%s", Label(f.Test), o.Output.Tail(2000))
		}
		good[i] = o
	}
	n := newNormal(good[0], good[1])
	o, err := s.Once(ctx, f.Test, &f.Step.Target, s.limit(n, f.Step.Fault)*3/2)
	if err != nil {
		return Replayed{}, err
	}
	if ctx.Err() != nil {
		return Replayed{}, ctx.Err()
	}
	was := f.Verdict
	v, why := judge(n, o, f.Step)
	if v == was {
		f.Why = why
	}
	f.Calls, f.Output = around(o.Rec.Calls), o.Output.Tail(20000)
	r := Replayed{Finding: f, Same: v == was}
	if !r.Same {
		r.Finding.Why = fmt.Sprintf("now %s: %s", v, why)
	}
	return r, nil
}
