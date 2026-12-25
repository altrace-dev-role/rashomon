package directive

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// Boundary is a compaction's mark in a transcript: the uuid of its
// compact_boundary record and the number of that record's line, counted
// from 1.
type Boundary struct {
	UUID string
	Line int
}

// ErrTooLarge is LastBoundary's refusal of a transcript over its read cap.
var ErrTooLarge = errors.New("directive: transcript over the read cap")

// maxBoundaryLine is the longest line read for a boundary. A compact_boundary
// record is a short system line, so a longer line is passed over unread.
const maxBoundaryLine = 64 << 10

// LastBoundary is the transcript's last compact_boundary record, read forward
// once with every line counted, so its Line is the number Read's directives
// are numbered in. A transcript over capBytes is not read past the cap
// (ErrTooLarge), what is not a regular file is not read at all (openCapped),
// and false says it holds none.
func LastBoundary(path string, capBytes int64) (Boundary, bool, error) {
	f, err := openCapped(path, capBytes)
	if err != nil {
		return Boundary{}, false, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, maxBoundaryLine)
	var last Boundary
	found := false
	for n := 1; ; n++ {
		line, long, err := readLine(r)
		if !long {
			if id, ok := boundaryUUID(line); ok {
				last, found = Boundary{UUID: id, Line: n}, true
			}
		}
		if err == io.EOF {
			return last, found, nil
		}
		if err != nil {
			return Boundary{}, false, err
		}
	}
}

// readLine is the reader's next line without its line feed, valid until the
// next read, and long when the line ran past the reader's buffer, in which
// case the rest of it is read past and not returned.
func readLine(r *bufio.Reader) (line []byte, long bool, err error) {
	line, err = r.ReadSlice('\n')
	for err == bufio.ErrBufferFull {
		long = true
		_, err = r.ReadSlice('\n')
	}
	return bytes.TrimSuffix(line, []byte{'\n'}), long, err
}

// The top-level keys a boundary is read by, in boundaryKeys' sorted order.
const (
	bkSubtype = iota
	bkType
	bkUUID
	bkCount
)

// boundaryKeys is the one KeySet a transcript line is read with (RES-5: no
// decode of a whole line).
func boundaryKeys() *jsonscan.KeySet {
	boundaryKeysOnce.Do(func() { boundaryKeysOnce.v = jsonscan.NewKeySet("subtype", "type", "uuid") })
	return boundaryKeysOnce.v
}

// boundaryKeysOnce holds what boundaryKeys returns, built on its first call
// and never at init (RES-2).
var boundaryKeysOnce struct {
	sync.Once
	v *jsonscan.KeySet
}

// boundaryUUID is the uuid of a compact_boundary record, a system line whose
// subtype is compact_boundary, and false for any other line. Lines without
// the word are passed over before any parse. A uuid past maxTypedShort is none,
// so this reader and ReadAt's pass name the same record wherever the uuid is a
// string, as every client writes it. One that is a number, say, is none here,
// while that pass, which is not told a value's kind, keeps its JSON text.
func boundaryUUID(line []byte) (string, bool) {
	if !bytes.Contains(line, []byte(`"compact_boundary"`)) {
		return "", false
	}
	var out [bkCount]jsonscan.Span
	if jsonscan.Top(line, boundaryKeys(), out[:]) != nil || text(line, out[bkType]) != "system" ||
		text(line, out[bkSubtype]) != "compact_boundary" {
		return "", false
	}
	id := text(line, out[bkUUID])
	if id == "" || len(id) > maxTypedShort {
		return "", false
	}
	return id, true
}

// text is a string value's text, "" for any other kind or a bad escape.
func text(b []byte, sp jsonscan.Span) string {
	if sp.Kind != jsonscan.String {
		return ""
	}
	s, err := jsonscan.DecodeString(b, sp)
	if err != nil {
		return ""
	}
	return s
}

// TailBytes is how much of a transcript's end LastBoundaryTail reads, whatever
// its size.
const TailBytes = 64 << 10

// LastBoundaryTail is the last compact_boundary record within the final
// TailBytes of the transcript: one bounded read at the end, never the whole
// file, so the hook path pays the same for a transcript of any size. A
// compaction older than the tail is not seen, and false says none was. The
// read starts a byte before the tail, so a line that begins where the tail
// does is read, and one the tail cuts is passed over. Its Line is 0, the tail
// not being counted from the file's start.
func LastBoundaryTail(path string) (Boundary, bool, error) {
	// A regular file alone, opened without waiting: a named pipe at the
	// path held os.Open, and with it the hook (W8-A4).
	f, err := regfile.Open(path)
	if err != nil {
		return Boundary{}, false, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return Boundary{}, false, err
	}
	off := max(fi.Size()-TailBytes-1, 0)
	buf := make([]byte, min(fi.Size(), TailBytes+1))
	n, err := f.ReadAt(buf, off)
	if err != nil && err != io.EOF {
		return Boundary{}, false, err
	}
	buf = buf[:n]
	if off > 0 {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			return Boundary{}, false, nil
		}
		buf = buf[i+1:]
	}
	for len(buf) > 0 {
		end := bytes.LastIndexByte(bytes.TrimSuffix(buf, []byte{'\n'}), '\n')
		line := bytes.TrimSuffix(buf[end+1:], []byte{'\n'})
		if id, ok := boundaryUUID(line); ok {
			return Boundary{UUID: id}, true, nil
		}
		buf = buf[:end+1]
	}
	return Boundary{}, false, nil
}
