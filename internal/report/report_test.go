package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/OMD-123/failsweep/internal/pgproxy"
	"github.com/OMD-123/failsweep/internal/sweep"
)

func finding(v sweep.Verdict, f pgproxy.Fault, site string) sweep.Finding {
	x := sweep.Finding{ID: sweep.ID(v, site), Verdict: v, Test: "TestPay", Why: "2 rows instead of 1"}
	x.Step.Fault, x.Step.Site = f, site
	return x
}

func sample() *sweep.Report {
	loss := finding(sweep.SilentLoss, pgproxy.Error, "insert into audit values (?)")
	loss.Also = []pgproxy.Fault{pgproxy.Drop}
	ok := finding(sweep.IgnoredError, pgproxy.Error, "select ?")
	ok.Accepted = "a visitor counter"
	return &sweep.Report{Tests: 2, Seconds: 75, Findings: []sweep.Finding{
		finding(sweep.DuplicateWrite, pgproxy.LostReply, "commit after insert into a|b values (`?`)\n<b>"), loss, ok,
	}, Tries: make([]sweep.Try, 9)}
}

func has(t *testing.T, got string, words ...string) {
	t.Helper()
	for _, w := range words {
		if !strings.Contains(got, w) {
			t.Errorf("%q is missing in:\n%s", w, got)
		}
	}
}

func TestText(t *testing.T) {
	var out bytes.Buffer
	(&Text{Out: &out}).Summary(sample())
	got := out.String()
	r := sample()
	has(t, got, "1. DUPLICATE WRITE", "2. SILENT LOSS", "also when the connection closed",
		"2 findings", "1 accepted", "9 failures tried in 1m15s", "failsweep accept "+r.Findings[0].ID)
	if strings.Contains(got, "3. ") || strings.Contains(got, "\x1b") {
		t.Errorf("accepted findings and colours do not belong here:\n%s", got)
	}
}

func TestMarkdown(t *testing.T) {
	var out bytes.Buffer
	Markdown(&out, sample())
	got := out.String()
	has(t, got, "## failsweep", "| silent loss |", "| error, drop |", "a\\|b values ('?') <b>`")
	rows := 0
	for _, line := range strings.Split(got, "\n") {
		if strings.HasPrefix(line, "| ") {
			rows++
			if n := strings.Count(strings.ReplaceAll(line, "\\|", ""), "|"); n != 6 {
				t.Errorf("%d bars, want 6: %s", n, line)
			}
		}
	}
	if rows != 3 {
		t.Errorf("%d rows, want a head and 2 findings:\n%s", rows, got)
	}
}

func TestNothingFound(t *testing.T) {
	var text, md bytes.Buffer
	r := &sweep.Report{Tests: 1}
	(&Text{Out: &text}).Summary(r)
	Markdown(&md, r)
	has(t, text.String(), "No findings")
	has(t, md.String(), "No findings")
	if strings.Contains(text.String()+md.String(), "accept") || strings.Contains(md.String(), "| Finding") {
		t.Errorf("got:\n%s\n%s", text.String(), md.String())
	}
}

func TestEveryVerdictHasAdvice(t *testing.T) {
	for _, v := range []sweep.Verdict{sweep.DuplicateWrite, sweep.SilentLoss, sweep.Crash, sweep.Stuck, sweep.IgnoredError, sweep.HiddenError} {
		if a := advices[v]; a.title == "" || a.means == "" || a.fix == "" {
			t.Errorf("%s has no advice", v)
		}
	}
}

func TestSmall(t *testing.T) {
	for d, want := range map[time.Duration]string{75 * time.Second: "1m15s", 300 * time.Millisecond: "300ms"} {
		if got := human(d); got != want {
			t.Errorf("human(%v) = %q, want %q", d, got, want)
		}
	}
	if got := plural(1, "test") + ", " + plural(2, "test"); got != "1 test, 2 tests" {
		t.Error(got)
	}
	if got := lastLines("a\nb\nc\n", 2); strings.Contains(got, "a") || !strings.Contains(got, "c") {
		t.Errorf("got %q", got)
	}
}
