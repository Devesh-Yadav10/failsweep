// Package pgwire reads and writes the messages of the Postgres protocol.
package pgwire

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Codes that a client may send instead of a protocol version.
const (
	CodeSSL    = 80877103
	CodeGSS    = 80877104
	CodeCancel = 80877102
)

// maxStartup is the limit that Postgres itself uses.
const maxStartup = 10000

var errMessage = errors.New("not a valid Postgres message")

// Frame builds one protocol message.
func Frame(typ byte, body []byte) []byte {
	b := make([]byte, 5+len(body))
	b[0] = typ
	binary.BigEndian.PutUint32(b[1:], uint32(len(body)+4))
	copy(b[5:], body)
	return b
}

// ReadHead reads the type and the body length of the next message.
func ReadHead(r *bufio.Reader) (typ byte, size int64, err error) {
	var head [5]byte
	if _, err = io.ReadFull(r, head[:]); err != nil {
		return 0, 0, err
	}
	n := binary.BigEndian.Uint32(head[1:])
	if n < 4 || n > 1<<30 {
		return 0, 0, fmt.Errorf("%w: size %d", errMessage, n)
	}
	return head[0], int64(n) - 4, nil
}

// ReadBody reads a body. Memory grows only as data really arrives.
func ReadBody(r *bufio.Reader, size int64) ([]byte, error) {
	if size <= 64<<10 {
		b := make([]byte, size)
		_, err := io.ReadFull(r, b)
		return b, err
	}
	var b bytes.Buffer
	if _, err := io.CopyN(&b, r, size); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// PassBody copies a message on without keeping it in memory.
func PassBody(w *bufio.Writer, r *bufio.Reader, typ byte, size int64) error {
	var head [5]byte
	head[0] = typ
	binary.BigEndian.PutUint32(head[1:], uint32(size+4))
	if _, err := w.Write(head[:]); err != nil {
		return err
	}
	_, err := io.CopyN(w, r, size)
	return err
}

// ReadStartup reads the first message, which has no type byte.
func ReadStartup(r *bufio.Reader) (code uint32, raw []byte, err error) {
	head := make([]byte, 8)
	if _, err = io.ReadFull(r, head); err != nil {
		return 0, nil, err
	}
	size := binary.BigEndian.Uint32(head)
	if size < 8 || size > maxStartup {
		return 0, nil, fmt.Errorf("%w: startup size %d", errMessage, size)
	}
	raw = make([]byte, size)
	copy(raw, head)
	if _, err = io.ReadFull(r, raw[8:]); err != nil {
		return 0, nil, err
	}
	return binary.BigEndian.Uint32(head[4:]), raw, nil
}

// Text reads a string that ends with a zero byte.
func Text(b []byte) (s string, rest []byte, ok bool) {
	i := bytes.IndexByte(b, 0)
	if i < 0 {
		return "", nil, false
	}
	return string(b[:i]), b[i+1:], true
}

// ErrorBody builds the body of an error message.
func ErrorBody(severity, code, msg string) []byte {
	return []byte("S" + severity + "\x00V" + severity + "\x00C" + code + "\x00M" + msg + "\x00\x00")
}

// ErrorCode finds the five-letter code in an error from the database.
func ErrorCode(body []byte) string {
	for len(body) > 1 {
		k := body[0]
		v, rest, ok := Text(body[1:])
		if !ok {
			return ""
		}
		if k == 'C' {
			return v
		}
		body = rest
	}
	return ""
}
