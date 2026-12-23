package claudecode

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/linescan"
	"github.com/altrace-dev-role/rashomon/internal/report"
)

// Summary is one compaction summary: the line of the transcript it is on,
// counted from 1, when it was written and its words.
type Summary struct {
	Line int
	At   time.Time
	Text string
}

var summaryMark = []byte(`"isCompactSummary":true`)

// Summaries reads the compaction summaries of a transcript, in file order.
func Summaries(r io.Reader) ([]Summary, error) {
	sc := linescan.New(r, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	var out []Summary
	for n := 1; sc.Scan(); n++ {
		if !bytes.Contains(sc.Bytes(), summaryMark) {
			continue
		}
		var l line
		if json.Unmarshal(sc.Bytes(), &l) != nil || !l.IsCompactSummary {
			continue
		}
		out = append(out, Summary{Line: n, At: stamp(l.Timestamp), Text: words(l.Message.Content)})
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
