package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DoubleHo05/LeetCpp/backend/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresHumanGate(t *testing.T) {
	url := os.Getenv("PA4_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set PA4_TEST_DATABASE_URL to a local test database")
	}
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		t.Fatal("invalid test database URL")
	}
	schema := "pa4_" + strings.ReplaceAll(newID(), "-", "")
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	if _, err := db.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	if err := migrations.Apply(db); err != nil {
		t.Fatal(err)
	}
	store := NewPostgresStore(db)
	_, auth := setupTestEnvironment()
	lab := &Lab{ID: newID(), ClassID: "class-a", OpensAt: time.Now(), ClosesAt: time.Now().Add(time.Hour)}
	sub := &Submission{ID: newID(), LabID: lab.ID, StudentID: "u-stu1", Filename: "example.cpp", Code: "int main() { return 0; }", Status: "queued", CreatedAt: time.Now()}
	var constraints []*Constraint
	var verdicts []*Verdict
	for i, kind := range append(strings.Fields(strings.Repeat("pass ", 11)), "unsure", "violation") {
		id := fmt.Sprintf("C%d", i)
		constraints = append(constraints, &Constraint{ID: id, Text: id, Deduction: 2})
		verdicts = append(verdicts, &Verdict{SubmissionID: sub.ID, ConstraintID: id, Verdict: kind})
	}
	if err := store.CreateLab(lab, constraints); err != nil {
		t.Fatal(err)
	}
	if ok, err := store.CreateAndEnqueue(sub, "key", "fingerprint"); err != nil || !ok {
		t.Fatalf("enqueue: %v, %v", ok, err)
	}
	mux := http.NewServeMux()
	RegisterWorkspace(mux, store, auth)
	mux.Handle("POST /labs/{labId}/publish", NewPublishLabHandler(store, auth))
	mux.Handle("GET /labs/{labId}/review-queue", NewReviewQueueHandler(store, auth))
	mux.Handle("POST /verdicts/{verdictId}/review", NewReviewVerdictHandler(store, auth))
	mux.Handle("GET /submissions/{submissionId}", NewGetSubmissionStatusHandler(store, auth))
	call := func(method, path, token, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, rec.Code, want, rec.Body)
		}
		return rec
	}
	publish := "/labs/" + lab.ID + "/publish"
	const ta = "token-ta-1"
	visible := call("GET", "/workspace", ta, "", 200)
	hidden := call("GET", "/workspace", "token-ta-2", "", 200)
	historyOwner := call("GET", "/labs/"+lab.ID+"/my-submissions", "token-student-1", "", 200)
	historyOther := call("GET", "/labs/"+lab.ID+"/my-submissions", "token-student-2", "", 200)
	if !strings.Contains(visible.Body.String(), lab.ID) || strings.Contains(hidden.Body.String(), lab.ID) ||
		!strings.Contains(historyOwner.Body.String(), sub.ID) || strings.TrimSpace(historyOther.Body.String()) != "[]" {
		t.Fatal("workspace or submission list crossed an account boundary")
	}
	staffPath := "/labs/" + lab.ID + "/staff-submissions"
	staffList := call("GET", staffPath, ta, "", 200)
	if !strings.Contains(staffList.Body.String(), sub.ID) || strings.Contains(staffList.Body.String(), sub.Code) {
		t.Fatalf("staff list should return metadata only: %s", staffList.Body)
	}
	staffSource := call("GET", staffPath+"/"+sub.ID, ta, "", 200)
	var file struct {
		Source    string `json:"source"`
		StudentID string `json:"studentId"`
	}
	if err := json.Unmarshal(staffSource.Body.Bytes(), &file); err != nil || file.Source != sub.Code || file.StudentID != sub.StudentID {
		t.Fatalf("staff source did not return the stored file and owner: %+v, %v", file, err)
	}
	call("GET", staffPath, "token-student-1", "", 403)
	call("GET", staffPath+"/"+sub.ID, "token-student-2", "", 403)
	call("GET", staffPath, "token-ta-2", "", 404)
	call("GET", staffPath+"/"+sub.ID, "token-ta-2", "", 404)
	otherLab := &Lab{ID: newID(), ClassID: lab.ClassID, OpensAt: lab.OpensAt, ClosesAt: lab.ClosesAt}
	if err := store.CreateLab(otherLab, nil); err != nil {
		t.Fatal(err)
	}
	call("GET", "/labs/"+otherLab.ID+"/staff-submissions/"+sub.ID, ta, "", 404)
	call("POST", publish, ta, "", 409)
	job, err := store.DequeueJob()
	if err != nil || job == nil || job.SubmissionID != sub.ID {
		t.Fatalf("dequeue: %+v, %v", job, err)
	}
	if err := store.FinishJob(job, "accepted", nil, verdicts); err != nil {
		t.Fatal(err)
	}
	rec := call("GET", "/labs/"+lab.ID+"/review-queue", ta, "", 200)
	var queue ReviewQueueResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &queue); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	var deductibleVerdict string
	for _, item := range queue.Items {
		counts[item.Verdict]++
		call("POST", publish, ta, "", 409)
		body := `{"deduction":0}`
		if item.Verdict == "violation" {
			body = `{"deduction":2.5,"reason":"Confirmed the prohibited call."}`
			deductibleVerdict = item.VerdictID
		}
		call("POST", "/verdicts/"+item.VerdictID+"/review", ta, body, 200)
	}
	if len(queue.Items) != 4 || counts["pass"] != 2 || counts["unsure"] != 1 || counts["violation"] != 1 {
		t.Fatalf("queue composition: %v", counts)
	}
	call("POST", publish, "token-student-1", "", 403)
	call("POST", publish, "token-ta-2", "", 404)
	if state, ok := store.Lab(lab.ID); !ok || state.Published {
		t.Fatal("unauthorized Publish changed lab state")
	}
	status := "/submissions/" + sub.ID
	before := call("GET", status, "token-student-1", "", 200)
	if strings.Contains(before.Body.String(), `"deductionApplied"`) {
		t.Fatalf("unpublished deduction exposed: %s", before.Body)
	}
	call("POST", "/verdicts/"+deductibleVerdict+"/appeal", "token-student-1", `{"explanation":"Too soon."}`, 409)
	call("POST", publish, ta, "", 200)
	after := call("GET", status, "token-student-1", "", 200)
	var result struct{ DeductionApplied *float64 }
	if err := json.Unmarshal(after.Body.Bytes(), &result); err != nil || result.DeductionApplied == nil || *result.DeductionApplied != 2.5 {
		t.Fatalf("expected the TA's published deduction: %s", after.Body)
	}
	var unreviewed int
	if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM verdicts WHERE NOT reviewed_by_ta").Scan(&unreviewed); err != nil {
		t.Fatal(err)
	}
	if state, ok := store.Lab(lab.ID); !ok || !state.Published || unreviewed != 9 {
		t.Fatalf("published lab=%+v, unreviewed=%d", state, unreviewed)
	}
	appealPath := "/verdicts/" + deductibleVerdict + "/appeal"
	appealsPath := "/labs/" + lab.ID + "/appeals"
	decisionPath := "/appeals/" + deductibleVerdict + "/decision"
	call("POST", appealPath, "token-student-2", `{"explanation":"This is not my submission."}`, 404)
	call("GET", appealsPath, "token-ta-2", "", 404)
	call("POST", appealPath, "token-student-1", `{"explanation":"The cited call sorts an unrelated buffer."}`, 201)
	call("POST", appealPath, "token-student-1", `{"explanation":"Duplicate."}`, 409)
	other := call("GET", appealsPath, "token-student-2", "", 200)
	if strings.TrimSpace(other.Body.String()) != "[]" {
		t.Fatalf("another student saw the appeal: %s", other.Body)
	}
	call("POST", decisionPath, "token-ta-2", `{"decision":"accepted","reason":"Wrong class."}`, 404)
	call("POST", decisionPath, ta, `{"decision":"accepted","reason":"The cited call does not violate this rule."}`, 200)
	call("POST", decisionPath, ta, `{"decision":"rejected","reason":"Repeated decision."}`, 409)
	accepted := call("GET", status, "token-student-1", "", 200)
	if !strings.Contains(accepted.Body.String(), `"deductionApplied":0`) {
		t.Fatalf("accepted appeal did not remove the deduction: %s", accepted.Body)
	}
	var history []appealView
	if err := json.Unmarshal(call("GET", appealsPath, "token-student-1", "", 200).Body.Bytes(), &history); err != nil ||
		len(history) != 1 || history[0].Status != "accepted" || history[0].OriginalDeduction != 2.5 ||
		history[0].DecidedBy == "" || history[0].DecidedAt == nil || history[0].DecisionReason == "" {
		t.Fatalf("missing appeal audit history: %+v, %v", history, err)
	}
}
