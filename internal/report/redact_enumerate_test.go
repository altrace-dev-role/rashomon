package report

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// hostBearing is the declared answer to "which fields of a Session can hold a
// hostname", by JSON path.
//
// A DECLARED VOCABULARY, like declarationKeys and shape.Labels(), and for the
// same reason: the failure it guards is a field added later that nobody
// classifies. The test below walks the real Session type and fails when the
// reachable set and this list disagree IN EITHER DIRECTION -- so a new section
// cannot be added without someone deciding, in writing, whether it can carry a
// host.
//
// This exists because Redact's own comment -- "every field that can hold a
// hostname is covered here... the risk is that a LATER field is added and
// nobody adds it here" -- described the defect correctly and then suffered it:
// Session gained the sandbox section with hostname lists, Redact was not
// taught about them, and --redact published internal hostnames in clear under
// a legend asserting they were digested. A legend is what a user checks
// INSTEAD of the hostnames, so that is worse than no redaction at all.
var hostBearing = map[string]bool{
	"destinations.declared_hosts[]":             true,
	"destinations.ssh_hosts[]":                  true,
	"destinations.novelty.hosts[]":              true,
	"chains.prompts[].transcript_path":          true,
	"chains.prompts[].links[].declared_hosts[]": true,
	"chains.prompts[].links[].ssh_hosts[]":      true,
	"chains.unattributed[].declared_hosts[]":    true,
	"chains.unattributed[].ssh_hosts[]":         true,
	"chains.dropped[].declared_hosts[]":         true,
	"chains.dropped[].ssh_hosts[]":              true,
	"nono.allowed[]":                            true,
	"nono.denied[]":                             true,
	"nono.client_plane_allowed[]":               true,
	"nono.client_plane_denied[]":                true,
	"transcripts[].path":                        true,
	"knowledge.project":                         true,
	"knowledge.retained.specs[].path":           true,

	// NOT host-bearing, each decided rather than defaulted. Ids, reason codes,
	// tool names, counts-as-strings and enum values. If one of these ever starts
	// carrying a hostname, the entry moves to true and Redact gains a line.
	// The autosteer block (REPORT1a): fixed vocabulary, steer line and prompt
	// ids, seqs, and program words and gate kinds of the Stop's own sentence,
	// which are program names and never a host. Counts and seqs survive
	// --redact whole. The Stop's from is a closed word (StopFrom*); its
	// read_now is the value line read now, digested as its sentence is
	// (card RC-8).
	"autosteer.checks[].gate":               true,
	"autosteer.checks[].kind":               false,
	"autosteer.checks[].reason":             true,
	"autosteer.checks[].state":              false,
	"autosteer.clause":                      false,
	"autosteer.delivered[].event":           false,
	"autosteer.delivered[].id":              false,
	"autosteer.delivered[].pattern":         false,
	"autosteer.delivered[].prompt_id":       false,
	"autosteer.delivered[].title":           false,
	"autosteer.findings[].gate":             true,
	"autosteer.findings[].id":               false,
	"autosteer.findings[].pattern":          false,
	"autosteer.findings[].state":            false,
	"autosteer.findings[].title":            false,
	"autosteer.gates[].file_check":          false,
	"autosteer.gates[].git_ignored_changes": true,
	"autosteer.gates[].kind":                false,
	"autosteer.gates[].name":                true,
	"autosteer.gates[].state":               false,
	"autosteer.stop.from":                   false,
	"autosteer.stop.read_now":               true,
	"autosteer.stop.row":                    false,
	"autosteer.stop.sentence":               true,
	"autosteer.unknown[].kind":              false,
	// The mistakes lists (REPORT-REQS1): steer line ids and the closed reach
	// words "stop", "open" and "flag".
	"autosteer.mistakes.caught[].id":            false,
	"autosteer.mistakes.caught[].why":           false,
	"autosteer.mistakes.fixed_unprompted[].id":  false,
	"autosteer.mistakes.fixed_unprompted[].why": false,
	"autosteer.mistakes.later[].id":             false,
	"autosteer.mistakes.later[].why":            false,
	"autosteer.mistakes.missed[].id":            false,
	"autosteer.mistakes.missed[].why":           false,
	"autosteer.mistakes.reached[].id":           false,
	"autosteer.mistakes.reached[].why":          false,
	"autosteer.mistakes.unsettled[].id":         false,
	"autosteer.mistakes.unsettled[].why":        false,
	// The strict claims not green (item 8): a claim class and a verdict, both
	// closed words; the claim's gates are held as seqs, never by name.
	"autosteer.strict_claims_not_green[].class":   false,
	"autosteer.strict_claims_not_green[].verdict": false,
	// The knowledge block (REPORT1b): the project root and each bound spec's
	// path are the two names it holds (true, above). The rest are session
	// ids, gate names, lesson ids and tiers, trust words, digests, the
	// closed sentences of a change and its source, and the fixed facts line.
	"knowledge.baseline.session_id":                 false,
	"knowledge.discovered[].from":                   false,
	"knowledge.discovered[].source":                 false,
	"knowledge.discovered[].to":                     false,
	"knowledge.discovered[].what":                   false,
	"knowledge.gate_states[].gate":                  true,
	"knowledge.gate_states[].last_from":             false,
	"knowledge.gate_states[].last_to":               false,
	"knowledge.invalidated[].from":                  false,
	"knowledge.invalidated[].source":                false,
	"knowledge.invalidated[].to":                    false,
	"knowledge.invalidated[].what":                  false,
	"knowledge.retained.facts":                      false,
	"knowledge.retained.lessons[].id":               false,
	"knowledge.retained.lessons[].tier":             false,
	"knowledge.retained.spec_at_last_stop.compiled": false,
	"knowledge.retained.spec_at_last_stop.trust":    false,
	"knowledge.retained.specs[].file_digest":        false,
	// The G, A and D section: what a row, a rule or a gate is called and about
	// is a person's word or a path (true). The rest are closed words, seqs, line
	// ids, keyed digests and the last Stop's session. A reason here is a rule's
	// verdict or a gate's state.
	"gad.groups[].bucket":                              false,
	"gad.groups[].key":                                 true,
	"gad.groups[].next":                                false,
	"gad.groups[].causes[].cause":                      false,
	"gad.groups[].findings[].session":                  false,
	"gad.groups[].findings[].agent":                    false,
	"gad.groups[].findings[].actor":                    false,
	"gad.groups[].findings[].bucket":                   false,
	"gad.groups[].findings[].cause":                    false,
	"gad.groups[].findings[].recovery.state":           false,
	"gad.groups[].findings[].g.claim":                  true,
	"gad.groups[].findings[].g.follow":                 false,
	"gad.groups[].findings[].g.id":                     true,
	"gad.groups[].findings[].g.kind":                   false,
	"gad.groups[].findings[].g.paths[]":                true,
	"gad.groups[].findings[].g.rev":                    false,
	"gad.groups[].findings[].g.source":                 true,
	"gad.groups[].findings[].g.tier":                   false,
	"gad.groups[].findings[].a[].row":                  true,
	"gad.groups[].findings[].a[].steer_id":             false,
	"gad.groups[].findings[].a[].digest":               false,
	"gad.groups[].findings[].a[].channel":              false,
	"gad.groups[].findings[].a[].state":                false,
	"gad.groups[].findings[].a[].suppressed_by":        false,
	"gad.groups[].findings[].a[].seen":                 false,
	"gad.groups[].findings[].a[].actor":                false,
	"gad.groups[].findings[].a[].why":                  false,
	"gad.groups[].findings[].a[].used":                 false,
	"gad.groups[].findings[].d[].row":                  true,
	"gad.groups[].findings[].d[].signature":            true,
	"gad.groups[].findings[].d[].kind":                 false,
	"gad.groups[].findings[].d[].verdict":              false,
	"gad.groups[].findings[].d[].rev":                  false,
	"gad.groups[].findings[].d[].subject":              true,
	"gad.groups[].findings[].d[].predicate":            false,
	"gad.groups[].findings[].d[].by":                   false,
	"gad.groups[].findings[].d[].reason":               false,
	"gad.groups[].findings[].d[].actor":                false,
	"gad.rows[].g.claim":                               true,
	"gad.rows[].g.follow":                              false,
	"gad.rows[].g.id":                                  true,
	"gad.rows[].g.kind":                                false,
	"gad.rows[].g.paths[]":                             true,
	"gad.rows[].g.rev":                                 false,
	"gad.rows[].g.source":                              true,
	"gad.rows[].g.tier":                                false,
	"gad.rows[].used[].used":                           false,
	"gad.totals[].bucket":                              false,
	"account.text":                                     false,
	"chains.dropped[].outcome":                         false,
	"chains.dropped[].outcomes[]":                      false,
	"chains.dropped[].program":                         false,
	"chains.dropped[].tool_name":                       false,
	"chains.dropped[].tool_use_id":                     false,
	"chains.dropped[].verb_class":                      false,
	"chains.prompts[].links[].outcome":                 false,
	"chains.prompts[].links[].outcomes[]":              false,
	"chains.prompts[].links[].program":                 false,
	"chains.prompts[].links[].tool_name":               false,
	"chains.prompts[].links[].tool_use_id":             false,
	"chains.prompts[].links[].verb_class":              false,
	"chains.prompts[].prompt_id":                       false,
	"chains.unattributed[].outcome":                    false,
	"chains.unattributed[].outcomes[]":                 false,
	"chains.unattributed[].program":                    false,
	"chains.unattributed[].tool_name":                  false,
	"chains.unattributed[].tool_use_id":                false,
	"chains.unattributed[].verb_class":                 false,
	"timeline.calls[].agent.id":                        false,
	"timeline.calls[].agent.type":                      false,
	"timeline.calls[].group":                           false,
	"timeline.calls[].later.agent.id":                  false,
	"timeline.calls[].later.agent.type":                false,
	"timeline.calls[].later.kind":                      false,
	"timeline.calls[].outcome":                         false,
	"timeline.calls[].program":                         false,
	"timeline.calls[].tool_name":                       false,
	"timeline.calls[].tool_use_id":                     false,
	"timeline.calls[].verb_class":                      false,
	"timeline.calls[].test_bending.kind":               false,
	"coverage.hook_entry_at_end":                       false,
	"coverage.hook_entry_at_start":                     false,
	"coverage.reasons[]":                               false,
	"coverage.state":                                   false,
	"declarations.dropped[]":                           false,
	"declarations.not_durable[]":                       false,
	"declarations.unterminated[]":                      false,
	"declarations.without_execution[].permission_mode": false,
	"declarations.without_execution[].tool_use_id":     false,
	"destinations.novelty.reason":                      false,
	"destinations.rewritten[].program":                 false,
	"destinations.rewritten[].tool_name":               false,
	"destinations.rewritten[].tool_use_id":             false,
	"destinations.rewritten[].verb_class":              false,
	"families.families[].name":                         false,
	"families.families[].programs[]":                   false,
	"families.not_exercised[]":                         false,
	"gaps[].host_digest":                               false,
	"gaps[].reason":                                    false,
	"gaps[].session_id":                                false,
	"gaps[].type":                                      false,
	"install_id":                                       false,
	"nono.reason":                                      false,
	"session_id":                                       false,
	"silent_failures.absent_words[]":                   false,
	"subagents[].agent_id":                             false,
	"subagents[].agent_type":                           false,
	"transcripts[].declared_without_result[]":          false,
	"transcripts[].denied_by_user[]":                   false,
	"transcripts[].executed_but_unrecorded[]":          false,
	"transcripts[].missing_from_store[]":               false,
	"transcripts[].missing_from_transcript[]":          false,
	"transcripts[].refused_before_hooks[]":             false,
	"transcripts[].status":                             false,
}

// TestRedact_TheHostBearingSetIsDeclared fails when the Session type grows or
// loses a string-shaped field and nobody says whether it can hold a host.
//
// It is the half that survives the next section. An enumeration of today's
// fields would have passed on the day the bug shipped.
func TestRedact_TheHostBearingSetIsDeclared(t *testing.T) {
	found := map[string]bool{}
	walkStringPaths(reflect.TypeOf(Session{}), "", found, 0)

	var undeclared, stale []string
	for p := range found {
		if _, ok := hostBearing[p]; !ok {
			undeclared = append(undeclared, p)
		}
	}
	for p := range hostBearing {
		if !found[p] {
			stale = append(stale, p)
		}
	}
	sort.Strings(undeclared)
	sort.Strings(stale)

	if len(undeclared) > 0 {
		t.Errorf("%d string-shaped field(s) on Session are not classified. For each, decide "+
			"whether it can hold a hostname: if it can, digest it in Redact AND add it here "+
			"as true; if it cannot, add it here as false. This is the check that would have "+
			"caught the sandbox section shipping four host lists past Redact.\n  %s",
			len(undeclared), strings.Join(undeclared, "\n  "))
	}
	if len(stale) > 0 {
		t.Errorf("%d declared field(s) no longer exist on Session; remove them so this list "+
			"keeps describing the type:\n  %s", len(stale), strings.Join(stale, "\n  "))
	}
}

// TestRedact_EveryDeclaredHostFieldIsDigested plants a canary in each field the
// list above marks host-bearing and asserts none survives, in JSON or text.
func TestRedact_EveryDeclaredHostFieldIsDigested(t *testing.T) {
	const canary = "canary-host.internal.example"

	var planted int
	var sess Session
	plantAt(reflect.ValueOf(&sess).Elem(), "", canary, &planted, 0)
	if planted == 0 {
		t.Fatal("premise: planted nothing, so this test proves nothing")
	}
	t.Logf("planted the canary in %d declared host-bearing fields", planted)

	rep := &Report{Sessions: []Session{sess}}
	red := Redact(rep, []byte("install-key"))

	body, err := json.Marshal(red)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), canary) {
		t.Errorf("a hostname survived --redact in JSON:\n%s", locate(string(body), canary))
	}
	var text strings.Builder
	// The chain listing is the one option that puts every host-bearing section
	// on the page in TEXT form: destinations, families and nono always render
	// in full, but the chain view only prints each link's hosts under --chain.
	// Without it the canary check below would pass against a section that
	// never printed them.
	if err := Text(&text, red, WithChain()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text.String(), canary) {
		t.Errorf("a hostname survived --redact in text:\n%s", locate(text.String(), canary))
	}

	// Redact returns a COPY. A shared backing array would write digests into
	// the report the caller still believes is unredacted.
	orig, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(orig), canary) {
		t.Error("the original report lost its hostnames; Redact wrote through a shared array")
	}
}

// walkStringPaths records the JSON path of every string and []string reachable
// from t.
func walkStringPaths(t reflect.Type, prefix string, out map[string]bool, depth int) {
	if depth > 12 {
		return
	}
	switch t.Kind() {
	case reflect.Ptr:
		walkStringPaths(t.Elem(), prefix, out, depth+1)
	case reflect.Slice:
		if t.Elem().Kind() == reflect.String {
			out[prefix+"[]"] = true
			return
		}
		walkStringPaths(t.Elem(), prefix+"[]", out, depth+1)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			if flattened(f, name) {
				walkStringPaths(f.Type, prefix, out, depth+1)
				continue
			}
			if name == "" || name == "-" {
				continue
			}
			p := name
			if prefix != "" {
				p = prefix + "." + name
			}
			if f.Type.Kind() == reflect.String {
				out[p] = true
				continue
			}
			walkStringPaths(f.Type, p, out, depth+1)
		}
	}
}

// flattened reports an embedded struct (or pointer to one) with no JSON name,
// whose fields encoding/json writes at the embedding struct's own level:
// TestRuns embeds TestBending that way. Both walks descend into it with the
// same prefix, so a string field added there is enumerated like any other.
func flattened(f reflect.StructField, name string) bool {
	if !f.Anonymous || name != "" {
		return false
	}
	t := f.Type
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	return t.Kind() == reflect.Struct
}

// TestRedact_EnumerationDescendsIntoEmbeddedStructs: a string field of an
// untagged embedded struct is at the embedding struct's level in the JSON, and
// both walks find it there. Break: skip the embedded field as nameless, and a
// host-bearing field added to TestBending passes the declared-set test
// unclassified.
func TestRedact_EnumerationDescendsIntoEmbeddedStructs(t *testing.T) {
	// transcripts[].path is a real host-bearing leaf (unlike the old
	// destinations.hosts[].host fixture this test used before the proxy-era
	// per-host struct was removed): every host-bearing field in the current
	// schema is a flat string or []string, so this is the only kind of
	// leaf left to build a realistic embedding fixture around.
	type Inner struct {
		Path string `json:"path"`
	}
	type outer struct {
		Inner
		Other string `json:"other"`
	}
	paths := map[string]bool{}
	walkStringPaths(reflect.TypeOf(outer{}), "transcripts[]", paths, 0)
	if !paths["transcripts[].path"] || !paths["transcripts[].other"] {
		t.Errorf("paths = %v, want the embedded struct's path at the outer level", paths)
	}
	var v outer
	n := 0
	plantAt(reflect.ValueOf(&v).Elem(), "transcripts[]", "canary.example", &n, 0)
	if v.Path != "canary.example" || n != 1 {
		t.Errorf("planted %d, path %q: want the embedded path planted", n, v.Path)
	}

	// An embedded pointer flattens the same way, and plantAt allocates it.
	type outerPtr struct {
		*Inner
		Other string `json:"other"`
	}
	paths = map[string]bool{}
	walkStringPaths(reflect.TypeOf(outerPtr{}), "transcripts[]", paths, 0)
	if !paths["transcripts[].path"] || !paths["transcripts[].other"] {
		t.Errorf("paths = %v, want the embedded pointer's path at the outer level", paths)
	}
	var vp outerPtr
	n = 0
	plantAt(reflect.ValueOf(&vp).Elem(), "transcripts[]", "canary.example", &n, 0)
	if vp.Inner == nil || vp.Path != "canary.example" || n != 1 {
		t.Errorf("planted %d, inner %+v: want the embedded pointer allocated and its path planted", n, vp.Inner)
	}
}

// plantAt writes host into each declared host-bearing field.
func plantAt(v reflect.Value, prefix, host string, n *int, depth int) {
	if depth > 12 {
		return
	}
	switch v.Kind() {
	case reflect.Ptr:
		if v.CanSet() && v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		if !v.IsNil() {
			plantAt(v.Elem(), prefix, host, n, depth+1)
		}
	case reflect.Slice:
		if v.Type().Elem().Kind() == reflect.String {
			if hostBearing[prefix+"[]"] && v.CanSet() {
				v.Set(reflect.ValueOf([]string{host}))
				*n++
			}
			return
		}
		elem := reflect.New(v.Type().Elem()).Elem()
		plantAt(elem, prefix+"[]", host, n, depth+1)
		if v.CanSet() {
			v.Set(reflect.Append(reflect.MakeSlice(v.Type(), 0, 1), elem))
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if !f.IsExported() {
				continue
			}
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			if flattened(f, name) {
				plantAt(v.Field(i), prefix, host, n, depth+1)
				continue
			}
			if name == "" || name == "-" {
				continue
			}
			p := name
			if prefix != "" {
				p = prefix + "." + name
			}
			if v.Field(i).Kind() == reflect.String {
				if hostBearing[p] && v.Field(i).CanSet() {
					v.Field(i).SetString(host)
					*n++
				}
				continue
			}
			plantAt(v.Field(i), p, host, n, depth+1)
		}
	}
}

// locate returns the text surrounding the first hit, so a failure names where
// the leak is rather than only that there is one.
func locate(hay, needle string) string {
	i := strings.Index(hay, needle)
	if i < 0 {
		return ""
	}
	start, end := i-120, i+len(needle)+120
	if start < 0 {
		start = 0
	}
	if end > len(hay) {
		end = len(hay)
	}
	return "..." + hay[start:end] + "..."
}
