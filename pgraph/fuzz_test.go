package pgraph

import (
	"bytes"
	"fmt"
	"maps"
	"strings"
	"testing"
)

// FuzzDecodeLinks: a links file is read from a directory a repository can
// carry, so any bytes at all are refused or read whole: what is accepted
// encodes back to the same bytes, sorted and with no link twice, and the
// decoder keeps nothing of its input. Break: accept a link out of order, or a
// field with a control character, and an accepted input comes back changed or
// not at all.
func FuzzDecodeLinks(f *testing.F) {
	const line = "c1\tc2\tfunc:m.A\tfunc:m.X\n"
	for _, seed := range []string{
		"", "\n", LinksHeader, LinksHeader + "\n", LinksHeader + "\n\n", LinksHeader + "\n" + line,
		LinksHeader + "\n" + line + "c1\tc2\tfunc:m.B\tfunc:m.A\n",
		LinksHeader + "\n" + line + line,
		LinksHeader + "\nc1\tc2\tf\x00\tg\n",
		LinksHeader + "\n" + strings.Repeat("\t", 100) + "\n",
		LinksHeader + "\r\n" + line,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		keep := bytes.Clone(in)
		links, err := DecodeLinks(in)
		if !bytes.Equal(in, keep) {
			t.Fatal("the decoder wrote to its input")
		}
		for i := range in { // the links must not alias the input
			in[i] ^= 0xff
		}
		if err != nil {
			if links != nil {
				t.Fatalf("a refusal (%v) came with %d links", err, len(links))
			}
			return
		}
		out, err := EncodeLinks(links)
		if err != nil {
			t.Fatalf("accepted links do not encode: %v", err)
		}
		if !bytes.Equal(out, keep) {
			t.Fatalf("not canonical:\n in=%q\nout=%q", keep, out)
		}
	})
}

// FuzzDecodeDigests: a digests file is read from the same directory, so any
// bytes at all are refused or read whole. What is accepted encodes to a file
// that decodes to the same digests (the lines of one may come in any order, so
// the bytes may differ), has the newlines and the header EncodeDigests writes,
// and keeps nothing of its input. Break: take a line of two fields or a file
// named twice, and an accepted input does not come back.
func FuzzDecodeDigests(f *testing.F) {
	line := "m/a\ta/a.go\t" + sumOf("a") + "\n"
	for _, seed := range []string{
		"", "\n", DigestsHeader, DigestsHeader + "\n", DigestsHeader + "\n\n", DigestsHeader + "\n" + line,
		DigestsHeader + "\n" + line + "m/b\tb/b.go\t" + sumOf("b") + "\n",
		DigestsHeader + "\nm/b\ta/a.go\t" + sumOf("b") + "\n" + line,
		DigestsHeader + "\n" + line + line,
		DigestsHeader + "\nm/a\ta\x00.go\t" + sumOf("a") + "\n",
		DigestsHeader + "\n" + strings.Repeat("\t", 100) + "\n",
		DigestsHeader + "\r\n" + line,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		keep := bytes.Clone(in)
		digests, err := DecodeDigests(in)
		if !bytes.Equal(in, keep) {
			t.Fatal("the decoder wrote to its input")
		}
		for i := range in { // the digests must not alias the input
			in[i] ^= 0xff
		}
		if err != nil {
			if digests != nil {
				t.Fatalf("a refusal (%v) came with %d packages", err, len(digests))
			}
			return
		}
		var lines []digestLine
		for pkg, files := range digests {
			for path, sum := range files {
				lines = append(lines, digestLine{pkg, path, sum})
			}
		}
		if want := bytes.Count(keep, []byte("\n")) - 1; len(lines) != want || !bytes.HasPrefix(keep, []byte(DigestsHeader+"\n")) {
			t.Fatalf("%d files read from %d lines of %q", len(lines), want, keep)
		}
		out, err := encodeDigests(lines)
		if err != nil {
			t.Fatalf("accepted digests do not encode: %v", err)
		}
		back, err := DecodeDigests(out)
		if err != nil || !maps.EqualFunc(back, digests, maps.Equal[map[string]string, map[string]string]) {
			t.Fatalf("not the same digests (%v):\n in=%q\nout=%q", err, keep, out)
		}
	})
}

// fuzzTriples are the statements FuzzLogStateMachine reconciles: one per bit
// of a byte, the last two may-call, which no PROVEN producer may write.
var fuzzTriples = [8]Triple{
	{"pkg:m", Declares, "func:m.A"}, {"pkg:m", Declares, "func:m.B"},
	{"func:m.A", Calls, "func:m.B"}, {"func:m.B", Calls, "func:m.A"},
	{"func:m.A", Calls, "func:m.C"}, {"func:m.C", Calls, "func:m.C"},
	{"func:m.A", MayCall, "method:m.T.M"}, {"func:m.B", MayCall, "method:m.T.M"},
}

// logModel is what FuzzLogStateMachine holds a Log to: the name each live
// fact is held under, and nothing of its history.
type logModel map[factKey]string

// reconcile is Reconcile's rule over the live set alone: the set p's facts
// under config become want, or false where Reconcile refuses, and then
// nothing changes.
func (m logModel) reconcile(p Producer, config string, want []Triple) (logModel, bool) {
	next := logModel{}
	for k, name := range m {
		if k.tier != p.tier || k.config != config || name != p.name {
			next[k] = name
		}
	}
	for _, x := range want {
		k := factKey{x, p.tier, config}
		if _, others := next[k]; others || p.tier == Proven && x.Predicate == MayCall {
			return m, false
		}
		next[k] = p.name
	}
	return next, true
}

// check fails t unless l holds exactly the model's facts, each under the name
// that holds it.
func (m logModel) check(t *testing.T, step string, l *Log) {
	t.Helper()
	held := logModel{}
	for _, f := range l.Live() {
		held[f.key()] = f.producerName()
	}
	if !maps.Equal(held, m) {
		t.Fatalf("%s: the log holds %v, want %v", step, held, m)
	}
}

// FuzzLogStateMachine runs a Log through the steps its input spells, three
// bytes each: a reconcile by one of five producers, two of them two versions
// of one name, under one of two configurations; a compaction; or a write and
// a read back. After each the log holds what a model of the live set alone
// holds, so no producer's reconcile touches another's facts, tier or
// configuration; a refused reconcile appends nothing; an accepted one appends
// exactly what it says and rewrites no byte; a compaction keeps the view, one
// record per live fact; and the encoded log decodes to itself. Break: let a
// reconcile retract by tier and configuration alone, or drop a live fact from
// a compaction, and the model and the log part.
func FuzzLogStateMachine(f *testing.F) {
	f.Add([]byte{0, 0, 0b0001_1111, 1, 0, 0b1100_0100, 0, 0, 0b0000_0011, 6, 0, 0, 0, 0, 0})
	f.Add([]byte{2, 0, 0b0000_0100, 3, 0, 0b0000_0100, 2, 0, 0, 3, 0, 0b0000_0100, 7, 0, 0})
	f.Add([]byte{2, 1, 0xff, 4, 1, 0x0f, 5, 0, 0, 2, 1, 0xf0})
	f.Add([]byte{0, 0, 0xff})
	a2, err := ProposedProducer("a", "2")
	if err != nil {
		f.Fatal(err)
	}
	producers := []Producer{gotypesProducer(), chaProducer(), mustProposed(f, "a"), mustProposed(f, "b"), a2}
	f.Fuzz(func(t *testing.T, in []byte) {
		l, model := &Log{}, logModel{}
		for n := 0; len(in) >= 3 && n < 64; n, in = n+1, in[3:] {
			op, config, mask := int(in[0])%(len(producers)+2), []string{cfgA, "windows/amd64/cgo=0/tags="}[in[1]%2], in[2]
			before, length := l.Encode(), l.Len()
			step := fmt.Sprintf("step %d (%d, %s, %08b)", n, op, config, mask)
			switch {
			case op < len(producers):
				var want []Triple
				for i, x := range fuzzTriples {
					if mask&(1<<i) != 0 {
						want = append(want, x)
					}
				}
				next, ok := model.reconcile(producers[op], config, want)
				d, err := l.Reconcile(producers[op], config, fmt.Sprintf("c%d", n), want)
				if (err == nil) != ok {
					t.Fatalf("%s: Reconcile says %v; the model takes it: %v", step, err, ok)
				}
				if l.Len() != length+d.Asserted+d.Retracted || len(next) != len(model)+d.Asserted-d.Retracted {
					t.Fatalf("%s: %+v, from %d records to %d and %d live to %d", step, d, length, l.Len(), len(model), len(next))
				}
				if !bytes.HasPrefix(l.Encode(), before) {
					t.Fatalf("%s: the history was rewritten", step)
				}
				model = next
			case op == len(producers):
				c := l.Compact()
				if c.Len() != len(model) || !bytes.Equal(c.View(), l.View()) || !bytes.Equal(l.Encode(), before) {
					t.Fatalf("%s: a compaction to %d records of %d live, or the view or the log it was made from changed", step, c.Len(), len(model))
				}
				l = c
			default:
				back, err := DecodeLog(before)
				if err != nil {
					t.Fatalf("%s: the log does not decode: %v", step, err)
				}
				if !bytes.Equal(back.Encode(), before) || !bytes.Equal(back.View(), l.View()) {
					t.Fatalf("%s: the log read back is another log", step)
				}
				l = back
			}
			model.check(t, step, l)
		}
	})
}
