package api

import (
	"context"
	"encoding/json"
	"errors"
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
	studentAuth := auth.(BearerAuthenticator)
	studentAuth.Tokens["token-student-2"] = &User{ID: "u-stu2", Role: RoleStudent, ClassIDs: []string{"class-a"}}
	lab := &Lab{ID: newID(), ClassID: "class-a", OpensAt: time.Now().Add(-2 * time.Hour), ClosesAt: time.Now().Add(time.Hour)}
	sub := &Submission{ID: newID(), LabID: lab.ID, StudentID: "u-stu1", Code: "sort();", Status: "queued", CreatedAt: time.Now().Add(-2 * time.Minute)}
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
	if err := store.PublishLab(lab.ID); !errors.Is(err, errLabStillOpen) {
		t.Fatalf("PublishLab before deadline: got %v, want errLabStillOpen", err)
	}
	if state, ok := store.Lab(lab.ID); !ok || state.Published {
		t.Fatal("early Publish changed lab state")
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
	mux.Handle("POST /verdicts/{verdictId}/appeals", NewCreateAppealHandler(store, auth))
	mux.Handle("POST /appeals/{appealId}/decision", NewDecideAppealHandler(store, auth))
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
	deadlineRefusal := call("POST", publish, ta, "", 409)
	if !strings.Contains(deadlineRefusal.Body.String(), "submission-window-open") {
		t.Fatalf("early Publish returned wrong problem: %s", deadlineRefusal.Body.String())
	}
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
	var violationID string
	for _, item := range queue.Items {
		counts[item.Verdict]++
		if item.Verdict == "violation" {
			violationID = item.VerdictID
		}
		call("POST", publish, ta, "", 409)
		body := `{"verdict":"pass"}`
		if item.Verdict == "violation" {
			body = `{"verdict":"violation"}`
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
	if strings.Contains(before.Body.String(), `"code"`) {
		t.Fatalf("student response exposed review code: %s", before.Body)
	}
	if taView := call("GET", status, ta, "", 200); !strings.Contains(taView.Body.String(), `"code":"sort();"`) {
		t.Fatalf("TA cannot inspect submission code: %s", taView.Body)
	}
	call("GET", status, "token-ta-2", "", 404)
	call("POST", "/verdicts/"+violationID+"/appeals", "token-student-1", `{"explanation":"I disagree"}`, 409)
	call("POST", "/verdicts/"+violationID+"/appeals", "token-student-2", `{"explanation":"Not my work"}`, 404)
	deadlineRefusal = call("POST", publish, ta, "", 409)
	if !strings.Contains(deadlineRefusal.Body.String(), "submission-window-open") {
		t.Fatalf("reviewed lab published before deadline: %s", deadlineRefusal.Body.String())
	}
	if _, err := db.Exec("UPDATE labs SET closes_at = $1 WHERE id = $2", time.Now().Add(-time.Minute), lab.ID); err != nil {
		t.Fatal(err)
	}
	call("POST", publish, ta, "", 200)
	after := call("GET", status, "token-student-1", "", 200)
	var result struct{ DeductionApplied *float64 }
	if err := json.Unmarshal(after.Body.Bytes(), &result); err != nil || result.DeductionApplied == nil || *result.DeductionApplied != 2 {
		t.Fatalf("expected the TA's published deduction: %s", after.Body)
	}
	var detail struct {
		Score      float64                  `json:"score"`
		Deductions []PublishedDeductionItem `json:"deductions"`
	}
	if err := json.Unmarshal(after.Body.Bytes(), &detail); err != nil || detail.Score != 8 || len(detail.Deductions) != 1 || detail.Deductions[0].Amount != 2 || detail.Deductions[0].Reason == "" {
		t.Fatalf("missing published deduction details: %s", after.Body)
	}
	appealRec := call("POST", "/verdicts/"+violationID+"/appeals", "token-student-1", `{"explanation":"Please review this line"}`, 201)
	var appeal Appeal
	if err := json.Unmarshal(appealRec.Body.Bytes(), &appeal); err != nil {
		t.Fatal(err)
	}
	call("POST", "/appeals/"+appeal.ID+"/decision", ta, `{"decision":"accepted","reason":"The code meets the constraint"}`, 200)
	afterAcceptance := call("GET", status, "token-student-1", "", 200)
	var accepted struct {
		Score            float64                  `json:"score"`
		DeductionApplied float64                  `json:"deductionApplied"`
		Deductions       []PublishedDeductionItem `json:"deductions"`
		Appeals          []Appeal                 `json:"appeals"`
	}
	if err := json.Unmarshal(afterAcceptance.Body.Bytes(), &accepted); err != nil || accepted.Score != 10 || accepted.DeductionApplied != 0 || len(accepted.Deductions) != 0 || len(accepted.Appeals) != 1 || accepted.Appeals[0].DecidedBy != "ta-alice" {
		t.Fatalf("accepted appeal did not update stored mark: %s", afterAcceptance.Body)
	}
	var auditCount int
	if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM appeal_audit WHERE appeal_id = $1", appeal.ID).Scan(&auditCount); err != nil || auditCount != 2 {
		t.Fatalf("appeal audit entries = %d: %v", auditCount, err)
	}
	var priorMark, newMark float64
	if err := db.QueryRowContext(context.Background(), "SELECT prior_mark, new_mark FROM appeal_audit WHERE appeal_id = $1 AND action = 'accepted'", appeal.ID).Scan(&priorMark, &newMark); err != nil || priorMark != 8 || newMark != 10 {
		t.Fatalf("appeal mark history = %v -> %v: %v", priorMark, newMark, err)
	}
	var unreviewed int
	if err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM verdicts WHERE NOT reviewed_by_ta").Scan(&unreviewed); err != nil {
		t.Fatal(err)
	}
	if state, ok := store.Lab(lab.ID); !ok || !state.Published || unreviewed != 9 {
		t.Fatalf("published lab=%+v, unreviewed=%d", state, unreviewed)
	}

	deadline := time.Now().Add(-time.Hour)
	latestLab := &Lab{ID: newID(), ClassID: "class-a", OpensAt: deadline.Add(-time.Hour), ClosesAt: deadline}
	if err := store.CreateLab(latestLab, []*Constraint{{ID: "C1", Text: "No sort", Deduction: 3}}); err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	verdictIDs := map[string]string{}
	for _, sample := range []struct {
		name   string
		at     time.Time
		status string
	}{
		{"older", deadline.Add(-2 * time.Minute), "queued"},
		{"latest", deadline.Add(-time.Minute), "judged"},
		{"late", deadline.Add(time.Minute), "judging"},
	} {
		ids[sample.name] = newID()
		verdictIDs[sample.name] = newID()
		if _, err := db.Exec(`INSERT INTO submissions (id, lab_id, student_id, filename, size_bytes, sha256, code, status, created_at)
			VALUES ($1, $2, 'u-stu1', 'answer.cpp', 1, 'hash', 'sort();', $3, $4)`, ids[sample.name], latestLab.ID, sample.status, sample.at); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO verdicts (id, submission_id, constraint_id, verdict)
			VALUES ($1, $2, 'C1', 'violation')`, verdictIDs[sample.name], ids[sample.name]); err != nil {
			t.Fatal(err)
		}
	}
	countedQueue, err := store.ReviewItems(latestLab.ID)
	if err != nil || len(countedQueue) != 1 || countedQueue[0].SubmissionID != ids["latest"] {
		t.Fatalf("PostgreSQL queue selected %+v: %v", countedQueue, err)
	}
	if err := store.ReviewVerdictAs(verdictIDs["latest"], "violation", nil, studentAuth.Tokens["token-ta-1"], "Confirmed"); err != nil {
		t.Fatal(err)
	}
	if err := store.PublishLab(latestLab.ID); err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		name      string
		published bool
		amount    float64
	}{
		{"older", false, 0}, {"latest", true, 3}, {"late", false, 0},
	} {
		amount, published, err := store.PublishedDeduction(ids[sample.name])
		if err != nil || published != sample.published || amount != sample.amount {
			t.Fatalf("%s published deduction = %v, %v: %v", sample.name, amount, published, err)
		}
		details, err := store.PublishedDeductions(ids[sample.name])
		if err != nil || len(details) != 0 && sample.name != "latest" || len(details) != 1 && sample.name == "latest" {
			t.Fatalf("%s published details = %+v: %v", sample.name, details, err)
		}
	}
	if _, err := store.CreateAppeal(verdictIDs["late"], "u-stu1", "Too late to count", time.Now()); !errors.Is(err, errAppealNotFound) {
		t.Fatalf("late submission became appealable: %v", err)
	}
}
