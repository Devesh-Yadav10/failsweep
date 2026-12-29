// Package fakepg is a small stand-in for Postgres, so that the tests of this
// project run without a database. It understands just enough of the protocol to
// save rows, undo them and fail.
package fakepg

import (
	"bufio"
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/OMD-123/failsweep/internal/pgwire"
	"github.com/OMD-123/failsweep/internal/sqltext"
)

// T is the part of testing.TB that this package needs.
type T interface {
	Helper()
	Fatal(...any)
	Cleanup(func())
}

// Server answers like Postgres does.
type Server struct {
	ln  net.Listener
	mu  sync.Mutex
	ran []string // what was saved, in order
}

// Start runs a server until the test ends.
func Start(t T) *Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &Server{ln: ln}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f
}

// Addr is where the server listens.
func (f *Server) Addr() string { return f.ln.Addr().String() }

// Saved lists the writes that were saved.
func (f *Server) Saved() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.ran, ",")
}

// connection is one client of the server.
type connection struct {
	f      *Server
	c      net.Conn
	status byte     // I: idle, T: in a transaction, E: in a failed one
	work   []string // not saved yet
}

func (s *connection) send(typ byte, body string) { s.c.Write(pgwire.Frame(typ, []byte(body))) }

func (s *connection) fail(code string) {
	s.c.Write(pgwire.Frame('E', pgwire.ErrorBody("ERROR", code, "no")))
	if s.status == 'T' {
		s.status = 'E'
	}
	s.work = nil
}

// run does one statement and says whether it worked. A statement that contains
// "broken" fails.
func (s *connection) run(st sqltext.Statement) bool {
	switch {
	case strings.Contains(st.Shape, "failsweep_no_such"):
		s.fail("42883")
		return false
	case strings.Contains(st.Shape, "broken"):
		s.fail("42P01")
		return false
	case s.status == 'E' && st.Kind != sqltext.Commit && st.Kind != sqltext.Rollback:
		s.fail("25P02")
		return false
	}
	tag := "SELECT 1"
	switch st.Kind {
	case sqltext.Begin:
		s.status, tag = 'T', "BEGIN"
	case sqltext.Commit:
		tag = "COMMIT"
		if s.status == 'E' {
			tag = "ROLLBACK"
		}
		s.status = 'I'
	case sqltext.Rollback:
		s.status, tag, s.work = 'I', "ROLLBACK", nil
	case sqltext.Write:
		tag = "INSERT 0 1"
		s.work = append(s.work, st.Shape)
	}
	s.send('C', tag+"\x00")
	return true
}

func (s *connection) sync() {
	if s.status == 'I' {
		s.f.mu.Lock()
		s.f.ran = append(s.f.ran, s.work...)
		s.f.mu.Unlock()
		s.work = nil
	}
	s.send('Z', string(s.status))
}

func (f *Server) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	if code, _, err := pgwire.ReadStartup(r); err != nil || code == pgwire.CodeCancel {
		return
	}
	s := &connection{f: f, c: c, status: 'I'}
	s.send('R', "\x00\x00\x00\x00")
	s.send('K', "\x00\x00\x00\x07secret")
	s.sync()
	statements, portals := map[string]string{}, map[string]string{}
	skip := false // after an error, up to the next Sync
	for {
		typ, size, err := pgwire.ReadHead(r)
		if err != nil {
			return
		}
		body, err := pgwire.ReadBody(r, size)
		if err != nil {
			return
		}
		if skip && typ != 'S' {
			continue
		}
		name, rest, _ := pgwire.Text(body)
		switch typ {
		case 'P':
			statements[name], _, _ = pgwire.Text(rest)
			s.send('1', "")
		case 'B':
			st, _, _ := pgwire.Text(rest)
			portals[name] = statements[st]
			s.send('2', "")
		case 'E':
			if strings.Contains(name, "no_such") {
				s.fail("34000")
				skip = true
				continue
			}
			sts := sqltext.Parse(portals[name])
			if len(sts) == 0 {
				s.send('I', "")
				continue
			}
			skip = !s.run(sts[0])
		case 'S':
			skip = false
			s.sync()
		case 'Q':
			for _, st := range sqltext.Parse(name) {
				if !s.run(st) {
					break
				}
			}
			s.sync()
		}
	}
}

// Client is a bare connection that shows exactly which answers arrive.
type Client struct {
	Conn net.Conn
	r    *bufio.Reader
}

// Dial logs in.
func Dial(addr string) (*Client, error) {
	c, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, err
	}
	c.SetDeadline(time.Now().Add(10 * time.Second))
	cl := &Client{c, bufio.NewReader(c)}
	// Ask for encryption first, as most drivers do.
	c.Write([]byte{0, 0, 0, 8, 4, 210, 22, 47})
	if b, err := cl.r.ReadByte(); err != nil || b != 'N' {
		c.Close()
		return nil, net.ErrClosed
	}
	start := []byte("\x00\x00\x00\x00\x00\x03\x00\x00user\x00me\x00\x00")
	binary.BigEndian.PutUint32(start, uint32(len(start)))
	c.Write(start)
	if cl.Read() != "R K Z" {
		c.Close()
		return nil, net.ErrClosed
	}
	return cl, nil
}

// Connect logs in, or ends the test.
func Connect(t T, addr string) *Client {
	t.Helper()
	c, err := Dial(addr)
	if err != nil {
		t.Fatal("cannot log in: ", err)
	}
	t.Cleanup(func() { c.Conn.Close() })
	return c
}

// Send sends one message.
func (c *Client) Send(typ byte, body string) { c.Conn.Write(pgwire.Frame(typ, []byte(body))) }

// Query sends text and reads the answers.
func (c *Client) Query(sql string) string {
	c.Send('Q', sql+"\x00")
	return c.Read()
}

// Execute sends a prepared statement, without the Sync that ends it.
func (c *Client) Execute(sql string) {
	c.Send('P', "\x00"+sql+"\x00\x00\x00")
	c.Send('B', "\x00\x00\x00\x00\x00\x00\x00\x00")
	c.Send('E', "\x00\x00\x00\x00\x00")
}

// Read returns the types of the answers, up to the end of the batch or of the
// connection. An error comes with its code.
func (c *Client) Read() string {
	var got []string
	for {
		typ, size, err := pgwire.ReadHead(c.r)
		if err != nil {
			end := "closed"
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				end = "waiting"
			}
			return strings.Join(append(got, end), " ")
		}
		body, _ := pgwire.ReadBody(c.r, size)
		s := string(typ)
		if typ == 'E' {
			s += pgwire.ErrorCode(body)
		}
		if got = append(got, s); typ == 'Z' {
			return strings.Join(got, " ")
		}
	}
}
