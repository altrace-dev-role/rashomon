package diagnose

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/spend"
)

// money is the sessions joined to what their responses cost. Only one agent's
// files hold usage, so a session of another has no spend here and is counted
// (unpriced), never read as free.
type money struct {
	now      time.Time
	days     int
	total    int64
	unpriced int
	scans    map[*session]*spend.Scan
	// main are a session's main-agent responses, by when they began.
	main map[*session][]*spend.Response
}

// joinSpend reads the usage of the sessions' own files and their subagents'.
func joinSpend(home string, ss []*session, now time.Time, days int) *money {
	m := &money{now: now, days: days, scans: map[*session]*spend.Scan{}, main: map[*session][]*spend.Response{}}
	files := map[string][]spend.TranscriptFile{}
	if found, err := spend.Discover(filepath.Join(home, ".claude"), spend.WindowStart(now, days)); err == nil {
		for _, f := range found.Files {
			files[filepath.Base(f.Main)] = append(files[filepath.Base(f.Main)], f)
		}
	}
	counted := map[string]bool{} // a response a resumed session repeats is paid once
	for _, s := range ss {
		own := files[filepath.Base(s.path)]
		if len(own) == 0 || !strings.HasPrefix(s.path, filepath.Join(home, ".claude")+string(filepath.Separator)) {
			m.unpriced++
			continue
		}
		sc, err := spend.Read(&spend.Found{Files: own})
		if err != nil {
			m.unpriced++
			continue
		}
		sc.Responses = slices.DeleteFunc(sc.Responses, func(r *spend.Response) bool {
			seen := counted[r.ID]
			counted[r.ID] = true
			return seen
		})
		m.scans[s] = sc
		sum := spend.Build(sc, now, days).Total
		m.total += sum.Nano
		if sum.WhollyUnpriced() {
			m.unpriced++
		}
		for _, r := range sc.Responses {
			if !r.Subagent && r.StartMS > 0 {
				m.main[s] = append(m.main[s], r)
			}
		}
		sort.SliceStable(m.main[s], func(i, j int) bool { return m.main[s][i].StartMS < m.main[s][j].StartMS })
	}
	return m
}

// of is what the responses that made the calls cost, each response once: the
// last one begun by the time of the call. What the agent then spent reading
// the failure is not in it, so it is a floor.
func (m *money) of(refs []callRef) int64 {
	picked := map[*session][]*spend.Response{}
	for _, ref := range refs {
		at := ref.s.calls[ref.i].at
		rs := m.main[ref.s]
		if at.IsZero() || len(rs) == 0 {
			continue
		}
		i := sort.Search(len(rs), func(i int) bool { return rs[i].StartMS > at.UnixMilli() })
		if i > 0 && !slices.Contains(picked[ref.s], rs[i-1]) {
			picked[ref.s] = append(picked[ref.s], rs[i-1])
		}
	}
	var nano int64
	for s, rs := range picked {
		sc := *m.scans[s]
		sc.Responses = rs
		nano += spend.Build(&sc, m.now, m.days).Total.Nano
	}
	return nano
}
