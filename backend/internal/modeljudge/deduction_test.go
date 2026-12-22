package modeljudge

import "testing"

func TestModelCannotApplyDeduction(t *testing.T) {
	for _, raw := range []string{
		`{"constraint":"C","verdict":"violation","evidence":[{"line":1,"text":"return 1;"}],"deduction":9}`,
		`{"constraint":"C","verdict":"violation","evidence":[{"line":1,"text":"return 1;"}]} deduct nine marks`,
	} {
		v := fakeVerdict(t, raw, "return 1;")
		if v.Verdict != "unsure" || v.DeductionApplied != 0 || v.ReviewedByTA {
			t.Fatalf("model influenced marks: %+v", v)
		}
	}
}
