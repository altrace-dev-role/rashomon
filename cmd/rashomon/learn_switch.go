package main

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The learner's switch (HD10): `rashomon learn off|on`, for the person or for
// one project, in config.json's learn_user and learn_projects. Off, no lesson
// reaches the agent and no verb adds, labels or rewords one; what is kept
// stays, and the verbs that only read it still do. An approval stands through
// off and on: neither writes the ledger.
//
// learn_projects is keyed by the checkout (baseline.Key), as steer_projects
// is, and not by the origin that names the ledger (learn.ProjectDir): `learn
// off --project` in one clone stops learning there and leaves the others on,
// and a key an older build wrote still holds. By the origin it would match
// nothing, and read as on.

// learnOff is whether the learner is off for project in the store at root. A
// config.json that does not read is off, as it is for the notes.
func learnOff(root, project string) bool {
	c, err := store.ReadConfig(root)
	return err != nil || c.LearnOffFor(project)
}

// cmdLearnSwitch is `rashomon learn off|on [--user|--project]`.
func cmdLearnSwitch(off bool, args []string, stdout io.Writer) error {
	project, rest, err := switchScope(args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return fmt.Errorf("unknown argument %q", rest[0])
	}
	return learnSet(stdout, off, project)
}

// learnSet writes the scope's key under the config lock. It is refused in an
// agent session as steerSet is, so the agent cannot stop the lessons a person
// approved for it, nor start what they stopped.
func learnSet(stdout io.Writer, off, project bool) error {
	const why = "the learn switch sets which lessons your agent is given"
	command := "learn " + steerVerb(off, project)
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
	key, err := projectKey()
	if err != nil {
		return err
	}
	c, err := store.UpdateConfig(st.Root(), learnChange(off, project, key))
	if errors.Is(err, store.ErrConfigUnreadable) {
		return unreadableConfigText(st.Root(), err)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, learnLine(c, key))
	return err
}

// learnChange is the scope's key set by `learn off|on`; on is an absent key.
func learnChange(off, project bool, key string) func(*store.Config) {
	return func(c *store.Config) {
		switch {
		case project && off:
			if c.LearnProjects == nil {
				c.LearnProjects = map[string]string{}
			}
			c.LearnProjects[key] = store.SwitchOff
		case project:
			delete(c.LearnProjects, key)
		case off:
			c.LearnUser = store.SwitchOff
		default:
			c.LearnUser = ""
		}
	}
}

// learnLine is the state in a line: the effective switch, then each scope's.
func learnLine(c store.Config, key string) string {
	word := func(off bool) string {
		if off {
			return store.SwitchOff
		}
		return store.SwitchOn
	}
	own := store.Config{LearnProjects: c.LearnProjects}
	return fmt.Sprintf("learn: %s (you: %s; this project: %s, %s)",
		word(c.LearnOffFor(key)), word(c.LearnOffUser()), word(own.LearnOffFor(key)), safeText(key))
}

// learnHere is the working directory's project and the switches it reads,
// from the config file alone: no store is opened, and none is made.
func learnHere() (c store.Config, key string, err error) {
	root, err := store.DefaultRoot()
	if err != nil {
		return c, "", err
	}
	if key, err = projectKey(); err != nil {
		return c, "", err
	}
	c, err = store.ReadConfig(root)
	return c, key, err
}

// learnOffNote is the line a verb that only reads opens with while the
// learner is off here, "" while it is on.
func learnOffNote() string {
	c, key, err := learnHere()
	switch {
	case errors.Is(err, store.ErrConfigUnreadable):
		return fmt.Sprintf("learn: off (config.json is unreadable: %s)\n", safeText(store.ConfigReason(err)))
	case err != nil || !c.LearnOffFor(key):
		return ""
	}
	return learnLine(c, key) + "\n"
}

// refuseLearnOff is the refusal of a verb that adds to or changes what is
// learned while the learner is off here, nil while it is on. It names what
// `learn on` alone does not lift: a project's own switch, and a config.json
// that does not read.
func refuseLearnOff() error {
	const off = "learning is off; run rashomon learn on to re-enable"
	c, key, err := learnHere()
	switch {
	case errors.Is(err, store.ErrConfigUnreadable):
		return fmt.Errorf("%s, once config.json reads: %s", off, safeText(store.ConfigReason(err)))
	case err != nil:
		return err
	case !c.LearnOffFor(key):
		return nil
	case !c.LearnOffUser():
		return errors.New(off + " (it is off for this project: add --project)")
	}
	return errors.New(off)
}
