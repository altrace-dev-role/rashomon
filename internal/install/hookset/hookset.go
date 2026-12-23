// Package hookset places this program's hook entries in an agent's
// configuration file beside whatever the person and other tools keep there. It
// knows no agent: an adapter says which events it wants, how its agent writes
// an entry and where the entries sit, and this package decides whose an entry
// is, adds what is missing, and takes out only what it put in.
package hookset

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/settings"
)

// ErrSpec reports an install spec that names no program or no install id.
var ErrSpec = errors.New("hookset: an install needs a program and an install id")

// Set is one agent's hook entries.
type Set struct {
	// Agent is the word the installed command carries after --agent.
	Agent string
	// Events are the agent's own event names, in the order installed.
	Events []string
	// Entry renders the entry for an event that runs command.
	Entry func(event, command string) (json.RawMessage, error)
	// Commands are the command lines an entry runs, in order.
	Commands func(entry json.RawMessage) []string
}

// form is what an installed command line says between the program and the id.
func (s Set) form(event string) string {
	return " hook --agent " + s.Agent + " --event " + event + " " + install.Marker + " "
}

// Command is the command line installed for an event. The event is on the line
// because an agent's payload does not always name it.
func (s Set) Command(spec install.Spec, event string) string {
	return install.ShellQuote(spec.Executable) + s.form(event) + spec.InstallID
}

// idLen is the length of an install id.
const idLen = 32

// Owner is the install id an entry claims for an event, or "" for an entry
// that is not ours. The line must be the installed one from its first byte to
// its last: install.Owner, which decides that for the entries of the first
// agent, is asked about the same line in the form it knows, so there is one
// reading of what a program word and an id are.
func (s Set) Owner(entry json.RawMessage, event string) string {
	id, _ := s.owned(entry, event)
	return id
}

// owned is Owner with the command line that made the claim.
func (s Set) owned(entry json.RawMessage, event string) (id, command string) {
	for _, c := range s.Commands(entry) {
		if len(c) <= idLen {
			continue
		}
		program, ok := strings.CutSuffix(c[:len(c)-idLen], s.form(event))
		if !ok {
			continue
		}
		raw, err := json.Marshal(map[string]any{"hooks": []map[string]string{
			{"command": program + " hook " + install.Marker + " " + c[len(c)-idLen:]}}})
		if err != nil {
			continue
		}
		if id := install.Owner(raw, install.EventPreToolUse); id != "" {
			return id, c
		}
	}
	return "", ""
}

// want is the entry an install writes for an event. A spec whose entry would
// not read back as ours is refused: nothing could refresh or remove it.
func (s Set) want(spec install.Spec, event string) (json.RawMessage, error) {
	e, err := s.Entry(event, s.Command(spec, event))
	if err != nil {
		return nil, err
	}
	if spec.Executable == "" || s.Owner(e, event) != spec.InstallID || spec.InstallID == "" {
		return nil, ErrSpec
	}
	return e, nil
}

// edited reports whether an entry of ours is no longer what an install wrote:
// rendered again with the command it runs, it must be the same entry. The
// program's path is thereby left out, since a moved program is what an install
// refreshes.
func (s Set) edited(entry json.RawMessage, event string) bool {
	_, command := s.owned(entry, event)
	e, err := s.Entry(event, command)
	return err != nil || !same(e, entry)
}

func (s Set) modified(event string) error {
	return &install.ErrModified{Event: event, Detail: "it is no longer the entry an install writes"}
}

// Apply makes doc hold exactly one entry of ours per event and reports whether
// that changed it: an entry whose program moved is refreshed in place, a
// second copy is dropped, and every other entry is left as it stands. An entry
// of ours that someone edited is refused with install.ErrModified.
func (s Set) Apply(doc *settings.Document, spec install.Spec) (bool, error) {
	changed := false
	for _, event := range s.Events {
		want, err := s.want(spec, event)
		if err != nil {
			return changed, err
		}
		entries, err := doc.HookEntries(event)
		if err != nil {
			return changed, err
		}
		var out []json.RawMessage
		found, differs := false, false
		for _, e := range entries {
			if s.Owner(e, event) != spec.InstallID {
				out = append(out, e)
				continue
			}
			if s.edited(e, event) {
				return changed, s.modified(event)
			}
			if found {
				differs = true
				continue
			}
			found = true
			if same(e, want) {
				out = append(out, e)
				continue
			}
			differs = true
			out = append(out, want)
		}
		if !found {
			differs = true
			out = append(out, want)
		}
		if !differs {
			continue
		}
		if err := doc.SetHookEntries(event, out); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}

// Missing are the events with no entry that runs this install's command as an
// install writes it, in install order: what a check after an install, or a
// status line, has to name.
func (s Set) Missing(doc *settings.Document, spec install.Spec) ([]string, error) {
	var out []string
	for _, event := range s.Events {
		want, err := s.want(spec, event)
		if err != nil {
			return nil, err
		}
		entries, err := doc.HookEntries(event)
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(entries, func(e json.RawMessage) bool { return same(e, want) }) {
			out = append(out, event)
		}
	}
	return out, nil
}

// Remove takes out the entries of one install and returns how many. An event
// left with none loses its key, so an install and a removal give back the file
// there was. An entry of ours that someone edited stops it with
// install.ErrModified, unless force says to take it as it stands.
func (s Set) Remove(doc *settings.Document, spec install.Spec, force bool) (int, error) {
	total := 0
	for _, event := range s.Events {
		entries, err := doc.HookEntries(event)
		if err != nil {
			return total, err
		}
		var out []json.RawMessage
		for _, e := range entries {
			if s.Owner(e, event) != spec.InstallID || spec.InstallID == "" {
				out = append(out, e)
				continue
			}
			if !force && s.edited(e, event) {
				return total, s.modified(event)
			}
		}
		if len(out) == len(entries) {
			continue
		}
		if len(out) == 0 {
			err = doc.RemoveHookEvent(event)
		} else {
			err = doc.SetHookEntries(event, out)
		}
		if err != nil {
			return total, err
		}
		total += len(entries) - len(out)
	}
	return total, nil
}

// same reports whether two JSON values say the same thing, whatever their
// layout and the order of their keys.
func same(a, b json.RawMessage) bool {
	var va, vb any
	return json.Unmarshal(a, &va) == nil && json.Unmarshal(b, &vb) == nil && reflect.DeepEqual(va, vb)
}

// updateTries bounds how often Update starts again on a file that changed
// under it.
const updateTries = 3

// Update reads the file at path, edits it and writes it back in one rename,
// and reports whether it wrote. An edit that changed nothing writes nothing. A
// file that changed between the read and the write is read and edited again, so
// an entry the agent or another tool added meanwhile is kept.
func Update(path string, edit func(data []byte) ([]byte, bool, error)) (bool, error) {
	for try := 1; ; try++ {
		original, err := settings.ReadOriginal(path)
		if err != nil {
			return false, err
		}
		data, changed, err := edit(bytes.Clone(original))
		if err != nil || !changed {
			return false, err
		}
		err = settings.Write(path, original, data)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, settings.ErrChanged) || try == updateTries {
			return false, err
		}
	}
}

// The same three on a file's bytes, for an agent whose entries sit where
// settings.Document reads them, under hooks.<event>. Bytes that need no change
// are handed back as they came.

// ApplyTo is data with this install's entries in it.
func (s Set) ApplyTo(data []byte, spec install.Spec) ([]byte, bool, error) {
	doc, err := settings.Parse(data)
	if err != nil {
		return nil, false, err
	}
	changed, err := s.Apply(doc, spec)
	if err != nil {
		return nil, false, err
	}
	if !changed {
		return data, false, nil
	}
	return doc.Bytes(), true, nil
}

// MissingFrom are the events data has no intact entry of this install for.
func (s Set) MissingFrom(data []byte, spec install.Spec) ([]string, error) {
	doc, err := settings.Parse(data)
	if err != nil {
		return nil, err
	}
	return s.Missing(doc, spec)
}

// RemoveFrom is data without this install's entries, and how many there were.
func (s Set) RemoveFrom(data []byte, spec install.Spec, force bool) ([]byte, int, error) {
	doc, err := settings.Parse(data)
	if err != nil {
		return nil, 0, err
	}
	n, err := s.Remove(doc, spec, force)
	if err != nil {
		return nil, 0, err
	}
	if n == 0 {
		return data, 0, nil
	}
	return doc.Bytes(), n, nil
}
