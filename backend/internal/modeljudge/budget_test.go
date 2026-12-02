package modeljudge

import (
	"context"
	"testing"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
)

func TestLabBudgetSharedByJudges(t *testing.T) {
	t.Setenv("MODEL_OFF", "0")
	store := api.NewInMemoryStore()
	calls := 0
	client := &FakeModelClient{ResponseFunc: func(context.Context, string) (*ModelRawResponse, error) {
		calls++
		return &ModelRawResponse{RawText: `{"constraint":"C","verdict":"pass","evidence":[]}`, CostUSD: 0.001}, nil
	}}
	for _, lab := range []string{"A", "A", "B"} {
		judge := NewSemanticJudge(store, client, DefaultJudgeTimeout)
		judge.budgetMicros = 3900
		verdicts, err := judge.JudgeSubmission(context.Background(), &api.Submission{ID: "sub", LabID: lab, Code: "return 1;"}, []*api.Constraint{{ID: "C", Text: "Use recursion"}})
		if err != nil {
			t.Fatal(err)
		}
		v := verdicts[0]
		if len(store.ListModelCallLogs()) == 2 {
			if v.Verdict != "unsure" || v.Reason != "lab_cost_cap" || calls != 1 {
				t.Fatalf("second call crossed cap: %+v, calls=%d", v, calls)
			}
		} else if v.Verdict != "pass" {
			t.Fatalf("fresh lab blocked: %+v", v)
		}
	}
	if calls != 2 {
		t.Fatalf("got %d calls", calls)
	}
}
