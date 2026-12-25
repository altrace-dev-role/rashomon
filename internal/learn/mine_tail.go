package learn

import (
	"bytes"
	"errors"
	"io"
	"os"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// mineChunk is the most of a transcript read at once.
const mineChunk = 4 << 20

// The look-back before a mark: at most this many complete lines, and at most
// mineLookbackBytes of them.
const (
	mineLookbackLines = 200
	mineLookbackBytes = 256 << 10
)

// readTail reads the steps of the complete lines of f past cur.Offset, only
// while the budget lasts, and moves cur.Offset to the byte it reached. The
// first pre steps are the look-back before the mark: a mistake may begin
// before it and be fixed after it, and only episodes that reach past the
// look-back are kept (fileRows).
//
// The look-back and the tail go through one read, so that a reader that joins
// an answer to its call, or a prompt to the record that says who typed it, has
// both sides of the mark. The look-back is read by itself first to tell its
// steps, and the lines of it that did not read, from the tail's.
func (m *miner) readTail(f *os.File, cur *mark, read func(io.Reader, func(trace.Step)) (int, error)) (steps []trace.Step, pre int) {
	before := lookback(f, cur.Offset)
	var old []trace.Step
	known := 0
	if len(before) > 0 {
		known, _ = read(bytes.NewReader(before), func(s trace.Step) { old = append(old, s) })
	}
	rest := &unread{m: m, f: f, cur: cur, at: cur.Offset, end: cur.Offset}
	skipped, _ := read(io.MultiReader(bytes.NewReader(before), rest), func(s trace.Step) { steps = append(steps, s) })
	m.res.Skipped += max(skipped-known, 0)
	m.res.Read++
	// A step the tail told more of, such as whose a prompt is, is a new one.
	for pre < min(len(old), len(steps)) && steps[pre].Origin == old[pre].Origin {
		pre++
	}
	return steps, pre
}

// unread reads the complete lines of a transcript past its mark, a chunk at a
// time, and moves the mark at the end of each line it has given whole. It ends
// where the file did when the run began, before a last line still being
// written, or between two lines once the budget is spent: a line longer than a
// chunk is given in several and never in part.
type unread struct {
	m   *miner
	f   io.ReaderAt
	cur *mark
	// at is the byte read next and end the end of the lines being given: at is
	// between two lines where they are the same.
	at, end int64
	buf     []byte // the chunk, used again for the next
	have    []byte // what of it is still to be given
}

func (t *unread) Read(p []byte) (int, error) {
	if len(t.have) == 0 && !t.next() {
		return 0, io.EOF
	}
	n := copy(p, t.have)
	t.have = t.have[n:]
	return n, nil
}

// next reads the next chunk, and reports whether there is one.
func (t *unread) next() bool {
	between := t.at == t.end
	if between {
		if t.at >= t.cur.Size {
			return false
		}
		if t.m.overBudget() {
			t.m.res.Deferred++
			return false
		}
		t.m.started = true
	}
	if t.buf == nil {
		t.buf = make([]byte, mineChunk)
	}
	got, err := t.f.ReadAt(t.buf[:min(mineChunk, t.cur.Size-t.at)], t.at)
	if got == 0 || err != nil && !errors.Is(err, io.EOF) {
		return false
	}
	t.have = t.buf[:got]
	if between {
		if i := bytes.LastIndexByte(t.have, '\n'); i >= 0 {
			t.end = t.at + int64(i) + 1
		} else if t.end = t.lineEnd(t.at + int64(got)); t.end < 0 {
			t.have, t.end = nil, t.at
			return false
		}
	}
	t.have = t.have[:min(int64(got), t.end-t.at)]
	if t.at += int64(len(t.have)); t.at == t.end {
		t.cur.Offset = t.at
	}
	return true
}

// lineEnd is the byte after the first newline at or past from, -1 where the
// line has none yet.
func (t *unread) lineEnd(from int64) int64 {
	buf := make([]byte, 64<<10)
	for from < t.cur.Size {
		got, err := t.f.ReadAt(buf[:min(int64(len(buf)), t.cur.Size-from)], from)
		if i := bytes.IndexByte(buf[:got], '\n'); i >= 0 {
			return from + int64(i) + 1
		}
		if got == 0 || err != nil && !errors.Is(err, io.EOF) {
			return -1
		}
		from += int64(got)
	}
	return -1
}

// lookback is the complete lines just before offset (a line boundary), cut at
// a newline: up to mineLookbackLines lines within mineLookbackBytes, whichever
// is smaller. A file that cannot be read gives none.
func lookback(f io.ReaderAt, offset int64) []byte {
	from := max(offset-mineLookbackBytes, 0)
	buf := make([]byte, offset-from)
	if n, err := f.ReadAt(buf, from); err != nil && !errors.Is(err, io.EOF) || int64(n) != offset-from {
		return nil
	}
	if from > 0 {
		i := bytes.IndexByte(buf, '\n')
		if i < 0 {
			return nil
		}
		buf = buf[i+1:]
	}
	// Keep the last mineLookbackLines lines.
	cut := len(buf)
	for n := 0; n < mineLookbackLines && cut > 0; n++ {
		i := bytes.LastIndexByte(buf[:cut-1], '\n')
		if i < 0 {
			cut = 0
			break
		}
		cut = i + 1
	}
	return buf[cut:]
}
