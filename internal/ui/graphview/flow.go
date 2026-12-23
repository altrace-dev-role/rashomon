package graphview

import (
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/ui/pagetext"
)

// The order of work shown: the most frequent acts and the steps between them.
const (
	flowNodes = 9
	flowEdges = 16
)

// FlowNode is one kind of act and how often it was made.
type FlowNode struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// FlowEdge says From was followed directly by To, Count times.
type FlowEdge struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Count int    `json:"count"`
}

// Flow is the directly-follows graph of the sessions' acts, the simplest
// process model that can be read off a log: what is done, and what comes next.
type Flow struct {
	GAD   gad.Kind   `json:"gad"`
	Nodes []FlowNode `json:"nodes"`
	Edges []FlowEdge `json:"edges"`
}

// name is the act a step makes: a command by its program and verb, else its
// class.
func name(c *trace.CallStep) string {
	switch c.Class {
	case trace.ActEdit, trace.ActWrite:
		return "edit"
	case trace.ActRead:
		return "read"
	case trace.ActSearch:
		return "search"
	case trace.ActDelegate:
		return "delegate"
	case trace.ActAsk:
		return "ask you"
	case trace.ActPlan:
		return "plan"
	case trace.ActExec:
		return commandName(c.Command)
	}
	return ""
}

// preamble are words that open a command line without being the work of it:
// shell grammar, setting up, and wrappers around the program that follows.
var preamble = []string{"cd", "export", "set", "source", "for", "do", "done", "if", "then", "else", "fi", "while", "time", "timeout",
	"env", "sudo", "nice", "nohup", "until"}

// wrappers hand the rest of their segment to another program.
var wrappers = []string{"do", "then", "else", "time", "timeout", "env", "sudo", "nice", "nohup"}

// heredoc captures the word that closes the document a line opens. Three
// angle brackets feed one word, not a document. It is compiled by the first
// call and not by sync.OnceValue, whose result is itself made at init.
func heredoc() *regexp.Regexp {
	heredocOnce.Do(func() { heredocOnce.re = regexp.MustCompile(`(?:^|[^<])<<-?\s*["']?([A-Za-z_]\w*)`) })
	return heredocOnce.re
}

var heredocOnce struct {
	sync.Once
	re *regexp.Regexp
}

// commandsOnly is cmd without the bodies of the documents it feeds to its
// programs, whose lines are data and not commands.
func commandsOnly(cmd string) string {
	var out []string
	until := ""
	for _, line := range strings.Split(cmd, "\n") {
		if until != "" {
			if strings.TrimSpace(line) == until {
				until = ""
			}
			continue
		}
		if m := heredoc().FindStringSubmatch(line); m != nil {
			until = m[1]
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

// segments cuts a command line where one command ends and the next begins. A
// separator inside quotes, or escaped, is part of a word.
func segments(cmd string) []string {
	var out []string
	var quote rune
	start, escaped := 0, false
	for i, r := range cmd {
		switch {
		case escaped:
			escaped = false
		case r == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case strings.ContainsRune(";|&\n", r):
			out, start = append(out, cmd[start:i]), i+1
		}
	}
	return append(out, cmd[start:])
}

// commandName is the first program a command line runs for the work itself,
// with its verb when the next word is one. A line that only looks around has
// no name, so it is left out before steps are paired.
func commandName(cmd string) string {
	for _, seg := range segments(commandsOnly(cmd)) {
		words := strings.Fields(seg)
		for len(words) > 0 && (strings.Contains(words[0], "=") || slices.Contains(wrappers, words[0]) || plain(words[0]) == "") {
			words = words[1:]
		}
		if len(words) == 0 || slices.Contains(preamble, words[0]) {
			continue
		}
		n := plain(path.Base(words[0]))
		if n == "" || slices.Contains(lookAround, n) {
			continue
		}
		if len(words) > 1 && plain(words[1]) != "" && !strings.ContainsAny(words[1], "/.") {
			n += " " + words[1]
		}
		return pagetext.Clean(n, 28)
	}
	return ""
}

// plain is w when it is shaped like a program or a verb, else "".
func plain(w string) string {
	if w == "" || w[0] == '-' || w[0] >= '0' && w[0] <= '9' || strings.ContainsAny(w, "<>$\"'(){}[]#`*\\") {
		return ""
	}
	return w
}

// FlowOf counts which act follows which. A run of one act is one visit, so an
// edit made ten times in a row does not drown the steps between kinds.
func FlowOf(history [][]trace.Step) Flow {
	count := map[string]int{}
	follows := map[[2]string]int{}
	for _, steps := range history {
		prev := ""
		for _, s := range steps {
			if s.Call == nil || s.Sidechain {
				continue
			}
			n := name(s.Call)
			if n == "" || n == prev {
				continue
			}
			count[n]++
			if prev != "" {
				follows[[2]string{prev, n}]++
			}
			prev = n
		}
	}
	return flowFrom(count, follows)
}

// lookAround are the programs an agent looks around with; they are left out so
// the order of the work itself shows.
var lookAround = []string{"ls", "cat", "echo", "sed", "head", "tail", "wc", "printf",
	"grep", "rg", "cut", "sort", "find", "pgrep", "sleep", "awk", "true"}

func flowFrom(count map[string]int, follows map[[2]string]int) Flow {
	f := Flow{GAD: gad.KindA}
	for n, c := range count {
		f.Nodes = append(f.Nodes, FlowNode{Name: n, Count: c})
	}
	sort.Slice(f.Nodes, func(i, j int) bool {
		if f.Nodes[i].Count != f.Nodes[j].Count {
			return f.Nodes[i].Count > f.Nodes[j].Count
		}
		return f.Nodes[i].Name < f.Nodes[j].Name
	})
	if len(f.Nodes) > flowNodes {
		f.Nodes = f.Nodes[:flowNodes]
	}
	shown := map[string]bool{}
	for _, n := range f.Nodes {
		shown[n.Name] = true
	}
	for k, c := range follows {
		if shown[k[0]] && shown[k[1]] {
			f.Edges = append(f.Edges, FlowEdge{From: k[0], To: k[1], Count: c})
		}
	}
	sort.Slice(f.Edges, func(i, j int) bool {
		a, b := f.Edges[i], f.Edges[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.From+a.To < b.From+b.To
	})
	if len(f.Edges) > flowEdges {
		f.Edges = f.Edges[:flowEdges]
	}
	return f
}
