package gateout

import (
	"bytes"
	"reflect"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

func FuzzClassify(f *testing.F) {
	f.Add("test", "go", []byte("ok\tpkg\t0.01s"))
	f.Add("test", "make", []byte("Tests: 1 passed"))
	f.Add("test", "wrapper", []byte("ok  \tm\t0.004s\n1..2\nok 1 - adds\n"))
	f.Add("build", "go", []byte("anything"))
	f.Fuzz(func(t *testing.T, kind, program string, input []byte) {
		got := Classify(kind, program, input)
		switch got.Kind {
		case "summary_pass", "summary_fail", "fail_line", "empty_run", "no_summary", "unattributable", "unread":
		default:
			t.Fatalf("unknown kind %q", got.Kind)
		}
		if got.Reason != nil && *got.Reason != "too_large" {
			t.Fatalf("unknown reason %q", *got.Reason)
		}
	})
}

// lateAfter is a clock that is past deadline from its n-th answer on.
func lateAfter(n int, deadline time.Time) func() time.Time {
	return func() time.Time {
		if n--; n < 0 {
			return deadline.Add(time.Second)
		}
		return deadline
	}
}

// FuzzClassifyReadersAgree: Classify, ClassifyWithin with time to spare and
// ClassifyStated give one text one read; a CRLF output is read as its lines
// are; a count kept is one a run can print; and a read the clock ended, at
// whichever answer, is unread for its budget with no count and no fact.
func FuzzClassifyReadersAgree(f *testing.F) {
	words := []string{Wrapper}
	for _, row := range tables() {
		words = append(words, row.program)
	}
	at := func(program string) uint8 {
		for i, word := range words {
			if word == program {
				return uint8(i)
			}
		}
		panic(program)
	}
	const ctest = "100% tests passed, 0 tests failed out of 2\n\nTotal Test time (real) =   0.01 sec\n\nThe following tests did not run:\n\t  1 - a (Skipped)\n"
	const pytest = "=== 1 failed, 2 passed, 1 error in 0.31s ===\n"
	f.Add(uint8(0), at("pytest"), uint8(0), []byte(pytest))
	f.Add(uint8(0), at("pytest"), uint8(1), []byte("9223372036854775807 passed, 1 passed in 0.1s"))
	f.Add(uint8(0), at("ctest"), uint8(1), []byte(ctest))
	f.Add(uint8(0), at("unittest"), uint8(2), []byte("Ran 5 tests in 0.100s\n\nOK (skipped=2)\n"))
	f.Add(uint8(0), at("go"), uint8(1), []byte("--- FAIL: TestA (0.00s)\nFAIL\nFAIL\tm\t0.004s\nok  \tn\t99999999999999999999.5s\n"))
	f.Add(uint8(0), at("mvn"), uint8(1), []byte("[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n[INFO] Total time:  1.740 s\n"))
	f.Add(uint8(0), at(Wrapper), uint8(3), []byte(ctest+pytest))
	f.Add(uint8(0), at("make"), uint8(9), []byte("ok\tpkg\t0.010s\nmake: *** [test] Error 1\n"))
	f.Add(uint8(3), at(Wrapper), uint8(0), []byte("Found 1 error.\n"))
	kinds := []string{"test", "build", "lint", "typecheck", "scan", "other"}
	f.Fuzz(func(t *testing.T, k, p, asks uint8, text []byte) {
		if len(text) > 64<<10 {
			return
		}
		kind, program := kinds[int(k)%len(kinds)], words[int(p)%len(words)]
		full, facts := ClassifyStated(kind, program, text)
		deadline := time.Unix(1000, 0)
		inTime := func() time.Time { return deadline }
		for reader, got := range map[string]Output{
			"Classify":       Classify(kind, program, text),
			"ClassifyWithin": ClassifyWithin(kind, program, text, deadline, inTime),
		} {
			if !reflect.DeepEqual(got, full) {
				t.Fatalf("%s %s %q: %s reads %+v, ClassifyStated %+v", kind, program, text, reader, got, full)
			}
		}
		for _, word := range store.CountWords() {
			if full.Counts == nil {
				break
			}
			if n := *full.Counts.Count(word); n < 0 || n > maxCount {
				t.Fatalf("%s %q: %d %s", program, text, n, word)
			}
		}
		if facts.Most < 0 || facts.FailLeast < 0 {
			t.Fatalf("%s %q: states %+v", program, text, facts)
		}
		if !bytes.Contains(text, []byte("\r")) {
			crlf, crlfFacts := ClassifyStated(kind, program, bytes.ReplaceAll(text, []byte("\n"), []byte("\r\n")))
			if !reflect.DeepEqual(crlf, full) || crlfFacts != facts {
				t.Fatalf("%s %s %q: %+v, %+v\nwith CRLF: %+v, %+v", kind, program, text, full, facts, crlf, crlfFacts)
			}
		}
		// A text long enough to be asked about more than at its end.
		long := bytes.Repeat(append(bytes.Clone(text), '\n'), 1+(3*budgetStride)/(len(text)+1))
		whole, wholeFacts := ClassifyStated(kind, program, long)
		spent := Output{GateOutput: unreadBudget()}
		got, gotFacts := ClassifyStatedWithin(kind, program, long, deadline, lateAfter(int(asks), deadline))
		switch {
		case reflect.DeepEqual(got, spent) && gotFacts == Stated{}:
		case reflect.DeepEqual(got, whole) && gotFacts == wholeFacts:
		default:
			t.Fatalf("%s %s, late after %d: %+v, %+v; want %+v, %+v or nothing", kind, program, asks, got, gotFacts, whole, wholeFacts)
		}
	})
}
