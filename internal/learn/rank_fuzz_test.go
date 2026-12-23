package learn

import "testing"

// FuzzParseRankRows: a file of rows is bytes anyone may place. The parser
// never panics; rows it accepts have a known authority, an id, and text
// without a line break, and the file is within the read cap.
func FuzzParseRankRows(f *testing.F) {
	f.Add([]byte(`{"id":"a","text":"x","hops":1,"age_days":3,"evidence":0.9,"authority":"declared","useful":0.5,"label":1}` + "\n"))
	f.Add([]byte("\n\n{\"id\":\"\"}\n"))
	f.Add([]byte(`{`))
	f.Fuzz(func(t *testing.T, b []byte) {
		rows, err := ParseRankRows(b)
		if err != nil {
			return
		}
		if len(b) > RankReadCap || len(rows) > rankRowsMax {
			t.Fatalf("accepted %d rows from %d bytes", len(rows), len(b))
		}
		for _, r := range rows {
			if _, ok := authorityValue(r.Authority); !ok || r.ID == "" || r.Hops < 0 || r.Label > 1 {
				t.Fatalf("accepted %+v", r)
			}
		}
	})
}
