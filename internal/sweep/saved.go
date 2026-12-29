package sweep

import (
	"strconv"
	"strings"

	"github.com/OMD-123/failsweep/internal/pgproxy"
	"github.com/OMD-123/failsweep/internal/sqltext"
)

type write struct {
	shape string
	rows  int
}

type savepoint struct {
	name string
	at   int // how many writes came before it
}

// ledger follows one connection.
type ledger struct {
	explicit bool // between BEGIN and COMMIT
	batch    int
	failed   bool // this batch had an error, so Postgres undoes all of it
	writes   []write
	marks    []savepoint
}

// savedRows counts the rows that each kind of write really left behind.
// Work that was undone, or never committed, does not count.
func savedRows(calls []pgproxy.Call) map[string]int {
	saved := map[string]int{}
	conns := map[int]*ledger{}
	keep := func(l *ledger) {
		for _, w := range l.writes {
			saved[w.shape] += w.rows
		}
	}
	// Statements that are sent together succeed or fail together.
	endBatch := func(l *ledger) {
		if l.explicit {
			return
		}
		if !l.failed {
			keep(l)
		}
		l.writes, l.failed = nil, false
	}
	for _, c := range calls {
		l := conns[c.Conn]
		if l == nil {
			l = &ledger{batch: c.Batch}
			conns[c.Conn] = l
		}
		if l.batch != c.Batch {
			endBatch(l)
			l.batch = c.Batch
		}
		if c.ErrCode != "" {
			l.failed = true
			continue
		}
		if c.Tag == "" {
			continue // it never ran
		}
		switch c.Kind {
		case sqltext.Begin:
			l.explicit, l.marks = true, nil
		case sqltext.Commit:
			if c.Tag == "COMMIT" {
				keep(l)
			}
			*l = ledger{batch: c.Batch}
		case sqltext.Rollback:
			*l = ledger{batch: c.Batch}
		case sqltext.Savepoint:
			l.marks = append(l.marks, savepoint{c.Name, len(l.writes)})
		case sqltext.RollbackTo, sqltext.Release:
			for i := len(l.marks) - 1; i >= 0; i-- {
				if l.marks[i].name != c.Name {
					continue
				}
				if c.Kind == sqltext.RollbackTo {
					l.writes = l.writes[:l.marks[i].at]
					i++ // the savepoint itself stays
				}
				l.marks = l.marks[:i]
				break
			}
		case sqltext.Write:
			l.writes = append(l.writes, write{c.Shape, rowCount(c.Tag)})
		}
	}
	for _, l := range conns {
		endBatch(l)
	}
	return saved
}

// rowCount reads the number at the end of an answer such as "INSERT 0 3".
func rowCount(tag string) int {
	n, _ := strconv.Atoi(tag[strings.LastIndexByte(tag, ' ')+1:])
	return n
}
