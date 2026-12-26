package xray

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/altrace-ai/rashomon/internal/directive"
	"github.com/altrace-ai/rashomon/internal/episode"
	"github.com/altrace-ai/rashomon/internal/regfile"
	"github.com/altrace-ai/rashomon/internal/trace"
)

// directiveCap bounds the transcript the directive reader walks.
const directiveCap = 1 << 30

// Cut is one compaction: the line its summary is on and the summary's words.
type Cut = trace.Compaction

// Session is what one transcript holds for the X-Ray.
type Session struct {
	Path  string
	Agent string // the agent whose session it is, as its events name it
	// Root is the checkout the session was tied to (File.Root), which it can
	// have begun below; for a file named by the person, the first working
	// directory the steps record.
	Root     string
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
	// PassedTests is the indexes in Steps of the results that show a test run
	// passed (graphview.ClassifyPassedTests), read while the steps still held
	// what the tools printed. LoadSessions sets it.
	PassedTests map[int]bool
}

// LoadSession reads one transcript. The path was found some time ago
// (Discover), and what stands at it now is opened as head opened it: without
// waiting, and read only when the descriptor opened is a regular file's, so a
// named pipe put there since cannot hold the page and a device is not read.
func LoadSession(file File) (Session, error) {
	s := Session{Path: file.Path, Agent: file.Reader.Agent, Root: file.Root}
	f, err := regfile.Open(file.Path)
	if err != nil {
		return s, err
	}
	defer f.Close() //nolint:errcheck // read only
	opened, err := f.Stat()
	if err != nil {
		return s, err
	}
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
	// The rules are read by path, a second open. They are read only while
	// the path still names the file the steps came from, by the descriptor's
	// own stat: the rules of one file are not set against the compactions of
	// another.
	if now, err := os.Stat(file.Path); err != nil || !os.SameFile(opened, now) {
		return s, fmt.Errorf("%s: the file changed while it was read", file.Path)
	}
	r, err := directive.ReadAt(file.Path, directiveCap)
	if errors.Is(err, directive.ErrNoMark) {
		s.NoMarks = true
		return s, nil
	}
	s.Rules = r.Directives
	return s, err
}
