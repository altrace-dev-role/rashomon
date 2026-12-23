package graphview

import "github.com/altrace-dev-role/rashomon/internal/gad"

// Observed is the page's D. A session's own output is not independent
// observation, so a view that reads no check result says so in its data
// instead of leaving D to be assumed.
type Observed struct {
	GAD  gad.Kind `json:"gad"`
	Read bool     `json:"read"`
}
