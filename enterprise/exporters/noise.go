// Package exporters turns a team's pull requests and agent traces into source
// records, leaving out failures nobody could have prevented.
package exporters

import "github.com/altrace-dev-role/rashomon/internal/xray/outage"

// Skipped is an event left out, and why.
type Skipped struct {
	What string `json:"what"`
	Why  string `json:"why"`
}

// noise is why a finished check is not a mistake, "" when it is one.
func noise(c Check) string {
	switch {
	case c.Conclusion == "success" || c.Conclusion == "neutral" || c.Conclusion == "skipped":
		return "passed"
	case c.Conclusion == "timed_out" || c.Conclusion == "cancelled" || c.Conclusion == "startup_failure":
		return "outage: the run ended " + c.Conclusion
	case outage.Match(c.Log) != "":
		return "outage: " + outage.Match(c.Log)
	case c.RerunConclusion == "success":
		return "flaky: the same commit passed on a rerun"
	}
	return ""
}
