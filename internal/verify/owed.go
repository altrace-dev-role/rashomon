package verify

import (
	"slices"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// OwedGate is a gate of the Stop's turn that a claim reads other than green,
// and what its project holds over the window a line reads (card
// STOP-PROJECT1 R1): the gate's id (GateState.Gate); the project whose files
// it covers, "" for every file (GateState.root, which recap cannot read);
// each file a relevant named write the root covers changed, by fileKey, as
// countIn's PathsWritten keys them; each call the root covers (coversCall)
// that may have written files the record cannot name (c.unnamed), by its
// declaration's seq, as countIn's PossibleWrites counts them; and, of those
// calls, each whose tool is not Bash or whose declaration the record does not
// hold. Each list is distinct and sorted, so recap can count two projects'
// lists as one, each file and call once (the PM's condition of 6:20 PM
// 11-28: two roots can nest, and a file under both is one file). Not a key,
// and never kept: a StopView is built at each Stop and each replay.
type OwedGate struct {
	Gate  string
	Root  string
	Files []string
	Calls []int64
	Tools []int64
}

// owedGates is the owed gates of snap over window, in snapshot order: each
// required gate on the turn (offTurn, card F2) that a claim reads other than
// green (claimState), the gates RequiredNotGreen reads on the turn, so the
// blocks recap prints name the gates that keep the done mark off. at is the
// point, as withCalls reads it. Nil on an incomplete recording, whose counts
// are not per gate (gateRoots; the PM's yes of 4:54 PM 11-28, item 5).
// O(G x (W + U + D)) for G owed gates over the writes, the unnamed writes and
// the declarations, and one withCalls pass where a gate is owed.
func owedGates(run *store.Run, counted classified, snap *Snapshot, window map[int64]bool, at int64) []OwedGate {
	if snap.Recording != Complete {
		return nil
	}
	var owed []OwedGate
	var owner map[int64]int64
	for pos := range snap.Gates {
		if gate := &snap.Gates[pos]; gate.Required && !gate.offTurn && claimState(gate) != Green {
			if owner == nil {
				owner = withCalls(run, window, at)
			}
			calls, tools := rootCalls(run, counted, window, gate.root, owner)
			owed = append(owed, OwedGate{Gate: gate.Gate, Root: gate.root, Files: rootFiles(counted, window, gate.root), Calls: calls, Tools: tools})
		}
	}
	return owed
}

// rootFiles is each file a relevant named write in window that root covers
// changed (covers), by fileKey, distinct and sorted: countIn's PathsWritten
// for the one root.
func rootFiles(counted classified, window map[int64]bool, root string) []string {
	var files []string
	for pos := range counted.writes {
		if named := &counted.writes[pos]; named.Path != nil && Relevant(named.Class) && window[named.Seq] && covers(root, named) {
			files = append(files, named.fileKey())
		}
	}
	slices.Sort(files)
	return slices.Compact(files)
}

// rootCalls is each call, by its declaration's seq, of a write in window that
// names no path (c.unnamed) where root covers the call (coversCall), distinct
// and sorted: countIn's PossibleWrites for the one root, so a call the pass
// over the declarations does not find stays (fail closed). tools is those of
// them whose tool is not Bash, a call with no declaration among them: "tool
// call" is true of every call, "Bash command" only of Bash's.
func rootCalls(run *store.Run, counted classified, window map[int64]bool, root string, owner map[int64]int64) (calls, tools []int64) {
	held := map[int64]bool{}
	for _, seq := range counted.unnamed {
		if window[seq] {
			held[callOf(seq, owner)] = true
		}
	}
	tool := map[int64]string{}
	for pos := range run.Declarations {
		if decl := &run.Declarations[pos]; held[decl.Seq] {
			if coversCall(root, decl) {
				tool[decl.Seq] = decl.ToolName
			} else {
				delete(held, decl.Seq)
			}
		}
	}
	for call := range held {
		calls = append(calls, call)
		if tool[call] != "Bash" {
			tools = append(tools, call)
		}
	}
	slices.Sort(calls)
	slices.Sort(tools)
	return calls, tools
}
