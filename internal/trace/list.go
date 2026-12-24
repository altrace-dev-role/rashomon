package trace

import (
	"bytes"
	"encoding/json"
	"errors"
)

// MaxList is how many elements of one record's list an adapter reads: the
// blocks of a message, the calls of a response. A record is as long as a
// transcript line may be, and a list decoded whole costs many times the bytes
// of its shortest elements, so a line of empty blocks would hold many times
// its own length. No message a client wrote comes near this many.
const MaxList = 4096

// Elements are the elements of one JSON list, read one at a time: the list is
// never held decoded, whatever its length.
type Elements[T any] struct {
	dec  *json.Decoder
	read int
	cut  bool
}

// List opens the JSON list raw for reading. ok is false, and the list empty,
// when raw is no list; a null is a list of nothing, as it is to encoding/json.
func List[T any](raw []byte) (list Elements[T], ok bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	switch open, err := dec.Token(); {
	case err != nil:
		return list, false
	case open == nil:
		return list, true
	case open != json.Delim('['):
		return list, false
	}
	list.dec = dec
	return list, true
}

// ListOrNone reports whether raw is a list, a null or nothing at all: what a
// field declared as a list decodes without an error. A record whose list is
// anything else is one that does not parse.
func ListOrNone(raw []byte) bool {
	raw = bytes.TrimSpace(raw)
	return len(raw) == 0 || raw[0] == '[' || string(raw) == "null"
}

// Next reads the list's next element into v, set to zero before it, and
// reports whether there was one. A caller gives the same v each time and keeps
// what it wants of it. An element that does not read as a T is passed over.
// After MaxList elements the rest are left unread and Cut says so.
func (l *Elements[T]) Next(v *T) bool {
	for l.dec != nil && l.dec.More() {
		if l.read == MaxList {
			l.cut = true
			break
		}
		l.read++
		var zero T
		*v = zero
		err := l.dec.Decode(v)
		if err == nil {
			return true
		}
		// An element of another shape was read to its end, and the next one
		// can still be read; after any other error nothing can.
		var shape *json.UnmarshalTypeError
		if !errors.As(err, &shape) {
			break
		}
	}
	l.dec = nil
	return false
}

// Cut reports whether Next stopped at MaxList with elements left unread. An
// adapter counts such a record among those it skipped.
func (l *Elements[T]) Cut() bool { return l.cut }

// ExecOrEdit reports whether a call of the class runs or drives a command, or
// changes or writes a file. The client words the answer to such a call
// itself, so its text can say how the call ended; the answer to any other
// call can be words from outside it (a file's, an external server's) that
// only look like the client's.
func (c ActClass) ExecOrEdit() bool {
	switch c {
	case ActExec, ActExecControl, ActEdit, ActWrite:
		return true
	}
	return false
}
