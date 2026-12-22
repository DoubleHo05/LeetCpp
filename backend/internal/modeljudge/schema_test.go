package modeljudge

import (
	"context"
	"testing"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
)

func fakeVerdict(t *testing.T, raw, code string) *api.Verdict {
	t.Helper()
	t.Setenv("MODEL_OFF", "0")
	store := api.NewInMemoryStore()
	client := &FakeModelClient{ResponseFunc: func(context.Context, string) (*ModelRawResponse, error) {
		return &ModelRawResponse{RawText: raw}, nil
	}}
	judge := NewSemanticJudge(store, client, DefaultJudgeTimeout)
	sub := &api.Submission{ID: "submission", LabID: "lab", Code: code}
	results, err := judge.JudgeSubmission(context.Background(), sub, []*api.Constraint{{ID: "C", Text: "Use recursion", Deduction: 2}})
	if err != nil || len(results) != 1 {
		t.Fatalf("judge returned %v, %v", results, err)
	}
	return results[0]
}

func TestSemanticResponseSchema(t *testing.T) {
	const valid = `{"constraint":"C","verdict":"pass","evidence":[]}`
	for name, raw := range map[string]string{
		"broken": "{", "preface": "result " + valid, "fence": "```json\n" + valid + "\n```",
		"missing":         `{"verdict":"pass","evidence":[]}`,
		"duplicate":       `{"constraint":"C","constraint":"C","verdict":"pass","evidence":[]}`,
		"unknown verdict": `{"constraint":"C","verdict":"maybe","evidence":[]}`,
		"repeated object": valid + valid,
	} {
		t.Run(name, func(t *testing.T) {
			if v := fakeVerdict(t, raw, "int main() {}"); v.Verdict != "unsure" {
				t.Fatalf("got %s", v.Verdict)
			}
		})
	}
	if v := fakeVerdict(t, valid, "int main() {}"); v.Verdict != "pass" {
		t.Fatalf("valid response produced %s", v.Verdict)
	}
}
