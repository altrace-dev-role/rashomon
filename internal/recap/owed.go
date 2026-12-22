package recap

import (
	"cmp"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// maxOwedBlocks is how many blocks the owed lines show; the gates of the
// rest are counted on one line after them, as ruleLines counts its rest
// (card STOP-PROJECT1 R1, the PM's words of 1:58 PM 11-28, section 4). A
// merged block is one of them (the PM's word of 6:20 PM 11-28).
const maxOwedBlocks = 2

// unshown is a project's text where no head with its path fits lineColumns,
// or the path slot refuses every tail of it (the PM's word of 4:54 PM 11-28,
// row 6).
const unshown = "a project whose path this line cannot show"

// owedBlock is the gates owed in one project, or in the projects whose heads
// print the same (mergeHeads): the names its head gives them, the project's
// text after the names (place), " there" where its reasons name the project,
// and the distinct files, calls and calls not Bash's over all of them, which
// its reasons count; gates is how many owed gates it holds, projects how
// many roots.
type owedBlock struct {
	root     string
	names    []string
	place    string
	there    string
	files    []string
	calls    []int64
	tools    []int64
	gates    int
	projects int
}

// valueOwed is the owed lines on the value line: only where a block names a
// project other than the turn's own, and then every block, so the counts add
// up (the PM's word of 4:54 PM 11-28, row 4). The turn's own project is the
// snapshot's root. With none, a record that names no project (R4), no block
// is another project's; a gate with no root ("", every change) names none.
func valueOwed(v verify.StopView) string {
	if !owedPrints(v) {
		return ""
	}
	return owedLines(v)
}

// owedPrints is whether the value line prints the owed lines (valueOwed): a
// block names a project other than the turn's own. The red row's list of
// other failed checks reads it to leave out the gates those lines name.
func owedPrints(v verify.StopView) bool {
	own := v.Snap.ProjectRoot
	other := func(row verify.OwedGate) bool {
		return row.Root != "" && row.Root != own && len(row.Files)+len(row.Calls) > 0
	}
	return own != "" && slices.ContainsFunc(v.Owed, other)
}

// owedLines is the blocks of v's owed gates (verify.StopView.Owed; card
// STOP-PROJECT1 R1, the PM's words of 1:58 PM, 3:23 PM, 4:54 PM and 6:20 PM
// 11-28): per project, a head naming the gates owed there as the lead names
// them, then its counts, files first; the lead's gate's block first, then by
// gate id; at most maxOwedBlocks, then one line counting the gates of the
// rest. A gate with neither count takes no block and is not counted. "" for
// none. The done flag prints it after doneRead, so over the window it reads.
func owedLines(v verify.StopView) string {
	var b strings.Builder
	rest := 0
	for pos, block := range owedBlocks(v) {
		if pos >= maxOwedBlocks {
			rest += block.gates
			continue
		}
		b.WriteString(block.head() + "\n" + block.reasons())
	}
	if rest > 0 {
		b.WriteString(continuation() + "and " + strconv.Itoa(rest) + " more " + noun(rest, "check is", "checks are") + " owed\n")
	}
	return b.String()
}

// owedBlocks is owedLines' blocks: v's owed gates in owedOrder, one block
// per root in the order its first gate comes, each name once, then each
// block's place (setPlace), and then the blocks whose heads print the same
// merged (mergeHeads).
func owedBlocks(v verify.StopView) []owedBlock {
	t := turnGates(v)
	var blocks []owedBlock
	at := map[string]int{}
	for _, row := range owedOrder(v) {
		gate := gateByID(v.Snap.Gates, row.Gate)
		if gate == nil || len(row.Files)+len(row.Calls) == 0 {
			continue
		}
		pos, ok := at[row.Root]
		if !ok {
			pos = len(blocks)
			at[row.Root] = pos
			blocks = append(blocks, owedBlock{root: row.Root, projects: 1})
		}
		block := &blocks[pos]
		if name := t.name(gate); !slices.Contains(block.names, name) {
			block.names = append(block.names, name)
		}
		block.gates++
		block.files = append(block.files, row.Files...)
		block.calls = append(block.calls, row.Calls...)
		block.tools = append(block.tools, row.Tools...)
	}
	home, _ := os.UserHomeDir() // "" where it is not known: no "~/"
	for pos := range blocks {
		blocks[pos].setPlace(v.Snap.ProjectRoot, home)
	}
	return mergeHeads(blocks)
}

// owedOrder is v's owed gates, the lead's gate first, whether or not the
// lead's words name it, then by gate id, as a claim's verdict orders them
// (mapGates; the PM's words of 3:23 PM and 4:54 PM 11-28, items 0 and 7). A
// copy: the slice is the view's.
func owedOrder(v verify.StopView) []verify.OwedGate {
	lead := leadGate(v)
	rank := func(id string) int {
		if id == lead {
			return 0
		}
		return 1
	}
	rows := slices.Clone(v.Owed)
	slices.SortFunc(rows, func(left, right verify.OwedGate) int {
		return cmp.Or(cmp.Compare(rank(left.Gate), rank(right.Gate)), strings.Compare(left.Gate, right.Gate))
	})
	return rows
}

// leadGate is the id of the gate the lead's sentence leads with, as
// rowSentence picks it: the first turn gate in the row's state, on the red
// row the one of the best kind (leadRed, row T85), an unverified row's stale
// gate else its absent one; "" on a row that leads with none.
func leadGate(v verify.StopView) string {
	t := turnGates(v)
	var gate *verify.GateState
	switch v.Summary.Row {
	case verify.RowUnknown:
		gate = t.first(verify.Unknown)
	case verify.RowRed:
		gate = t.leadRed()
	case verify.RowMasked:
		gate = t.first(verify.MaskedInconclusive)
	case verify.RowBackgrounded:
		gate = t.first(verify.Backgrounded)
	case verify.RowUnverified:
		if gate = t.first(verify.Stale); gate == nil {
			gate = t.first(verify.Absent)
		}
	}
	if gate == nil {
		return ""
	}
	return gate.Gate
}

// gateByID is the gate of gates whose id is id, nil for none.
func gateByID(gates []verify.GateState, id string) *verify.GateState {
	for pos := range gates {
		if gates[pos].Gate == id {
			return &gates[pos]
		}
	}
	return nil
}

// lead is the block's head up to its place: its names, as a list in words,
// and the verb they take.
func (b *owedBlock) lead() string {
	return continuation() + joinNames(b.names) + noun(len(b.names), " is owed", " are owed")
}

// head is the block's first line, without its newline.
func (b *owedBlock) head() string { return b.lead() + " " + b.place + ":" }

// setPlace sets the block's place and whether its reasons say "there": "for
// every change" for a gate with no root on a turn whose project is known
// (O4), "in the folder Claude Code is in" where the record names no project
// (R4), both without "there", since neither names one project; else "in "
// and the root's text (projectText).
func (b *owedBlock) setPlace(own, home string) {
	switch {
	case b.root == "" && own != "":
		b.place = "for every change"
	case b.root == "":
		b.place = "in the folder Claude Code is in"
	default:
		b.place, b.there = "in "+projectText(b.root, home, b.lead()+" in "), " there"
	}
}

// projectText is root as a head prints it after lead: "~/" and the rest
// under home, as the consent screen writes the binary's path
// (plugin_consent.go), else the path whole, in the slot's quote; where that
// passes lineColumns, ".../" and the longest tail of whole segments that
// fits. Each part printed passes the path slot (slot.Path), and the fit
// counts the quotes and the head's ":". unshown where no tail both passes
// and fits. A head whose names alone pass lineColumns prints whole (D86).
func projectText(root, home, lead string) string {
	for _, text := range pathForms(root, home) {
		if columns(lead+text+":") <= lineColumns {
			return text
		}
	}
	return unshown
}

// pathForms is root's texts, longest first, the ladder projectText fits and
// the value line names another repository by (gateSet.place, fitted): "~/" and
// the rest under home, else the path whole, in the slot's quote, then ".../"
// and each shorter tail of whole segments; only the tails the path slot admits
// (slot.Path). nil where it admits none.
func pathForms(root, home string) []string {
	prefix, rest := "", root
	switch {
	case home != "" && strings.HasPrefix(root, home+"/"):
		prefix, rest = "~/", root[len(home)+1:]
	case strings.HasPrefix(root, "/"):
		prefix, rest = "/", root[1:]
	}
	var forms []string
	segments := strings.Split(rest, "/")
	for cut := range segments {
		tail := strings.Join(segments[cut:], "/")
		if slot.Path(tail).Validate() != nil {
			continue
		}
		if cut == 0 {
			forms = append(forms, "'"+prefix+tail+"'")
		} else {
			forms = append(forms, "'.../"+tail+"'")
		}
	}
	return forms
}

// mergeHeads merges the blocks whose heads print the same into the first of
// them, whose head then names how many projects it holds, "in N projects
// whose paths this line cannot show", and whose reasons count each distinct
// file and call over all of them, never the sum of their counts: two roots
// can nest, and a file under both is one file (the PM's word and condition
// of 6:20 PM 11-28, row 6 (c)). Heads that differ print as their own blocks.
// Keyed by each block's head before any merge, so a third block with that
// head finds the first.
func mergeHeads(blocks []owedBlock) []owedBlock {
	var merged []owedBlock
	at := map[string]int{}
	for _, block := range blocks {
		head := block.head()
		pos, ok := at[head]
		if !ok {
			at[head] = len(merged)
			merged = append(merged, block)
			continue
		}
		into := &merged[pos]
		into.projects++
		into.gates += block.gates
		into.files = append(into.files, block.files...)
		into.calls = append(into.calls, block.calls...)
		into.tools = append(into.tools, block.tools...)
		into.place = "in " + strconv.Itoa(into.projects) + " projects whose paths this line cannot show"
	}
	for pos := range merged {
		block := &merged[pos]
		block.files, block.calls, block.tools = distinct(block.files), distinct(block.calls), distinct(block.tools)
	}
	return merged
}

// distinct is list sorted with each value once, in place.
func distinct[T cmp.Ordered](list []T) []T {
	slices.Sort(list)
	return slices.Compact(list)
}

// reasons is the block's counts under its head, files first, each on its own
// line: the distinct files its named writes changed, then the distinct calls
// that may have written files the record cannot name, "Bash command" where
// each is Bash's, else "tool call" (O2), which is true of every call.
func (b *owedBlock) reasons() string {
	lead := continuation() + "  "
	s := ""
	if n := len(b.files); n > 0 {
		s += lead + strconv.Itoa(n) + noun(n, " file", " files") + " changed" + b.there + "\n"
	}
	if n := len(b.calls); n > 0 {
		kind := " Bash command"
		if len(b.tools) > 0 {
			kind = " tool call"
		}
		s += lead + strconv.Itoa(n) + kind + noun(n, "", "s") + b.there +
			noun(n, " may have written a file it does not name", " may have written files they do not name") + "\n"
	}
	return s
}
