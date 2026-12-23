package xray

import (
	"errors"
	"io"
	"os"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/directive"
	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
)

// directiveCap bounds the transcript the directive reader walks.
const directiveCap = 1 << 30

// Cut is one compaction: the line its summary is on and the summary's words.
type Cut = claudecode.Summary

// Session is what one transcript holds for the X-Ray.
type Session struct {
	Path     string
	Root     string // the first working directory the steps record
	Start    time.Time
	Steps    []trace.Step
	Episodes []episode.Episode
	Cuts     []Cut
	Rules    []directive.Directive
	// NoMarks is set when the transcript marks no line as the person's, so
	// no rule can be read from it.
	NoMarks bool
	Skipped int
}

// LoadSession reads one transcript.
func LoadSession(path string) (Session, error) {
	s := Session{Path: path}
	f, err := os.Open(path)
	if err != nil {
		return s, err
	}
	defer f.Close() //nolint:errcheck // read only
	s.Skipped, err = claudecode.ReadContent(f, func(st trace.Step) {
		if s.Root == "" {
			s.Root = st.Cwd
		}
		if s.Start.IsZero() {
			s.Start = st.At
		}
		s.Steps = append(s.Steps, st)
	})
	if err != nil {
		return s, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return s, err
	}
	if s.Cuts, err = claudecode.Summaries(f); err != nil {
		return s, err
	}
	s.Episodes = episode.Detect(s.Steps, episode.Options{Root: s.Root})
	if len(s.Cuts) == 0 {
		return s, nil // rules matter here only where a compaction could lose one
	}
	r, err := directive.ReadAt(path, directiveCap)
	if errors.Is(err, directive.ErrNoMark) {
		s.NoMarks = true
		return s, nil
	}
	s.Rules = r.Directives
	return s, err
}
