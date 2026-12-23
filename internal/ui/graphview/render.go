package graphview

import (
	_ "embed"

	"github.com/altrace-dev-role/rashomon/internal/ui/pagetext"
)

//go:embed assets/graph.html
var page string

// Render is the page for v: one file with no outside reference.
func Render(v View) ([]byte, error) { return pagetext.Fill(page, v) }
