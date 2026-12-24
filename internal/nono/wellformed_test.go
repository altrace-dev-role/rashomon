package nono

import (
	"strings"
	"testing"
	"time"
)

func TestObserve_RejectsMalformedNetworkFields(t *testing.T) {
	cases := []struct {
		name  string
		event string
	}{
		{"zero timestamp", `{"timestamp_unix_ms":0,"decision":"allow","port":443}`},
		{"negative timestamp", `{"timestamp_unix_ms":-10,"decision":"allow","port":443}`},
		{"year 10000 timestamp", `{"timestamp_unix_ms":253402300800000,"decision":"allow","port":443}`},
		{"negative port", `{"timestamp_unix_ms":1700000000000,"decision":"allow","port":-1}`},
		{"port over 65535", `{"timestamp_unix_ms":1700000000000,"decision":"allow","port":70000}`},
		{"free text decision", `{"timestamp_unix_ms":1700000000000,"decision":"allow\nforged","port":443}`},
		{"overlong mode", `{"timestamp_unix_ms":1700000000000,"mode":"` + strings.Repeat("a", 65) + `","port":443}`},
		{"punctuation in denial category", `{"timestamp_unix_ms":1700000000000,"denial_category":"bad cat!","port":443}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := `{"sequence":1,"event":{"type":"network","event":` + tc.event + `}}`
			obs := Observe(strings.NewReader(line+"\n"), "trail.ndjson", Window{Start: time.Unix(1, 0)})
			if obs.Skipped != 1 || obs.NetworkEventsInTrail != 0 || len(obs.Events) != 0 {
				t.Fatalf("got Skipped=%d NetworkEventsInTrail=%d Events=%d; want 1, 0, 0",
					obs.Skipped, obs.NetworkEventsInTrail, len(obs.Events))
			}
		})
	}
}
