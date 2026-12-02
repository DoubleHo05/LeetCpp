package modeljudge

import "testing"

func TestSemanticEvidenceMatchesSubmittedLine(t *testing.T) {
	const code = "// removed\n  return 42;\n}"
	for _, evidence := range []string{
		`{"line":2,"text":"return 42;"}`,
		`{"line":1,"text":"  return 42;"}`,
		`{"line":1,"text":"// removed"}`,
		`{"line":2,"text":"  return 0;"}`,
	} {
		v := fakeVerdict(t, `{"constraint":"C","verdict":"violation","evidence":[`+evidence+`]}`, code)
		if v.Verdict != "unsure" {
			t.Errorf("accepted %s", evidence)
		}
	}
	v := fakeVerdict(t, `{"constraint":"C","verdict":"violation","evidence":[{"line":2,"text":"  return 42;"}]}`, code)
	if v.Verdict != "violation" || len(v.Evidence) != 1 || v.Evidence[0].Text != "  return 42;" {
		t.Fatalf("lost exact evidence: %+v", v)
	}
}
