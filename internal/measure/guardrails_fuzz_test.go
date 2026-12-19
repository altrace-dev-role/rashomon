package measure

import (
	"bytes"
	"testing"
)

func FuzzReadSessions(f *testing.F) {
	f.Add([]byte(`{"group":"g","arm":"treated","developer":"d","repo":"r","turns":3}` + "\n"))
	f.Add([]byte("\n\n{\"group\":\"g\",\"arm\":\"holdout\",\"tokens\":null}\n"))
	f.Add([]byte(`{"group":"","arm":"x","turns":-1}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		rows, _ := ReadSessions(bytes.NewReader(b))
		for _, s := range rows {
			if s.Group == "" || s.Turns < 0 || s.Calls < 0 || s.WallMS < 0 || s.Corrections < 0 {
				t.Fatalf("a refused shape was kept: %+v", s)
			}
		}
	})
}
