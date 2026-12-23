package pylite

import "strings"

// group is the text inside the bracket at lines[i][open], across lines, a
// space for each line end, with the index of the closing line and the column
// of the close on it. The text of a bracket that closes on its own line is a
// slice of that line and copies nothing: a call in a call in a call would
// otherwise copy its inside once for each call around it. What a caller
// keeps of the text it clones (strings.Clone), or the name would hold it all.
func group(lines []string, i, open int) (text string, end, closeAt int, ok bool) {
	end, closeAt, ok = closeOf(lines, i, open)
	switch {
	case !ok:
		return "", 0, 0, false
	case end == i:
		return lines[i][open+1 : closeAt], end, closeAt, true
	}
	n := len(lines[i]) - open + closeAt
	for _, line := range lines[i+1 : end] {
		n += len(line) + 1
	}
	var b strings.Builder
	b.Grow(n)
	b.WriteString(lines[i][open+1:])
	for _, line := range lines[i+1 : end] {
		b.WriteByte(' ')
		b.WriteString(line)
	}
	b.WriteByte(' ')
	b.WriteString(lines[end][:closeAt])
	return b.String(), end, closeAt, true
}

// closeOf is the line and the column of the bracket that closes the one at
// lines[i][open], false when none does.
func closeOf(lines []string, i, open int) (end, closeAt int, ok bool) {
	depth := 0
	for j, start := i, open; j < len(lines); j, start = j+1, 0 {
		line := lines[j]
		for k := start; k < len(line); k++ {
			switch line[k] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				if depth--; depth == 0 {
					return j, k, true
				}
			}
		}
	}
	return 0, 0, false
}
