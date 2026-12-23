package scip

import "errors"

// errWire is the refusal of bytes that are no message of this format. It is
// an errors.New value, so process init allocates nothing for it (RES-2).
var errWire = errors.New("not a SCIP index: a field of it does not read")

// message reads one encoded message of protocol buffers field by field. It
// copies nothing: bytes it gives are the file's own.
type message struct{ b []byte }

// field is one field: its number, and its value, a number or bytes by the
// way it is encoded.
type field struct {
	num   int
	n     uint64
	b     []byte
	bytes bool
}

// next is the next field, false at the message's end. A field encoded as
// the format does not allow is errWire: what follows cannot be placed.
func (m *message) next() (field, bool, error) {
	if len(m.b) == 0 {
		return field{}, false, nil
	}
	key, ok := m.varint()
	f := field{num: int(key >> 3)} //nolint:gosec // a field number has 29 bits, checked next
	if !ok || key>>3 == 0 || key>>3 >= 1<<29 {
		return field{}, false, errWire
	}
	switch key & 7 {
	case 0:
		f.n, ok = m.varint()
	case 1:
		_, ok = m.take(8)
	case 2:
		var n uint64
		if n, ok = m.varint(); ok {
			f.bytes = true
			f.b, ok = m.take(n)
		}
	case 5:
		_, ok = m.take(4)
	default:
		ok = false
	}
	if !ok {
		return field{}, false, errWire
	}
	return f, true, nil
}

// varint reads one number of up to ten bytes.
func (m *message) varint() (uint64, bool) {
	var n uint64
	for i := 0; i < len(m.b) && i < 10; i++ {
		c := m.b[i]
		n |= uint64(c&0x7f) << (7 * i)
		if c < 0x80 {
			m.b = m.b[i+1:]
			return n, true
		}
	}
	return 0, false
}

// take is the next n bytes, false where fewer are left.
func (m *message) take(n uint64) ([]byte, bool) {
	if n > uint64(len(m.b)) {
		return nil, false
	}
	b := m.b[:n]
	m.b = m.b[n:]
	return b, true
}

// each calls do with every field of b, and is the first error met.
func each(b []byte, do func(field) error) error {
	m := message{b}
	for {
		f, ok, err := m.next()
		if err != nil || !ok {
			return err
		}
		if err := do(f); err != nil {
			return err
		}
	}
}

// numbers is a repeated number: packed in bytes, or one of them alone.
func numbers(f field) ([]int, error) {
	if !f.bytes {
		return []int{small(f.n)}, nil
	}
	m := message{f.b}
	var out []int
	for len(m.b) > 0 {
		n, ok := m.varint()
		if !ok {
			return nil, errWire
		}
		out = append(out, small(n))
	}
	return out, nil
}

// small is n as a place in a file, -1 for one no file read here has: a
// number below zero is encoded as one past every int32.
func small(n uint64) int {
	if n > 1<<31-1 {
		return -1
	}
	return int(n)
}
