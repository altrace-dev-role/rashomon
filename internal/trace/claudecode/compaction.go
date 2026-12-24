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
		if json.Unmarshal(sc.Bytes(), &l) != nil || !l.IsCompactSummary {
			continue
		}
		out = append(out, trace.Compaction{Line: n, At: stamp(l.Timestamp), Text: words(l.Message.Content)})
	}
	return out, sc.Err()
}

// words is a message's text, whether it is a string or blocks.
func words(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []block
	if json.Unmarshal(raw, &blocks) != nil {
		return ""
	}
	var b strings.Builder
	for i := range blocks {
		b.WriteString(blocks[i].Text)
		b.WriteByte('\n')
	}
	return b.String()
}
