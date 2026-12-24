package xray

import (
	"errors"
	"io"
	"os"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/directive"
	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// directiveCap bounds the transcript the directive reader walks.
const directiveCap = 1 << 30

// Cut is one compaction: the line its summary is on and the summary's words.
type Cut = trace.Compaction

// Session is what one transcript holds for the X-Ray.
type Session struct {
	Path     string
	Agent    string // the agent whose session it is, as its events name it
	Root     string // the first working directory the steps record
	Start    time.Time
	Steps    []trace.Step
	Episodes []episode.Episode
	// External are the failures of tools an external server provides
	// (episode.Split): kept apart, since no session says whose they were.
	External []episode.Episode
	Cuts     []Cut
	Rules    []directive.Directive
	// NoMarks is set when the transcript marks no line as the person's, so
	// no rule can be read from it.
	NoMarks bool
	Skipped int
}

// LoadSession reads one transcript.
func LoadSession(file File) (Session, error) {
	s := Session{Path: file.Path, Agent: file.Reader.Agent}
	f, err := os.Open(file.Path)
	if err != nil {
		return s, err
	}
	defer f.Close() //nolint:errcheck // read only
	s.Skipped, err = file.Reader.Read(f, func(st trace.Step) {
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
	if s.Root == "" {
		s.Root = file.Root
	}
	if file.Reader.Compactions != nil {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return s, err
		}
		if s.Cuts, err = file.Reader.Compactions(f); err != nil {
			return s, err
		}
	}
	s.Episodes, s.External = episode.Split(s.Steps, episode.Options{Root: s.Root, Pushback: episode.DefaultPushback})
	if len(s.Cuts) == 0 {
		return s, nil // rules matter here only where a compaction could lose one
	}
	r, err := directive.ReadAt(file.Path, directiveCap)
	if errors.Is(err, directive.ErrNoMark) {
		s.NoMarks = true
		return s, nil
	}
	s.Rules = r.Directives
	return s, err
}
