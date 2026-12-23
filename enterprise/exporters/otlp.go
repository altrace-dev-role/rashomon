package exporters

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/enterprise/source"
	"github.com/altrace-dev-role/rashomon/internal/xray/outage"
)

// An agent trace in OTLP/JSON. Three span attributes are read: tool.name (or
// gen_ai.tool.name) for the act, code.filepath for the file it touched, and on
// a span event named human.correction, the attribute text.
type otlpTrace struct {
	ResourceSpans []struct {
		ScopeSpans []struct {
			Spans []otlpSpan `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

type otlpAttr struct {
	Key   string `json:"key"`
	Value struct {
		String string `json:"stringValue"`
	} `json:"value"`
}

type otlpSpan struct {
	TraceID    string     `json:"traceId"`
	SpanID     string     `json:"spanId"`
	End        string     `json:"endTimeUnixNano"`
	Attributes []otlpAttr `json:"attributes"`
	Status     struct {
		Code    json.RawMessage `json:"code"`
		Message string          `json:"message"`
	} `json:"status"`
	Events []struct {
		Name       string     `json:"name"`
		Attributes []otlpAttr `json:"attributes"`
	} `json:"events"`
}

func attr(list []otlpAttr, keys ...string) string {
	for _, k := range keys {
		for _, a := range list {
			if a.Key == k {
				return a.Value.String
			}
		}
	}
	return ""
}

// failed reads the status code, which encoders write as 2 or by name.
func (s otlpSpan) failed() bool {
	c := strings.Trim(string(s.Status.Code), `"`)
	return c == "2" || c == "STATUS_CODE_ERROR"
}

func (s otlpSpan) records() ([]source.Record, []Skipped) {
	ns, err := strconv.ParseInt(s.End, 10, 64)
	id := s.TraceID + "#" + s.SpanID
	if err != nil {
		return nil, []Skipped{{What: "span " + id, Why: "no end time"}}
	}
	at := stamp(time.Unix(0, ns))
	var paths []string
	if p := attr(s.Attributes, "code.filepath"); source.RepoPath(p) {
		paths = []string{p}
	}
	var out []source.Record
	for i, e := range s.Events {
		if text := attr(e.Attributes, "text"); e.Name == "human.correction" && text != "" && paths != nil {
			out = append(out, source.Record{V: 1, Source: source.Review, ID: fmt.Sprintf("%s#%d", id, i), At: at, Paths: paths,
				Text: clip(text, 4<<10), AuthorRole: "reviewer"})
		}
	}
	if !s.failed() {
		return out, nil
	}
	if why := outage.Match(s.Status.Message); why != "" {
		return out, []Skipped{{What: "span " + id, Why: "outage: " + why}}
	}
	if paths == nil {
		return out, []Skipped{{What: "span " + id, Why: "a failure that names no file"}}
	}
	text := attr(s.Attributes, "tool.name", "gen_ai.tool.name") + ": " + s.Status.Message
	return append(out, source.Record{V: 1, Source: source.Ticket, ID: id, At: at, Paths: paths, Text: clip(text, 4<<10)}), nil
}

// TraceRecords reads an OTLP/JSON agent trace.
func TraceRecords(b []byte) ([]source.Record, []Skipped, error) {
	var t otlpTrace
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, nil, fmt.Errorf("exporters: not an OTLP/JSON trace: %w", err)
	}
	var out []source.Record
	var skipped []Skipped
	for _, r := range t.ResourceSpans {
		for _, sc := range r.ScopeSpans {
			for _, s := range sc.Spans {
				recs, left := s.records()
				out, skipped = append(out, recs...), append(skipped, left...)
			}
		}
	}
	return out, skipped, nil
}
