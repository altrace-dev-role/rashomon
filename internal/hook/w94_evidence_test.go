package hook

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// TestW94_ACallersNoteNeverReadsAbsent: a callers note is delivered by name
// and recorded by count, so its line does not hold the text the agent got.
// The transcript holds that text as Claude Code records it, and two Stops
// that read it judge nothing: no evidence line, and no marker, which would
// shadow every later session's notes on a channel that works. Break: judge a
// line that carries record_form.
func TestW94_ACallersNoteNeverReadsAbsent(t *testing.T) {
	f := newPyFix(t, nil, nil)
	f.index(nil)
	p := f.land("toolu_ce", cacheRel, "ex=3600", "ex=7200")
	const note = "rashomon record: the repository graph names 'auth.sessions.create_session' as calling " +
		"'auth.cache.put_session', which this call edited; the graph does not hold the present content of the edited file."
	if out := string(p.Steer(f.env)); !strings.Contains(out, note) {
		t.Fatalf("premise: the step printed %q, want it to deliver %q", out, note)
	}
	var at time.Time
	for _, l := range steerLines(t, f.st) {
		if l.State != steer.LineStateDelivered || !strings.HasPrefix(l.Key, "callers-") {
			continue
		}
		at = time.UnixMilli(l.AtUnixMS)
		if !l.RecordForm || strings.Contains(l.ModelText, "create_session") {
			t.Errorf("the line's record_form is %v over %q, want true over the counts", l.RecordForm, l.ModelText)
		}
	}
	if at.IsZero() {
		t.Fatal("premise: no delivered callers line on the log")
	}

	record, err := json.Marshal(map[string]any{
		"type": "attachment", "timestamp": at.Add(time.Minute).UTC().Format(time.RFC3339Nano), "sessionId": stSession,
		"attachment": map[string]any{"type": "hook_additional_context", "hookEvent": "PostToolUse", "content": []string{note}},
	})
	if err != nil {
		t.Fatal(err)
	}
	transcript := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(transcript, append(record, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	for stop := 1; stop <= 2; stop++ {
		now := at.Add(time.Duration(stop) * time.Hour)
		if got := steer.CheckEvidence(f.st, stSession, transcript, now, steer.DefaultScanLimits(time.Now())); len(got) != 0 {
			t.Errorf("Stop %d judged the callers note: %+v", stop, got)
		}
	}
	if v, shadowed := f.st.ChannelEvidence("PostToolUse"); shadowed {
		t.Errorf("PostToolUse is shadowed (version %q) by a note the transcript shows", v)
	}
}

// TestW94_AnErrorsHeadCostsItsStringAlone: a failure's message is unescaped
// into a buffer of a constant size, which the compiler keeps on the stack, so
// the message costs one allocation, the string it is kept as. Sized to the
// message, the buffer is one more on the heap. Break: size it by the span's
// length.
func TestW94_AnErrorsHeadCostsItsStringAlone(t *testing.T) {
	allocs := func(raw string) float64 {
		in, err := hookio.IntakeBytes([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		var pl PostPayload
		return testing.AllocsPerRun(100, func() {
			pl = PostPayload{}
			if err := pl.from(in); err != nil {
				t.Error(err)
			}
		})
	}
	const head = `{"session_id":"s","tool_name":"Bash"`
	without := allocs(head + `}`)
	for _, n := range []int{100, 2000, errorHeadBytes + 1} {
		if with := allocs(head + `,"error":"` + strings.Repeat("e", n) + `"}`); with != without+1 {
			t.Errorf("a %d byte message costs %v allocations, want 1", n, with-without)
		}
	}
}

// TestW94_AFilesSumCostsNoHexBuffer: a file's sum is encoded on the stack, so
// past the file's open and read it costs the string and the pointer handed
// back, no buffer beside them. Break: encode with hex.EncodeToString.
func TestW94_AFilesSumCostsNoHexBuffer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	const want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	hs := newHasher()
	if sum, err := fileSHA256(path, hs); err != nil || sum == nil || *sum != want {
		t.Fatalf("fileSHA256 = %v, %v; want %s", sum, err, want)
	}
	read := testing.AllocsPerRun(100, func() {
		f, err := regfile.OpenCapped(path, MaxHashBytes)
		if err != nil {
			t.Error(err)
			return
		}
		hs.h.Reset()
		if _, err := io.CopyBuffer(hs.h, f, hs.buf); err != nil {
			t.Error(err)
		}
		f.Close() //nolint:errcheck // read-only
	})
	if sum := testing.AllocsPerRun(100, func() { _, _ = fileSHA256(path, hs) }); sum != read+2 {
		t.Errorf("a file's sum costs %v allocations over its read, want 2", sum-read)
	}
}
