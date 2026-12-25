package claudecode

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/linescan"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

var summaryMark = []byte(`"isCompactSummary":true`)

// CompactionMark is bytes every summary Compactions reads holds, as Claude
// Code writes it: a file with none of them holds no compaction it would find.
func CompactionMark() []byte { return summaryMark }

// Compactions reads the compactions of a transcript, in file order. Claude Code
// writes a boundary record and then the summary for one compaction; the
// summary is the one read.
func Compactions(r io.Reader) ([]trace.Compaction, error) {
	sc := linescan.New(r, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	var out []trace.Compaction
	for n := 1; sc.Scan(); n++ {
		if !bytes.Contains(sc.Bytes(), summaryMark) {
			continue
		}
		var l line
		// One field of another type is no reason to say that the context was
		// never cut.
		if !trace.Lenient(sc.Bytes(), &l) || !l.IsCompactSummary.set {
			continue
		}
		out = append(out, trace.Compaction{Line: n, At: stamp(l.Timestamp), Text: words(l.Message.Content)})
	}
	return out, sc.Err()
}

// words is a message's text, whether it is a string or blocks. The blocks are
// read one at a time and no more than trace.MaxList of them, as every list of
// a record is: decoded whole, a line of empty blocks held about fifty times
// its own length, gigabytes from the longest line read.
func words(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	list, _ := trace.List[block](raw)
	var text strings.Builder
	var b block
	for list.Next(&b) {
		text.WriteString(b.Text)
		text.WriteByte('\n')
	}
	return text.String()
}
