package codex

import (
	"encoding/json"
	"io"

	"github.com/altrace-dev-role/rashomon/internal/linescan"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// CompactionMark is bytes every record Compactions reads holds, its type as
// Codex writes it: a file with none of them holds no compaction it would find.
// Compactions itself decodes every line and asks for no bytes, so a record
// written another way is still read by a caller that hands it the file.
func CompactionMark() []byte { return []byte(`"compacted"`) }

// Compactions reads the compactions of a rollout, in file order. Codex writes
// one "compacted" record for each, and may announce the same one again as an
// event_msg; the record is the one read. Its message is "" where the summary
// was kept by the service and not in the file.
func Compactions(r io.Reader) ([]trace.Compaction, error) {
	sc := linescan.New(r, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	var out []trace.Compaction
	for n := 1; sc.Scan(); n++ {
		var rec record
		if json.Unmarshal(sc.Bytes(), &rec) != nil || rec.Type != "compacted" {
			continue
		}
		var it detail
		if json.Unmarshal(rec.Payload, &it) != nil {
			continue
		}
		out = append(out, trace.Compaction{Line: n, At: stamp(rec.Timestamp), Text: it.Message})
	}
	return out, sc.Err()
}
