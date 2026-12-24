package verify

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The forbid_code kind (card EDITMARKS-WIRE1): the post counts a rule's
// pattern in the text a file tool's input holds, in memory, and keeps only
// the answer. No type here that leaves the call holds a byte of the text or
// of a match: a rule that matched leaves its id and its file's digest
// (RuleHit), and so does one that was read and did not.

// maxCodeScanBytes bounds the tool input the post reads code from. An input
// over it is not read at all, never read in part: the write then keeps the
// verdict of one whose content was not read, not a clear.
const maxCodeScanBytes = 256 << 10

// codeEdit is one replacement of a call, held for the call only: the text it
// took out ("" for a Write, whose input does not hold the file it replaces)
// and the text it put in.
type codeEdit struct{ from, to string }

// codeKeysOnce holds the key sets of an input and of one edit of a
// MultiEdit, built on the first read and never at init (RES-2).
var codeKeysOnce struct {
	sync.Once
	input, edit *jsonscan.KeySet
}

// The slots of the key sets' spans; an edit's are the first two.
const (
	codeOld = iota
	codeNew
	codeContent
	codeEdits
	codeSlots
)

func codeKeys() (input, edit *jsonscan.KeySet) {
	codeKeysOnce.Do(func() {
		codeKeysOnce.input = jsonscan.NewKeySet("old_string", "new_string", "content", "edits")
		codeKeysOnce.edit = jsonscan.NewKeySet("old_string", "new_string")
	})
	return codeKeysOnce.input, codeKeysOnce.edit
}

// codeOf is the edits of one Edit, MultiEdit or Write call whose tool_input
// is input, valid JSON as a read payload's is, and false for any other tool,
// an input over maxCodeScanBytes, and one that lacks the text its tool
// writes. False is "not read": the caller records nothing.
func codeOf(tool string, input []byte) ([]codeEdit, bool) {
	if len(input) == 0 || len(input) > maxCodeScanBytes {
		return nil, false
	}
	keys, editKeys := codeKeys()
	var s [codeSlots]jsonscan.Span
	if jsonscan.Field(input, jsonscan.ValueSpan(input), keys, s[:]) != nil {
		return nil, false
	}
	switch tool {
	case "Edit":
		e, ok := codePair(input, s[codeOld], s[codeNew])
		return []codeEdit{e}, ok
	case "Write":
		e, ok := codePair(input, jsonscan.Span{}, s[codeContent])
		return []codeEdit{e}, ok
	case "MultiEdit":
		if s[codeEdits].Kind != jsonscan.Array {
			return nil, false
		}
		var out []codeEdit
		readable := true
		err := jsonscan.Elements(input, s[codeEdits], func(el jsonscan.Span) bool {
			var pair [2]jsonscan.Span
			var e codeEdit
			if readable = jsonscan.Field(input, el, editKeys, pair[:]) == nil; readable {
				e, readable = codePair(input, pair[codeOld], pair[codeNew])
			}
			out = append(out, e)
			return readable
		})
		return out, err == nil && readable && len(out) > 0
	}
	return nil, false
}

// codePair decodes one replacement. The new text must be a string; an absent
// or null old text is empty, and any other kind is an edit no tool makes.
func codePair(input []byte, from, to jsonscan.Span) (codeEdit, bool) {
	var e codeEdit
	var err error
	if to.Kind != jsonscan.String {
		return e, false
	}
	if from.Kind == jsonscan.String {
		if e.from, err = jsonscan.DecodeString(input, from); err != nil {
			return codeEdit{}, false
		}
	} else if from.Kind != jsonscan.Absent && from.Kind != jsonscan.Null {
		return e, false
	}
	if e.to, err = jsonscan.DecodeString(input, to); err != nil {
		return codeEdit{}, false
	}
	return e, true
}

// codeAdded is how many more matches of re the edits put in than they took
// out, summed over them. A Write counts its whole content, since its input
// does not hold what the file held; a replace_all counts one occurrence, as
// its edit marks do.
func codeAdded(re *regexp.Regexp, edits []codeEdit) int {
	n := 0
	for _, e := range edits {
		n += len(re.FindAllStringIndex(e.to, -1)) - len(re.FindAllStringIndex(e.from, -1))
	}
	return n
}

// codeCovers reports a forbid_code rule the post reads a write to rel for:
// one with a pattern, whose paths match rel (protects) and whose languages,
// where it lists any, name rel's file extension, in any case. A language
// named by anything but its extension covers no file here, and the Stop
// reads such a write as not read, never clear (codeOver, namesExtensions).
func codeCovers(r *spec.Rule, rel string) bool {
	if r.Pattern == "" || !protects(r, rel) {
		return false
	}
	ext := strings.TrimPrefix(path.Ext(rel), ".")
	return len(r.Languages) == 0 || ext != "" && slices.ContainsFunc(r.Languages, func(l string) bool {
		return strings.EqualFold(strings.TrimPrefix(l, "."), ext)
	})
}

// codeRules is view with the spec's forbid_code rules judged against a file
// tool's landed write to rel, from the input in memory: a rule the write
// added a match of is a hit (view.Hits) and raises platform-rule/edit, a
// nudge for a trusted or managed rule and a user flag otherwise; one it
// added none of is a clean check (view.CodeChecks). A write whose text was
// not read leaves neither, and so does a rule whose pattern does not
// compile. PostToolUse only: a failed call wrote nothing to judge.
func codeRules(view SteerView, sp *spec.Compiled, call RuleCall, rel string, inside bool, pt Point, event string) SteerView {
	if len(call.Input) == 0 || !inside || event != string(steer.EventPostToolUse) {
		return view
	}
	var edits []codeEdit
	read := false
	for i := range sp.Rules {
		dr := &sp.Rules[i]
		if dr.Source == spec.SourceImplied || spec.RuleKind(dr.Rule.Kind) != spec.ForbidCode || !codeCovers(&dr.Rule, rel) {
			continue
		}
		if !read {
			if edits, read = codeOf(call.ToolName, call.Input); !read {
				return view
			}
		}
		re, err := regexp.Compile(dr.Rule.Pattern)
		if err != nil {
			continue
		}
		hit := RuleHit{RuleID: dr.ID, SourceDigest: sourceDigest(sp, dr.Source)}
		added := codeAdded(re, edits)
		if added <= 0 {
			view.CodeChecks = append(view.CodeChecks, hit)
			continue
		}
		view.Hits = append(view.Hits, hit)
		f, ok := codeFinding(sp, dr, call, rel, added, pt, event)
		if !ok {
			view.Dropped++
			continue
		}
		view.Findings = append(view.Findings, f)
	}
	return view
}

// codeFinding is the steer candidate of a forbid_code rule the call added
// matches of, false where the mapper refused it. Its line is the command
// kind's, naming the tool as the program: the tool is no slot of the fact
// (ruleShapeFits), so it is set for the render alone, after the mapping.
func codeFinding(sp *spec.Compiled, dr *spec.DeclaredRule, call RuleCall, rel string, added int, pt Point, event string) (steer.Finding, bool) {
	agent := ""
	if pt.AgentID != nil {
		agent = *pt.AgentID
	}
	p := PathSlot(rel)
	fact := RuleFact{RuleID: SlotID(dr.ID), Kind: spec.ForbidCode, Trust: sp.TrustOf(dr.Source), Seq: call.Seq, Path: &p, Added: added}
	f := Finding{Pattern: pattern.PlatformRule, Class: Literal, Event: event, UserOnly: !binding(fact.Trust), Rule: &fact,
		DedupeKey: string(pattern.PlatformRule) + "|" + dr.ID + "|" + strconv.FormatInt(call.Seq, 10)}
	sf, err := ToSteer(f, pt, agent)
	if err != nil {
		return steer.Finding{}, false
	}
	line := fact
	if Program(strings.ToLower(call.ToolName)).Valid() {
		tool := Program(call.ToolName)
		line.Program = &tool
	}
	sf.Message = renderRule(&line, &dr.Rule)
	return sf, true
}

// codeSeen is what the posts recorded of one forbid_code rule at or before a
// point: the declaration seqs of the calls that added a match, and of those
// that were read and added none.
type codeSeen struct {
	hits  []int64
	clean map[int64]bool
}

// codeSeenAt reads a rule's code records from the run, under its declaring
// file's digest as ruleHitSeqs reads a hit's, so an edit of that file drops
// both and the writes read as not read. A clean check names its call by
// execution seq; its declaration, whose seq the call's write carries, is
// found through the tool_use_id. One walk of each list, whatever it holds.
func codeSeenAt(run *store.Run, id, digest string, at int64) codeSeen {
	seen := codeSeen{hits: ruleHitSeqs(run, id, digest, at)}
	if digest == "" {
		return seen
	}
	landed := map[int64]bool{}
	for i := range run.SpecEvents {
		h := &run.SpecEvents[i]
		if h.Reason == store.SpecEventCodeChecked && h.RuleID == id && h.SourceDigest == digest && h.LandedSeq > 0 && h.LandedSeq <= at {
			landed[h.LandedSeq] = true
		}
	}
	if len(landed) == 0 {
		return seen
	}
	ids := map[string]bool{}
	for i := range run.Executions {
		if x := &run.Executions[i]; x.Seq != nil && landed[*x.Seq] {
			ids[x.ToolUseID] = true
		}
	}
	seen.clean = map[int64]bool{}
	for i := range run.Declarations {
		if d := &run.Declarations[i]; ids[d.ToolUseID] {
			seen.clean[d.Seq] = true
			delete(ids, d.ToolUseID)
		}
	}
	return seen
}

// unread is seqs, the writes a rule covers for certain, less those a post
// read and found clean.
func (s codeSeen) unread(seqs []int64) []int64 {
	return slices.DeleteFunc(seqs, func(seq int64) bool { return s.clean[seq] })
}

// codeWrites is what c and rels hold of the writes a forbid_code rule's
// verdict rests on: c and rels themselves less each write that did not land
// (codeLanded) and each one to a file the rule's languages leave out for
// certain (outsideLanguages). A call that did not land leaves unnamed with its
// write, so protectOver counts the two alike. Only writes and unnamed are set
// in what it returns. Cost: one walk of the writes, and a copy only where one
// is dropped.
func codeWrites(r *spec.Rule, c *classified, rels []projectRel, picked map[string]*store.Execution) (*classified, []projectRel) {
	drop := func(i int) bool {
		w := &c.writes[i]
		return !codeLanded(w, picked) || w.Path != nil && outsideLanguages(r, w, rels[i])
	}
	first := 0
	for first < len(c.writes) && !drop(first) {
		first++
	}
	if first == len(c.writes) {
		return c, rels
	}
	kept, at := &classified{writes: slices.Clone(c.writes[:first])}, slices.Clone(rels[:first])
	missed := map[int64]bool{}
	for i := first; i < len(c.writes); i++ {
		if !drop(i) {
			kept.writes, at = append(kept.writes, c.writes[i]), append(at, rels[i])
		} else if w := &c.writes[i]; !codeLanded(w, picked) {
			missed[w.Seq] = true
		}
	}
	for _, seq := range c.unnamed {
		if !missed[seq] {
			kept.unnamed = append(kept.unnamed, seq)
		}
	}
	return kept, at
}

// codeLanded reports a write whose call the record says ended, and for a file
// tool did not say failed or interrupted, which changed no file; one with no
// execution was refused or never ran. A shell line that failed may have
// written before it did, so it counts, and so does a call whose record has no
// outcome (v1). A write built without its call is one nothing says did not
// land.
func codeLanded(w *write, picked map[string]*store.Execution) bool {
	if w.decl == nil {
		return true
	}
	e := picked[w.decl.ToolUseID]
	fileTool := w.Tool != "Bash" && w.decl.Shape.VerbClass == shape.VerbWrite
	return e != nil && (!fileTool || e.Outcome != store.ExecFailed && e.Outcome != store.ExecInterrupted)
}

// outsideLanguages reports a named write inside the project to a file the
// rule's languages leave out for certain. A shell's glob may name a file of
// any extension.
func outsideLanguages(r *spec.Rule, w *write, rel projectRel) bool {
	if !rel.inside || w.Tool == "Bash" && strings.ContainsAny(rel.rel, "*?[{") {
		return false
	}
	return namesExtensions(r.Languages) && !codeCovers(r, rel.rel)
}

// namesExtensions reports languages whose every word is a file extension: it
// starts with a dot, or is no longer than extensionWord, which a language's own
// name rarely is. A longer word may be a name that covers no file by its
// extension (codeCovers), and a rule that can match nothing must never read
// clear.
func namesExtensions(languages []string) bool {
	const extensionWord = 3
	for _, l := range languages {
		if l == "" || !strings.HasPrefix(l, ".") && len(l) > extensionWord {
			return false
		}
	}
	return len(languages) > 0
}
