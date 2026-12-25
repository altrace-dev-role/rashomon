package trace

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/altrace-dev-role/rashomon/internal/linescan"
)

// Records reads a session file a record a line and counts the ones it could
// not read, so a caller that must not take a part of a session for the whole
// can tell.
type Records struct {
	sc  *linescan.Scanner
	end *lastByte
	// broken counts the lines that are no JSON, and torn is true when the one
	// read last is: if the file ends there with no line feed, its writer has
	// not finished it, and it is no loss.
	broken int
	torn   bool
}

// lastByte is a reader that keeps the last byte it gave.
type lastByte struct {
	r io.Reader
	b byte
}

func (l *lastByte) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	if n > 0 {
		l.b = p[n-1]
	}
	return n, err
}

// NewRecords reads r's lines through linescan, with its two bounds.
func NewRecords(r io.Reader, initial, max int) *Records {
	end := &lastByte{r: r}
	return &Records{sc: linescan.New(end, initial, max), end: end}
}

// Next goes to the next line that is not blank, and reports whether there is
// one.
func (r *Records) Next() bool {
	for r.sc.Scan() {
		if r.torn {
			r.broken, r.torn = r.broken+1, false
		}
		if len(bytes.TrimSpace(r.sc.Bytes())) > 0 {
			return true
		}
	}
	return false
}

// Bytes is the current line, valid until the next.
func (r *Records) Bytes() []byte { return r.sc.Bytes() }

// Decode reads the current line into v and reports whether it is JSON. A field
// that holds another type than v's is left as it was and the rest of the record
// is read: one field a client changed is no reason to lose what was said beside
// it.
func (r *Records) Decode(v any) bool {
	r.torn = !Lenient(r.sc.Bytes(), v)
	return !r.torn
}

// Pass goes over the current line without reading it, for a caller that knows
// it wants none of its kind. A record is an object, so a line that does not
// end as one was cut short, and what kind it was is not known: it is counted
// as one that does not decode is.
func (r *Records) Pass() {
	b := bytes.TrimSpace(r.sc.Bytes())
	r.torn = len(b) > 0 && b[len(b)-1] != '}'
}

// Skipped is how many lines were not read: those over the bound, and those
// that are no JSON but for a last one still being written.
func (r *Records) Skipped() int {
	n := r.sc.Skipped() + r.broken
	if r.torn && r.end.b == '\n' {
		n++
	}
	return n
}

// Err is the read error that ended the file early, nil at its end.
func (r *Records) Err() error { return r.sc.Err() }

// Lenient decodes b into v as Records.Decode does a line, and reports whether
// b is JSON.
func Lenient(b []byte, v any) bool {
	err := json.Unmarshal(b, v)
	var shape *json.UnmarshalTypeError
	return err == nil || errors.As(err, &shape)
}
