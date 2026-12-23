// Package outage tells a failure in the machinery from a failure in the work,
// by the words of its output.
package outage

import (
	"regexp"
	"sync"
)

// Only phrases a service or the system prints about itself. A bare "rate
// limit", "timed out after" or status number also names the code under work,
// and a real failure left out here is never seen again.
var words = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`(?i)(connection (refused|reset|timed out)|i/o timeout|ETIMEDOUT|ECONNRESET|` +
		`temporary failure in name resolution|could not resolve host|rate limit (exceeded|reached)|` +
		`exceeded .{0,30}rate limit|too many requests|502 bad gateway|504 gateway time-?out|service unavailable|` +
		`no space left|overloaded_error|network is unreachable|runner .{0,20}lost|memory pressure)`)
})

// Match is the words that show s is an outage, "" when nothing does.
func Match(s string) string { return words().FindString(s) }
