package main

import (
	"io"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The guarded commands' second check (Technical spec 7.2.4). Each command
// reads selfguard.AgentSignal first and calls one of these straight after, in
// the words of its first refusal, so an agent that cleared its variables is
// still refused while the store holds a recent call that names rashomon.

// refuseRecent is the refusal of command when a call naming rashomon was
// recorded within selfguard.RecentWindow, and nil when none was. A store root
// that does not resolve refuses nothing here; the command reports it.
func refuseRecent(why, command, nothing string) error {
	root, err := store.DefaultRoot()
	if err != nil {
		return nil
	}
	return refuseRecentIn(root, why, command, nothing)
}

// refuseRecentIn is refuseRecent for the store at root. The verb it looks for
// is command's first word.
func refuseRecentIn(root, why, command, nothing string) error {
	verb, _, _ := strings.Cut(command, " ")
	signal := selfguard.RecentDeclarationSignal(root, verb, time.Now())
	if signal == "" {
		return nil
	}
	return selfguard.Refusal(signal, why, command, nothing)
}

// personsRoot is store.DefaultRoot for a command that is the person's alone:
// the root, or refuseRecent's refusal.
func personsRoot(why, command, nothing string) (string, error) {
	root, err := store.DefaultRoot()
	if err != nil {
		return "", err
	}
	return root, refuseRecentIn(root, why, command, nothing)
}

// refuseRecentScreen is refuseRecent for askConsent, which prints the screen
// its refusal speaks of first.
func refuseRecentScreen(verb string, screen []byte, stdout io.Writer) error {
	refusal := refuseRecent("the screen above is yours to agree to", verb, "written"+refusalLeaves(verb))
	if refusal == nil {
		return nil
	}
	if _, err := stdout.Write(screen); err != nil {
		return err
	}
	return refusal
}
