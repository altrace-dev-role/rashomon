package outage

import "testing"

func TestMatchKnowsTheMachineryFailing(t *testing.T) {
	for _, log := range []string{
		"dial tcp 127.0.0.1:5432: connect: connection refused",
		"curl: (6) Could not resolve host: proxy.golang.org",
		"API rate limit exceeded for installation",
		"error: 429 Too Many Requests",
		"502 Bad Gateway",
		"503 Service Unavailable",
		"write /tmp/x: no space left on device",
		"Post https://example.test: net/http: request canceled (i/o timeout)",
		"the runner has lost communication",
	} {
		if Match(log) == "" {
			t.Errorf("taken for a mistake: %q", log)
		}
	}
}

// Each of these is the work failing, in words that sound like the machinery.
// Calling one an outage hides it.
func TestMatchLeavesRealFailuresThatOnlySoundLikeOutages(t *testing.T) {
	for _, log := range []string{
		"--- FAIL: TestRateLimiterRefills (0.00s)",
		"ratelimit.go:40: undefined: bucket",
		"panic: test timed out after 10m0s",
		"status: got 503 , want 200",
	} {
		if got := Match(log); got != "" {
			t.Errorf("%q was called an outage for %q", log, got)
		}
	}
}
