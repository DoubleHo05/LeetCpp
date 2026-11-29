package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/DoubleHo05/LeetCpp/backend/internal/modeljudge"
)

func TestCheckpointSkipsCompletedConstraint(t *testing.T) {
	t.Setenv("MODEL_OFF", "")
	folder := t.TempDir()
	for name, content := range map[string]string{
		"statement.md":     "Example statement",
		"constraints.json": `[{"id":"C1","text":"Use one approach"},{"id":"C2","text":"Use another approach"}]`,
		"main.cpp":         "int main() {}",
		"checkpoint":       `{"solution":"` + filepath.Base(folder) + `/main","constraint":"C1","verdict":"pass","evidence":[]}` + "\n",
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	complete, err := completedPairs(filepath.Join(folder, "checkpoint"))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	client := &modeljudge.FakeModelClient{ResponseFunc: func(context.Context, string) (*modeljudge.ModelRawResponse, error) {
		count++
		return &modeljudge.ModelRawResponse{
			ProviderRequestID: "fake-test-request",
			RawText:           `{"constraint":"C2","verdict":"pass","evidence":[]}`,
		}, nil
	}}
	var output, audit bytes.Buffer
	if err := processProblem(folder, folder, client, json.NewEncoder(&output), json.NewEncoder(&audit), complete); err != nil {
		t.Fatal(err)
	}
	var p prediction
	if err := json.Unmarshal(output.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if count != 1 || len(complete) != 0 || p.Constraint != "C2" || p.Verdict != "pass" {
		t.Fatalf("calls=%d remaining=%v prediction=%+v", count, complete, p)
	}
}
