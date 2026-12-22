package modeljudge

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
)

func TestModelSourceLinesRoundTripAsEvidence(t *testing.T) {
	code := "// private comment\r\n\r\n\tif (total < limit) {\r\n\t\treturn \"skip\";\r\n}"
	rows := sourceLines(CleanCodeAndStripComments(code))
	if strings.Contains(rows, "private comment") {
		t.Fatal("comment reached the prompt")
	}
	var evidence []api.EvidenceLine
	for _, row := range strings.Split(strings.TrimSpace(rows), "\n") {
		var line api.EvidenceLine
		if err := json.Unmarshal([]byte(row), &line); err != nil {
			t.Fatal(err)
		}
		evidence = append(evidence, line)
	}
	if len(evidence) != 3 || evidence[0].Line != 3 || evidence[0].Text != "\tif (total < limit) {" {
		t.Fatalf("unexpected source rows: %+v", evidence)
	}
	raw, err := json.Marshal(RawModelOutput{Constraint: "C", Verdict: "violation", Evidence: evidence})
	if err != nil {
		t.Fatal(err)
	}
	if verdict, _ := ValidateModelOutput(string(raw), code, "C"); verdict != "violation" {
		t.Fatal("copied source rows failed exact evidence validation")
	}
}
