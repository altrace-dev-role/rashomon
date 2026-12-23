package render

import (
	"reflect"

	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// identical-retry's rows: a command line that failed, ran again and failed
// again, with no passing run of it between. A line is named by the script it
// runs where one is known, else by its program. Each name has three forms: the
// record names files written between the two runs; it shows no write there; or
// it shows calls that may have written files and can name none of them, where
// the second form would say more than the record holds.

// IdenticalRetryScriptWritesBinding names the script and the files written
// since its previous failure.
type IdenticalRetryScriptWritesBinding struct {
	Script slot.Path     `slot:"script"`
	Count  slot.Count    `slot:"count"`
	Paths  slot.PathList `slot:"paths"`
}

// IdenticalRetryScriptBinding names the script; no edit is recorded between
// the runs.
type IdenticalRetryScriptBinding struct {
	Script slot.Path  `slot:"script"`
	Count  slot.Count `slot:"count"`
}

// IdenticalRetryScriptUnnamedBinding names the script and counts the calls
// between the runs that may have written files the record cannot name.
type IdenticalRetryScriptUnnamedBinding struct {
	Script slot.Path  `slot:"script"`
	Count  slot.Count `slot:"count"`
	Calls  slot.Count `slot:"calls"`
}

// IdenticalRetryProgramWritesBinding is IdenticalRetryScriptWritesBinding for
// a line named by its program.
type IdenticalRetryProgramWritesBinding struct {
	Program slot.Program  `slot:"program"`
	Count   slot.Count    `slot:"count"`
	Paths   slot.PathList `slot:"paths"`
}

// IdenticalRetryProgramBinding is IdenticalRetryScriptBinding for a line named
// by its program.
type IdenticalRetryProgramBinding struct {
	Program slot.Program `slot:"program"`
	Count   slot.Count   `slot:"count"`
}

// IdenticalRetryProgramUnnamedBinding is IdenticalRetryScriptUnnamedBinding
// for a line named by its program.
type IdenticalRetryProgramUnnamedBinding struct {
	Program slot.Program `slot:"program"`
	Count   slot.Count   `slot:"count"`
	Calls   slot.Count   `slot:"calls"`
}

// templatesRetry is identical-retry's rows of the table templates returns.
func templatesRetry() map[templateKey]template {
	const (
		failed  = " failed {count} times in this session with no passing run"
		writes  = failed + "; files written since its previous failure: {paths}."
		none    = failed + " and no recorded file edits between the runs."
		unnamed = failed + "; calls that may have written files since its previous failure: {calls}."
	)
	return map[templateKey]template{
		{pattern.IdenticalRetry, reflect.TypeOf(IdenticalRetryScriptWritesBinding{})}: {
			id:     "identical-retry-script-writes/v1",
			format: "rashomon record: {script}" + writes,
		},
		{pattern.IdenticalRetry, reflect.TypeOf(IdenticalRetryScriptBinding{})}: {
			id:     "identical-retry-script/v1",
			format: "rashomon record: {script}" + none,
		},
		{pattern.IdenticalRetry, reflect.TypeOf(IdenticalRetryScriptUnnamedBinding{})}: {
			id:     "identical-retry-script-unnamed/v1",
			format: "rashomon record: {script}" + unnamed,
		},
		{pattern.IdenticalRetry, reflect.TypeOf(IdenticalRetryProgramWritesBinding{})}: {
			id:     "identical-retry-program-writes/v1",
			format: "rashomon record: {program}" + writes,
		},
		{pattern.IdenticalRetry, reflect.TypeOf(IdenticalRetryProgramBinding{})}: {
			id:     "identical-retry-program/v1",
			format: "rashomon record: {program}" + none,
		},
		{pattern.IdenticalRetry, reflect.TypeOf(IdenticalRetryProgramUnnamedBinding{})}: {
			id:     "identical-retry-program-unnamed/v1",
			format: "rashomon record: {program}" + unnamed,
		},
	}
}
