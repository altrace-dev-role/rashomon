package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// editMarksUsage is the usage screen's lines for the edit-marks verb.
const editMarksUsage = `  rashomon edit-marks [on|off] [--user]
                               say whether an edit that moves a test, a skip,
                               an assertion or a suppression is marked in the
                               record, by ids and counts and never its text
                               (off unless set on), or set it for you, in
                               every project; it has no switch per project

`

// errNoProjectMarks is the refusal of --project: config.json holds one
// edit_marks for the person and none by project (store.Config.EditMarks), and
// the hooks read that one, so a project's switch would be a promise nothing
// keeps.
var errNoProjectMarks = errors.New("edit marks have no switch per project: `rashomon edit-marks on|off` sets them for you, in every project")

// editMarksLine is the state in a line, as the hooks read it: on is exactly
// "on" (EditMarksOn), and a switch the person set to anything else is told
// apart from the default.
func editMarksLine(c store.Config) string {
	switch {
	case c.EditMarksOn():
		return "edit-marks: on (set by you, for every project)"
	case c.EditMarksSwitchedOff():
		return "edit-marks: off (set by you, for every project)"
	}
	return "edit-marks: off (the default; no switch is set)"
}

// cmdEditMarks is `rashomon edit-marks [on|off] [--user]`: with no on or off it
// says the switch's state and writes nothing; with one it writes config.json's
// edit_marks, which the hooks read at the next call.
func cmdEditMarks(args []string, stdout io.Writer) error {
	project, words, err := switchScope(args)
	if err != nil {
		return err
	}
	for i, a := range words {
		if i > 0 || a != store.SwitchOn && a != store.SwitchOff {
			return fmt.Errorf("unknown argument %q", a)
		}
	}
	if project {
		return errNoProjectMarks
	}
	if len(words) == 0 {
		return editMarksState(stdout)
	}
	return editMarksSet(stdout, words[0])
}

// editMarksState prints the switch. A config.json that does not read keeps no
// mark (hook.fillEditMarks), so it is off, and the line says why.
func editMarksState(stdout io.Writer) error {
	st, err := openStoreForRead()
	if errors.Is(err, store.ErrNoStore) {
		_, err = fmt.Fprintln(stdout, "edit-marks: off (nothing has been recorded here, so no switch is set)")
		return err
	}
	if err != nil {
		return err
	}
	c, err := store.ReadConfig(st.Root())
	if errors.Is(err, store.ErrConfigUnreadable) {
		_, err = fmt.Fprintf(stdout, "edit-marks: off (config.json is unreadable: %s; fix or delete %s)\n",
			safeText(store.ConfigReason(err)), safeText(filepath.Join(st.Root(), store.FileConfig)))
		return err
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, editMarksLine(c))
	return err
}

// editMarksSet writes the switch under the config lock. It is refused in an
// agent session as steerSet is: the marks say that a test was removed or a skip
// added, and the agent whose edits they mark must not be able to stop them.
// Off is written and not cleared, so a record made after it says switched_off
// where a mark would have been kept.
func editMarksSet(stdout io.Writer, to string) error {
	const why = "the edit-marks switch sets what is recorded of your agent's edits"
	command := "edit-marks " + to
	if s := selfguard.AgentSignal(os.Getenv); s != "" {
		return selfguard.Refusal(s, why, command, "written")
	}
	if err := refuseRecent(why, command, "written"); err != nil {
		return err
	}
	st, err := openStoreForRead()
	if errors.Is(err, store.ErrNoStore) {
		return errors.New("nothing has been recorded here yet, so there is no store to hold the switch")
	}
	if err != nil {
		return err
	}
	c, err := store.UpdateConfig(st.Root(), func(c *store.Config) { c.EditMarks = to })
	if errors.Is(err, store.ErrConfigUnreadable) {
		return unreadableConfigText(st.Root(), err)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, editMarksLine(c))
	return err
}
