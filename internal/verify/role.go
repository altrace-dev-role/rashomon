package verify

// Role is what a stored gate row says about its root at the point (step 1,
// design A1 as split on 12-02: "on the turn" is its own question, asked
// beside it by the live readers). It is a function of the row's own fields
// and of one fact about its set: whether a required row stands at its root
// (owedAt). The Stop, the checkpoint's replay and the next session's reader
// (receipt/previous.go) read the same rows, so they derive one answer.
type Role uint8

const (
	// RoleSilent: evidence that says nothing. A row that is not required
	// and that a later covered write made stale, or that never ran, or a
	// run that did not fail where a required row stands at its root: it
	// owes nothing and covers no write (director rule 3; ruling 17).
	RoleSilent Role = iota
	// RoleOwed: the row is required (spec, inference or history). History
	// decides this answer and no other.
	RoleOwed
	// RoleEvidence: evidence that counts. A row that is not required whose
	// last run follows the last covered write at its root, and that failed
	// or stands where nothing owed does. A failed run with no covered write
	// after it is always read; the required bit decides what is owed and
	// never whether such a red is read (the director, 3:46 PM and 7:33 PM
	// 12-02).
	RoleEvidence
)

// counts reports whether r covers the writes at its row's root: owed or
// evidence. A counted write that no counting row covers makes an entry of
// the written field, and one that a counting row covers makes none.
func (r Role) counts() bool {
	return r == RoleOwed || r == RoleEvidence
}

// role is g's Role; owedHere is whether a required row stands at g's root
// (owedAt). A row that is not required counts where no covered write
// follows its last run, read as the gate table reads it (gateTable,
// gates.go, first match wins), and, unless it failed, only where owedHere
// is false: "other evidence counts when it failed with no write after it,
// or where nothing owed stands in its repository" (ruling 17), and "a
// masked, backgrounded or unknown run of a check nobody owes ... is that
// repository's state only where nothing owed stands there" (the director's
// rule 3, 3:46 PM 12-02). The stored flag reads "owed, or evidence that
// counts" (ruling 18).
//   - red counts unless its reason is red_then_writes (redReason), whatever
//     stands beside it;
//   - green counts: a write after the green run makes the row stale unless
//     the check by file state cleared it (stateClears), and a cleared write
//     is covered, so the seqs are not read;
//   - masked counts: a masked run with a covered write after it is stale
//     before it is masked (maskedThenWritten);
//   - backgrounded and unknown match before the table looks at writes, so
//     they count only where the row's last covered write (LastWriteSeq, the
//     last of f.counted) is not after its last run;
//   - stale and absent say nothing.
func role(g *CheckpointGate, owedHere bool) Role {
	if g.Required {
		return RoleOwed
	}
	if g.State == Red {
		if g.Reason == RedThenWrites {
			return RoleSilent
		}
		return RoleEvidence
	}
	if owedHere {
		return RoleSilent
	}
	switch g.State {
	case Green, MaskedInconclusive:
		return RoleEvidence
	case Backgrounded, Unknown:
		if writtenAfterRun(g) {
			return RoleSilent
		}
		return RoleEvidence
	}
	return RoleSilent
}

// owedRoots is the root of each required row of gates: where something
// owed stands (owedAt).
func owedRoots(gates []GateState) []string {
	var roots []string
	for i := range gates {
		if gates[i].Required {
			roots = append(roots, gates[i].root)
		}
	}
	return roots
}

// owedAt reports whether a required row of owed stands at root: its root
// is "" (it covers every write), root itself, or a directory root lies
// under, the relation covers reads between a write's project and a gate's
// root. A row whose own root is "" lies in no one repository, so only a
// required row that covers every write stands there. At record scope v4
// every root is "" (CheckpointGate.ProjectRoot), so any required row
// stands at every row.
func owedAt(owed []string, root string) bool {
	r := slashed(root)
	for _, o := range owed {
		if o == "" {
			return true
		}
		if r == "" {
			continue
		}
		o = slashed(o)
		if _, in := under(r, o); in || r == o {
			return true
		}
	}
	return false
}

// writtenAfterRun reports whether g's last covered write follows its last
// run, or g has a covered write and no run.
func writtenAfterRun(g *CheckpointGate) bool {
	return g.LastWriteSeq != nil && (g.LastRunSeq == nil || *g.LastWriteSeq > *g.LastRunSeq)
}

// countingNotGreen reports whether a live row role counts (owed or
// evidence) is not green: the half of the flag's repair that reads rows
// (recordGreenOf). A required row that is not green already holds the flag
// false (allGreen); this adds the evidence rows, a failed run that is not
// required among them, which before step 1 never held it (the director's
// 7:33 PM 12-02 item 1). A row role leaves silent holds nothing here: its
// covered write, where it has one, is in the field instead (writtenOf); nor
// does a row quietOff leaves out, which owes nothing where no call of the
// turn ran, or beside a write of the turn (projects, the turn's; nil leaves
// none out; wrote, turnWrote's). owed is read over every row, so leaving one
// out moves no other row's role.
func countingNotGreen(gates []GateState, projects []string, wrote bool) bool {
	owed := owedRoots(gates)
	for i := range gates {
		if g := &gates[i]; g.State != Green && !quietOff(g, projects, wrote) && gateRole(g, owed).counts() {
			return true
		}
	}
	return false
}

// quietOff reports whether the stored flag leaves g out (ruling 190 item 4,
// ledger B2064): a row that owes nothing (owesNothing: absent, never run, no
// write it covers and none it cannot see) in a project no call of the turn
// ran in (touches, as markTurn reads it). Such a row held the flag false
// twice, here and in allGreen, beside a verified line (T13: the start
// repository's inferred gate, the turn's edit and pass in another). On the
// turn it is also left out where the turn wrote (wrote, turnWrote's): a row
// that owes nothing has no relevant write at its root (absentState counts
// only Relevant classes) and no unnamed write anywhere at or before the
// point (absentState counts every one against every absent row), so every
// write of the turn it could owe a check for lies in another repository, and
// the row neither holds the flag nor reads "not run after" an edit that is
// not its own (row T89, ruling 197 item 5, ruling 201 item 4; markTurn reads
// the same predicate). A turn whose only write at the row's root is a file
// no check is owed for (docs, CI, generated) leaves the row out too. A turn that
// wrote nothing keeps such a row on the flag, as before: a read-only turn at
// home keeps today's flag. projects nil, a turn whose projects are not known
// or a reader with no turn, leaves no row out (touches is true, and wrote
// counts only beside known projects), so the flag fails closed. Read on a
// complete recording only: settle sets the flag false on any other first.
func quietOff(g *GateState, projects []string, wrote bool) bool {
	return owesNothing(g) && (!touches(projects, g.root) || wrote && projects != nil)
}
