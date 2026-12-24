package lang

// Marked names a language whose files the edit-marks table reads (W-M3.7;
// PF-PG12). It is a file kind a table keys its rows by, not a language the
// graph reads: a Marked language has an extractor only where a Resolver
// claims its files.
type Marked uint8

const (
	// NotMarked is any file no table reads.
	NotMarked Marked = iota
	MarkedGo
	MarkedPython
	MarkedJS // JavaScript and TypeScript
	MarkedRust
	MarkedJVM // Java, Kotlin, Scala and Groovy
	MarkedRuby
	MarkedPHP
	MarkedDotNet // C# and F#
)

// MarkedOf is the Marked language of the file path by its suffix, in any
// case, and NotMarked for any other. It allocates nothing.
func MarkedOf(path []byte) Marked {
	switch {
	case hasSuffixFold(path, ".go"):
		return MarkedGo
	case hasSuffixFold(path, ".py"):
		return MarkedPython
	case hasAnySuffixFold(path, ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts"):
		return MarkedJS
	case hasSuffixFold(path, ".rs"):
		return MarkedRust
	case hasAnySuffixFold(path, ".java", ".kt", ".kts", ".scala", ".groovy"):
		return MarkedJVM
	case hasSuffixFold(path, ".rb"):
		return MarkedRuby
	case hasSuffixFold(path, ".php"):
		return MarkedPHP
	case hasAnySuffixFold(path, ".cs", ".fs"):
		return MarkedDotNet
	}
	return NotMarked
}

func hasAnySuffixFold(b []byte, suffixes ...string) bool {
	for _, s := range suffixes {
		if hasSuffixFold(b, s) {
			return true
		}
	}
	return false
}

func hasSuffixFold(b []byte, suffix string) bool {
	if len(b) < len(suffix) {
		return false
	}
	for i := 0; i < len(suffix); i++ {
		c := b[len(b)-len(suffix)+i]
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != suffix[i] {
			return false
		}
	}
	return true
}
