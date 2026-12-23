package graphview

// Kind says which of three records a value belongs to, so that a reader of a
// page or of its data never has to guess. The three are never merged.
type Kind string

const (
	// KindG is project intelligence: what the project knows.
	KindG Kind = "G"
	// KindA is the agent's side: what it was exposed to, or demonstrably
	// acted upon.
	KindA Kind = "A"
	// KindD is what was independently observed.
	KindD Kind = "D"
)

// Observed is the page's D. A session's own output is not independent
// observation, so a view that reads no check result says so in its data
// instead of leaving D to be assumed.
type Observed struct {
	GAD  Kind `json:"gad"`
	Read bool `json:"read"`
}
