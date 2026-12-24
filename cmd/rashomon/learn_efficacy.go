package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/settings"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// cmdLearnEfficacy is `rashomon learn efficacy`: each rule a file of
// instructions states, beside what this project's recorded sessions loaded
// and broke. It writes nothing.
func cmdLearnEfficacy(args []string, stdout io.Writer) error {
	since, asJSON, err := efficacyArgs(args, time.Now())
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	project := baseline.Key(cwd)
	runs, err := projectRuns(project, since)
	if err != nil {
		return err
	}
	configDir, err := settings.ConfigDir()
	if err != nil {
		configDir = "" // the user's own file is then left out
	}
	files := learn.ScanRuleMarkers(project, configDir)
	var specRules []spec.Rule
	if sp := specHere(cwd); sp != nil {
		specRules = make([]spec.Rule, len(sp.Rules))
		for i, d := range sp.Rules {
			specRules[i] = d.Rule
		}
		learn.AddDocumented(files, project, specRules)
	}
	rep := learn.EvaluateEfficacy(runs, files, since)
	learn.MarkUnobservable(&rep, specRules)
	if asJSON {
		return writeIndented(stdout, rep)
	}
	return learn.FormatEfficacy(stdout, rep)
}

// efficacyArgs reads the verb's flags: --since is a duration back from now or
// an RFC 3339 time, as forget's is, and the zero time for none.
func efficacyArgs(args []string, now time.Time) (since time.Time, asJSON bool, err error) {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--json":
			asJSON = true
		case args[i] == "--since" && i+1 < len(args):
			i++
			if since, err = parseInstant("--since", args[i], now); err != nil {
				return since, asJSON, err
			}
		case args[i] == "--since":
			return since, asJSON, errors.New("--since needs a duration or a time")
		default:
			return since, asJSON, fmt.Errorf("unknown argument %q", args[i])
		}
	}
	return since, asJSON, nil
}

// projectRuns is the recorded runs of the project with a record since the
// time given; none where there is no store.
func projectRuns(project string, since time.Time) ([]*store.Run, error) {
	st, err := openStoreForRead()
	if errors.Is(err, store.ErrNoStore) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names, err := st.Runs()
	if err != nil {
		return nil, err
	}
	keys := map[string]string{} // a working directory's project, walked for once
	var out []*store.Run
	for _, name := range names {
		run, err := st.ReadRunDirForReport(name)
		if err != nil {
			return nil, err
		}
		if ranIn(run, project, keys) && lastRecorded(run) >= since.UnixMilli() {
			resolveLoads(run)
			out = append(out, run)
		}
	}
	return out, nil
}

// resolveLoads spells each loaded file's path with its links resolved, the
// form the project's own paths are in: one directory has two names where a
// session was started through a link.
func resolveLoads(run *store.Run) {
	for i := range run.Instructions {
		if in := &run.Instructions[i]; in.FilePath != nil {
			resolved := baseline.Resolve(*in.FilePath)
			in.FilePath = &resolved
		}
	}
}

// ranIn reports whether run is of the project, by the working directory its
// coverage records keep at every record scope.
func ranIn(run *store.Run, project string, keys map[string]string) bool {
	for _, c := range run.Coverage {
		if c.CWD == "" {
			continue
		}
		key, ok := keys[c.CWD]
		if !ok {
			key = baseline.Key(c.CWD)
			keys[c.CWD] = key
		}
		if key == project {
			return true
		}
	}
	return false
}

// lastRecorded is when the run's last coverage, call or load was recorded.
func lastRecorded(run *store.Run) int64 {
	var last int64
	for _, c := range run.Coverage {
		last = max(last, c.RecordedAtMS)
	}
	for _, d := range run.Declarations {
		last = max(last, d.RecordedAtMS)
	}
	for _, in := range run.Instructions {
		last = max(last, in.RecordedAtMS)
	}
	return last
}
