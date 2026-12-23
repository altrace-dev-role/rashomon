package gad

import "testing"

// An exposure is a claim that these bytes reached the agent, so it carries what
// is needed to check the claim: their digest, the route and the order.
func TestAnExposureCarriesTheDigestOfItsText(t *testing.T) {
	e, err := Exposure{Channel: "task", Seq: 3, Text: "abc"}.Sealed()
	if err != nil {
		t.Fatal(err)
	}
	const abc = "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if e.GAD != KindA || e.Digest != abc {
		t.Errorf("sealed as %q with %q", e.GAD, e.Digest)
	}
	if again, err := e.Sealed(); err != nil || again != e {
		t.Errorf("a sealed exposure does not pass again: %v", err)
	}
}

func TestAnExposureThatCannotBeCheckedIsRefused(t *testing.T) {
	good := Exposure{Channel: "task", Seq: 1, Text: "abc"}
	for name, bad := range map[string]func(*Exposure){
		"another text's digest": func(e *Exposure) { e.Digest = "sha256:00" },
		"no channel":            func(e *Exposure) { e.Channel = "" },
		"no place in the order": func(e *Exposure) { e.Seq = 0 },
		"no text":               func(e *Exposure) { e.Text = "" },
		"another kind":          func(e *Exposure) { e.GAD = KindD },
	} {
		e := good
		bad(&e)
		if _, err := e.Sealed(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
