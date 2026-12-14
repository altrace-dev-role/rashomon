package hook

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
)

// startShown reports that the hook sees where the line's runner would start,
// the second half of start_shown (store.Declaration.StartShown; rulings 129
// and 130), given d, shape.DeriveWithDirs's Dirs from the read Capture makes:
// no leading cd or pushd step, or every step read and each directory it leads
// to one this user could enter now, just before the line runs (enterable).
//
// The fold is the raw one: each step is joined to the path so far as it is
// written and never cleaned, so `cd MISSING/..` asks the disk for MISSING
// first, as the kernel does for the shell's cd, where a cleaned path would
// be the cwd and enter. That is why startDirectory, which cleans, is not
// reused. `~` and `~/...` take the hook's own home, as startDirectory's do.
//
// False wherever the fold is not known: an unread step (d.Unread), more than
// maxLeadingCd steps, a relative step with no cwd, and a home the hook cannot
// name. Dirs.Later is not read: a runner behind a cd past the read run is
// displaced and records no runner kind, so StartShownApplies is false on
// that line already, and a cd after the runner does not move where it
// starts (`go build ./... && cd docs` keeps the key).
func startShown(cwd string, d shape.Dirs) bool {
	if d.Unread != "" {
		return false
	}
	if len(d.Leading) == 0 {
		return true
	}
	if len(d.Leading) > maxLeadingCd {
		return false
	}
	at := cwd
	for _, step := range d.Leading {
		switch {
		case step == "~" || strings.HasPrefix(step, "~/"):
			home, err := os.UserHomeDir()
			if err != nil || !filepath.IsAbs(home) {
				return false
			}
			at = home + step[1:]
		case filepath.IsAbs(step):
			at = step
		case at == "":
			return false
		default:
			at = at + string(filepath.Separator) + step
		}
		if !enterable(at) {
			return false
		}
	}
	return true
}
