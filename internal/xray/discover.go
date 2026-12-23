package xray

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/linescan"
	"github.com/altrace-dev-role/rashomon/internal/report"
)

// cwdScanLines is how far into a transcript the working directory is looked
// for before the file is passed over.
const cwdScanLines = 200

// encodeProject is the folder name Claude Code keeps a directory's
// transcripts under: every byte that is not a letter or a digit is a dash.
func encodeProject(dir string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, dir)
}

// checkouts is root and the linked worktrees git records under it. Only a main
// checkout has the record; from inside a linked worktree, root stands alone.
func checkouts(root string) []string {
	out := []string{root}
	record := filepath.Join(root, ".git", "worktrees")
	es, err := os.ReadDir(record)
	if err != nil {
		return out
	}
	for _, e := range es {
		b, err := os.ReadFile(filepath.Join(record, e.Name(), "gitdir"))
		if err != nil {
			continue
		}
		p := strings.TrimSpace(string(b))
		if !filepath.IsAbs(p) {
			p = filepath.Join(record, e.Name(), p)
		}
		out = append(out, filepath.Dir(p))
	}
	return out
}

// named reports whether folder could hold the sessions of one of the roots.
func named(folder string, roots []string) bool {
	return slices.ContainsFunc(roots, func(r string) bool {
		enc := encodeProject(r)
		return folder == enc || strings.HasPrefix(folder, enc+"-")
	})
}

// Discover lists the transcripts under home/.claude/projects whose session
// started in root, in one of its worktrees, or below either. The folder name
// is lossy (a dash may have been a slash), so a folder that matches by name is
// confirmed by the working directory the transcript records.
func Discover(home, root string) ([]string, error) {
	base := filepath.Join(home, ".claude", "projects")
	dirs, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	roots := checkouts(root)
	var out []string
	for _, d := range dirs {
		if !d.IsDir() || !named(d.Name(), roots) {
			continue
		}
		files, err := Transcripts(filepath.Join(base, d.Name()))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			cwd := firstCwd(f)
			if slices.ContainsFunc(roots, func(r string) bool { return under(cwd, r) }) {
				out = append(out, f)
			}
		}
	}
	return out, nil
}

// Transcripts lists the session transcripts directly in dir, in name order.
func Transcripts(dir string) ([]string, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range es {
		if e.Type().IsRegular() && filepath.Ext(e.Name()) == ".jsonl" {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(out)
	return out, nil
}

func under(p, root string) bool {
	return p == root || strings.HasPrefix(p, root+string(filepath.Separator))
}

// firstCwd is the first working directory path records, "" when none is found
// near its top.
func firstCwd(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close() //nolint:errcheck // read only
	sc := linescan.New(f, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	for n := 0; n < cwdScanLines && sc.Scan(); n++ {
		if !bytes.Contains(sc.Bytes(), []byte(`"cwd"`)) {
			continue
		}
		var l struct {
			Cwd string `json:"cwd"`
		}
		if json.Unmarshal(sc.Bytes(), &l) == nil && l.Cwd != "" {
			return l.Cwd
		}
	}
	return ""
}
