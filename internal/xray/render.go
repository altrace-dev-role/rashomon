package xray

import (
	_ "embed"

	"github.com/altrace-ai/rashomon/internal/ui/pagetext"
)

//go:embed assets/xray.html
var page string

// Render is the page for m: one file with no outside reference.
func Render(m Model) ([]byte, error) { return pagetext.Fill(page, m) }
