package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/report/gather"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestRC8_TheStopKeepsItsReadings: the live Stop's checkpoint keeps the
// readings a replay rebuilds its line from (card RC-8), and they decode
// back: the row it printed, the inferred command as a keyed digest with its
// learned and pending bits, the index bit, and one tree pin for the green
// pytest run, which PinsOf finds at that run's seq. Under home established
// the index has learned the test family, so learned and indexed are true.
func TestRC8_TheStopKeepsItsReadings(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		cp, err := gather.LastStop(x.st, "s")
		if err != nil || cp == nil {
			t.Fatalf("history %q: no Stop checkpoint read: %v", h, err)
		}
		if cp.Stop == nil {
			t.Fatalf("history %q: the checkpoint keeps no stop object", h)
		}
		if cp.Stop.Row != string(v.Summary.Row) {
			t.Errorf("history %q: stop.row %q, the Stop read %q", h, cp.Stop.Row, v.Summary.Row)
		}
		inf := cp.Stop.Inferred
		if inf == nil || len(inf.Argv) != 64 || inf.Pending {
			t.Fatalf("history %q: stop.inferred %+v, want a 64-digit digest of the judged pytest, not pending", h, inf)
		}
		if want := h == vrHome; inf.Learned != want {
			t.Errorf("history %q: stop.inferred.learned %v, want %v", h, inf.Learned, want)
		}
		if h == vrHome && !cp.Stop.Indexed {
			t.Errorf("history %q: stop.indexed false beside a learned test family", h)
		}
		pins := verify.PinsOf(cp)
		if len(pins) != 1 {
			t.Fatalf("history %q: PinsOf holds %d pins, want the green pytest run's one: %+v", h, len(pins), pins)
		}
		for k, p := range pins {
			t.Logf("history %q: pin at %+v: bound %q, state %+v", h, k, p.Bound, p.State)
			if p.Bound != "met" {
				t.Errorf("history %q: the pin at %+v binds %q, want met: no file moved before the Stop", h, k, p.Bound)
			}
			if s := p.State; s != nil && (s.Changed != 0 || s.Gone != 0 || s.IgnoredChanged != 0 || s.IgnoredGone != 0) {
				t.Errorf("history %q: the pin at %+v counts a moved file: %+v", h, k, *s)
			}
		}
		body, err := os.ReadFile(filepath.Join(x.st.RunDir("s"), store.FileRecords))
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{`"stop":{"row":`, `"tree":{`, `"argv_digest":"`} {
			if !bytes.Contains(body, []byte(key)) {
				t.Errorf("history %q: the record holds no %s", h, key)
			}
		}
		if bytes.Contains(body, []byte(`"argv_digest":"pytest`)) || bytes.Contains(body, []byte("core.py\",\"bound")) {
			t.Errorf("history %q: a pin holds a word of the command or a file name", h)
		}
	})
}
