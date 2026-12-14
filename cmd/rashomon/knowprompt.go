package main

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/install"
)

// knowPromptLine is the prompt's line for ids held in form (knowFormHeld,
// the first form; knowFormChanged, the third), word the command's first
// word: the first form in its ruled line breaks (ruling 60), the third
// wrapped at 80 columns (ruling 117), then the command on a line of its
// own, never broken.
func knowPromptLine(form string, ids []string, word string) string {
	n := len(ids)
	var head string
	switch {
	case form == knowFormChanged && n == 1:
		head = wrap80("rashomon: 1 trusted row in this repository's .rashomon folder has the same words but not the same list of files it applies to, so the agent was not sent it. To see the change and trust it, in a terminal:")
	case form == knowFormChanged:
		head = wrap80(fmt.Sprintf("rashomon: %d trusted rows in this repository's .rashomon folder have the same words but not the same lists of files they apply to, so the agent was not sent them. To see the changes and trust them, in a terminal:", n))
	case n == 1:
		head = "rashomon: 1 row in this repository's .rashomon folder is not trusted yet,\nso the agent was not sent it. To read it and trust it, in a terminal:"
	default:
		head = fmt.Sprintf("rashomon: %d rows in this repository's .rashomon folder are not trusted yet,\nso the agent was not sent them. To read and trust them, in a terminal:", n)
	}
	return head + "\n" + knowTrustCommand(word, ids)
}

// knowTrustCommand is the trust command for ids: word, the verb, and the
// first knowMaxIDs of the ids that are safe to paste (safeKnowID), in the
// order given; with none, the bare verb, which lists them.
func knowTrustCommand(word string, ids []string) string {
	cmd := word + " graph knowledge trust"
	named := 0
	for _, id := range ids {
		if named == knowMaxIDs {
			break
		}
		if safeKnowID(id) {
			cmd += " " + id
			named++
		}
	}
	return cmd
}

// safeKnowID reports whether id may stand in a command the person pastes: 1
// to 64 characters, each a letter, a digit or one of ._:/@+-. An id is the
// repository's text, so any other is left for the bare verb to list.
func safeKnowID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("._:/@+-", c) >= 0) {
			return false
		}
	}
	return true
}

// wrap80 is s's words joined greedily into lines of at most 80 columns.
func wrap80(s string) string {
	var lines []string
	line := ""
	for _, w := range strings.Fields(s) {
		switch {
		case line == "":
			line = w
		case len(line)+1+len(w) > 80:
			lines, line = append(lines, line), w
		default:
			line += " " + w
		}
	}
	return strings.Join(append(lines, line), "\n")
}

// heldOrder is ids in the order the prompt line names them (ruling 60, brief
// order): first each id one of whose applies_to targets, as the index held
// them before the hold (targets), is a brief line's key, one of its members
// or its key's unit, by the first such line; then the rest, by id.
func heldOrder(ids []graph.ID, targets map[graph.ID][]graph.ID, lines []engine.Line, s *graph.Store, rev graph.Rev) []string {
	rank := map[graph.ID]int{}
	for i, l := range lines {
		on := map[graph.ID]bool{}
		for _, m := range append([]graph.ID{l.Key, unitOf(s, rev, l.Key)}, l.Members...) {
			if m != "" {
				on[m] = true
			}
		}
		for _, id := range ids {
			if _, ok := rank[id]; !ok && slices.ContainsFunc(targets[id], func(t graph.ID) bool { return on[t] }) {
				rank[id] = i
			}
		}
	}
	sorted := slices.Clone(ids)
	slices.SortStableFunc(sorted, func(p, q graph.ID) int {
		rp, okp := rank[p]
		rq, okq := rank[q]
		switch {
		case okp && okq:
			return cmp.Or(cmp.Compare(rp, rq), cmp.Compare(p, q))
		case okp:
			return -1
		case okq:
			return 1
		}
		return cmp.Compare(p, q)
	})
	out := make([]string, len(sorted))
	for i, id := range sorted {
		out[i] = string(id)
	}
	return out
}

// trustCommandWord is the prompt line's first word of the trust command:
// the plugin's own binary, as the plugin consent shows it (pluginShown),
// where this process runs as the plugin, since a plugin puts no rashomon on
// PATH (B287); else rashomon.
func trustCommandWord() string {
	if ok, _ := install.PluginPresent("UserPromptSubmit"); ok {
		if exe, err := os.Executable(); err == nil {
			return pluginShown(exe)
		}
	}
	return "rashomon"
}

// knowRowsAt reads the rows under root's .rashomon/knowledge folder on
// first call, for hook.HoldKnowledge on a brief or plan path: a folder that
// does not read gives no rows, so no binding's declaration digest matches
// and every row is held. The verbs read the folder themselves and fail on
// the error instead.
func knowRowsAt(root string) func() []knowledge.Row {
	return func() []knowledge.Row {
		rows, err := knowledge.ReadDir(root)
		if err != nil {
			return nil
		}
		return rows
	}
}

// shellWords is each of words as one shell word (shellWord), space joined.
func shellWords(words []string) string {
	q := make([]string, len(words))
	for i, w := range words {
		q[i] = shellWord(w)
	}
	return strings.Join(q, " ")
}
