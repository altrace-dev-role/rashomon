package report

import "strings"

// redactAutosteer digests the places a trusted spec's gate id reaches the
// autosteer block: each gate's name and git-ignored line, the Stop's state
// sentence (which spells the names of the gates it speaks of), a finding's
// gate slot, and a check's gate key and reason. A gate id's charset admits a
// hostname (deploy.corp.example), so under --redact none survives; the
// sentence and that line are digested whole, since each is prose built from
// those names. A delivered note's declared lesson ids are an owner's words too
// (redactNotes). Row, kind, state,
// pattern ids, titles and every seq stay. The unredacted report keeps the owner's own word. The
// gates and the stop are rebuilt, for the reason redactLinks gives.
func redactAutosteer(a *Autosteer, key []byte) *Autosteer {
	if a == nil {
		return nil
	}
	out := *a
	out.Gates = make([]AutosteerGate, 0, len(a.Gates))
	for _, g := range a.Gates {
		g.Name = redactWord(g.Name, key)
		// The git-ignored line names the gate quoted and its files bare, and a
		// file's name can hold the id, so no replace of the name reaches every
		// place the id stands.
		g.GitIgnoredChanges = redactWord(g.GitIgnoredChanges, key)
		out.Gates = append(out.Gates, g)
	}
	out.Delivered = redactNotes(a.Delivered, key)
	// A finding's gate is the steer line's gate slot: the program word, or a
	// spec gate's bare id. Digested whole, since the slot cannot say which.
	out.Findings = make([]AutosteerFinding, 0, len(a.Findings))
	for _, f := range a.Findings {
		f.Gate = redactWord(f.Gate, key)
		out.Findings = append(out.Findings, f)
	}
	// A check's gate is a declared gate's key (spec:<id>), and its reason
	// spells that key ("no green run of spec:<id> since the last edit"); the
	// reason keeps its words and loses only the key.
	out.Checks = make([]AutosteerCheck, 0, len(a.Checks))
	for _, c := range a.Checks {
		if c.Gate != "" {
			c.Reason = strings.ReplaceAll(c.Reason, c.Gate, redactGateKey(c.Gate, key))
			c.Gate = redactGateKey(c.Gate, key)
		}
		out.Checks = append(out.Checks, c)
	}
	if a.Stop != nil {
		st := *a.Stop
		// The activity row reads the not-kept clause, which the digest below
		// hides, so the fact is kept first (ruling 214 3(a)).
		st.notKept = a.Stop.lineNotKept()
		st.Sentence = redactWord(st.Sentence, key)
		st.ReadNow = redactWord(st.ReadNow, key)
		out.Stop = &st
	}
	// A repository's name is the last element of a project root, which a
	// person names and which can hold a host; "" keeps the box's own words.
	if a.Repos != nil {
		rs := *a.Repos
		rs.List = make([]AutosteerRepo, 0, len(a.Repos.List))
		for _, x := range a.Repos.List {
			if x.Name != "" {
				x.Name = redactWord(x.Name, key)
			}
			rs.List = append(rs.List, x)
		}
		out.Repos = &rs
	}
	return &out
}

// redactNotes is notes with each declared lesson's id digested. The id is the
// one a person gave a row of the repository's .rashomon folder, whose charset
// admits a hostname as a gate id's does, and the Lessons row prints it
// (ovDeclared). One id digests to one word, so the row counts the distinct
// lessons as it did. A learned lesson's id is counted and never printed, and
// stays. The notes and each one's ids are rebuilt, for the reason redactLinks
// gives; a nil list stays nil, which the JSON form tells from an empty one.
func redactNotes(notes []AutosteerNote, key []byte) []AutosteerNote {
	if notes == nil {
		return nil
	}
	out := make([]AutosteerNote, 0, len(notes))
	for _, n := range notes {
		if len(n.Declared) > 0 {
			ids := make([]string, 0, len(n.Declared))
			for _, id := range n.Declared {
				ids = append(ids, redactWord(id, key))
			}
			n.Declared = ids
		}
		out = append(out, n)
	}
	return out
}

// redactGateKey digests the owner's word in a gate key. "spec:<id>" keeps its
// prefix and digests the id; "learned:..." and "ci:..." keys name a program
// family and a command's index, never an owner's word, and stay; any other
// key is not one the program mints, so it is digested whole.
func redactGateKey(k string, key []byte) string {
	if id, ok := strings.CutPrefix(k, "spec:"); ok {
		return "spec:" + redactWord(id, key)
	}
	if strings.HasPrefix(k, "learned:") || strings.HasPrefix(k, "ci:") {
		return k
	}
	return redactWord(k, key)
}

// redactWord is redactHost without the kept suffix: a gate id or a sentence is
// not a host, so the tail after its last dot is part of the name, not a TLD.
func redactWord(w string, key []byte) string { return redactPath(w, key) }
