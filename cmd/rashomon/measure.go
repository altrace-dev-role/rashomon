package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/measure"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// measureUsage is the usage screen's measure entry, joined as receiptUsage
// is, so usage keeps its size under Law 10.
const measureUsage = `  rashomon measure --prepare [--home DIR]
                               mark the store at DIR (default: this
                               process's) as a measurement lab, the only
                               store whose hooks honour RASHOMON_STEER_ARM;
                               writes that one file

`

// cmdMeasure is `rashomon measure` (card MEASURE1): --prepare marks a store
// as a lab, and pair reads two sessions of a paired run side by side.
// Neither runs anything: the driver starts the sessions and runs the oracle.
func cmdMeasure(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("measure needs --prepare, pair or guardrails")
	}
	switch args[0] {
	case "--prepare":
		return measurePrepare(args[1:], stdout)
	case "pair":
		return measurePair(args[1:], stdout)
	case "guardrails":
		return measureGuardrails(args[1:], stdout)
	}
	return fmt.Errorf("unknown argument %q", args[0])
}

// measurePrepare writes the lab marker (store.WriteLab) into the store root
// --home names, else this process's, and says so. It is the spec's
// `watch --lab` form, apart from watch so the owner's act stays watch's own.
//
// The marker makes a repository's RASHOMON_STEER_ARM count, and no verb takes
// it away, so on a store in use it is the person's alone to write: refused in
// an agent session where the target is this process's own store or a folder
// that holds anything (labNeedsPerson). A scratch folder of a script's own,
// empty or not there yet, is marked for whoever asks.
func measurePrepare(args []string, stdout io.Writer) error {
	root, command := "", "measure --prepare"
	switch {
	case len(args) == 2 && args[0] == "--home" && args[1] != "":
		abs, err := filepath.Abs(args[1])
		if err != nil {
			return err
		}
		root, command = abs, command+" --home "+shellWord(abs)
	case len(args) != 0:
		return fmt.Errorf("unknown argument %q", args[0])
	default:
		r, err := store.DefaultRoot()
		if err != nil {
			return err
		}
		root = r
	}
	if labNeedsPerson(root) {
		const why = "a lab store lets a repository's settings turn your notes off"
		if s := selfguard.AgentSignal(os.Getenv); s != "" {
			return selfguard.Refusal(s, why, command, "written")
		}
		if err := refuseRecentIn(root, why, command, "written"); err != nil {
			return err
		}
		if err := refuseRecent(why, command, "written"); err != nil {
			return err
		}
	}
	if err := store.WriteLab(root); err != nil {
		return err
	}
	_, err := fmt.Fprintf(stdout, "rashomon measure: %s is a lab store: its hooks honour %s\n", root, hook.EnvSteerArm)
	return err
}

// labNeedsPerson reports a root only the person may mark as a lab: the store
// this process's hooks would use, there yet or not, and any path at which
// something other than an empty folder stands. A folder that cannot be listed
// is one of those.
func labNeedsPerson(root string) bool {
	if def, err := store.DefaultRoot(); err != nil || sameRoot(def, root) {
		return true
	}
	held, err := os.ReadDir(root)
	return len(held) > 0 || err != nil && !errors.Is(err, os.ErrNotExist)
}

// sameRoot reports two paths of one folder, whether or not it is there: the
// part of each that is there has its links resolved, and case is folded, as
// some file systems fold it.
func sameRoot(a, b string) bool {
	return strings.EqualFold(resolvedSoFar(a), resolvedSoFar(b))
}

// resolvedSoFar is path, absolute, with the links of its deepest parent that
// resolves followed and the rest as spelled.
func resolvedSoFar(path string) string {
	path, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if _, err := os.Lstat(path); err != nil && filepath.Dir(path) != path {
		return filepath.Join(resolvedSoFar(filepath.Dir(path)), filepath.Base(path))
	}
	return baseline.Resolve(path)
}

// measureGuardrailsUsage is the usage screen's measure guardrails entry.
const measureGuardrailsUsage = `  rashomon measure guardrails FILE
                               per lesson or note pattern, the effect and the
                               five guardrails, treated against holdout, from
                               FILE's session rows; flags a positive effect
                               that breaks one; writes nothing

`

// measureGuardrails is `rashomon measure guardrails FILE` (LEARNING.md
// section 11): a reader of one file of session rows that writes nothing.
func measureGuardrails(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return errors.New("measure guardrails needs one file of session rows")
	}
	f, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	rows, err := measure.ReadSessions(f)
	if err != nil {
		return fmt.Errorf("%s: %w", args[0], err)
	}
	return measure.Guardrails(stdout, rows)
}
