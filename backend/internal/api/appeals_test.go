package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPublishedDeductionsAndAppeals(t *testing.T) {
	store := NewInMemoryStore()
	_, auth := setupTestEnvironment()
	studentAuth := auth.(BearerAuthenticator)
	studentAuth.Tokens["token-student-2"] = &User{ID: "u-stu2", Role: RoleStudent, ClassIDs: []string{"class-a"}}
	const labID, subID = "lab", "sub"
	store.AddLab(&Lab{ID: labID, ClassID: "class-a", OpensAt: time.Now().Add(-2 * time.Hour), ClosesAt: time.Now().Add(-time.Hour)})
	store.AddConstraint(&Constraint{ID: "C1", LabID: labID, Text: "Do not sort", Deduction: 3})
	store.AddConstraint(&Constraint{ID: "C2", LabID: labID, Text: "Use a loop", Deduction: 2})
	store.Create(&Submission{ID: subID, LabID: labID, StudentID: "u-stu1", Status: "judged", Result: "accepted"}, "u-stu1", labID, "key", "fp")
	for _, v := range []*Verdict{
		{ID: "v1", SubmissionID: subID, ConstraintID: "C1", Verdict: "violation", Evidence: []EvidenceLine{{Line: 4, Text: "sort(a.begin(), a.end());"}}},
		{ID: "v2", SubmissionID: subID, ConstraintID: "C2", Verdict: "violation", Evidence: []EvidenceLine{{Line: 8, Text: "return 0;"}}},
	} {
		if err := store.SaveVerdict(v); err != nil {
			t.Fatal(err)
		}
	}
	mux := http.NewServeMux()
	mux.Handle("GET /submissions/{submissionId}", NewGetSubmissionStatusHandler(store, studentAuth))
	mux.Handle("POST /labs/{labId}/publish", NewPublishLabHandler(store, studentAuth))
	mux.Handle("POST /verdicts/{verdictId}/review", NewReviewVerdictHandler(store, studentAuth))
	mux.Handle("POST /verdicts/{verdictId}/appeals", NewCreateAppealHandler(store, studentAuth))
	mux.Handle("POST /appeals/{appealId}/decision", NewDecideAppealHandler(store, studentAuth))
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
	before := call("GET", "/submissions/sub", "token-student-1", "", 200)
	if strings.Contains(before.Body.String(), `"deductions"`) || strings.Contains(before.Body.String(), `"score"`) {
		t.Fatalf("unpublished mark leaked: %s", before.Body)
	}
	call("POST", "/verdicts/v1/appeals", "token-student-1", `{"explanation":"I disagree"}`, 409)
	call("POST", "/verdicts/v1/appeals", "token-student-2", `{"explanation":"Not my code"}`, 404)
	call("POST", "/verdicts/v1/review", "token-ta-1", `{"verdict":"violation","reason":"Line 4 calls sort"}`, 200)
	call("POST", "/verdicts/v2/review", "token-ta-1", `{"verdict":"violation","reason":"No loop appears in the solution"}`, 200)
	call("POST", "/labs/lab/publish", "token-ta-1", "", 200)
	if _, err := store.CreateAppeal("v1", "u-stu1", "Too late", time.Now().Add(8*24*time.Hour)); err != errAppealExpired {
		t.Fatalf("appeal after seven days: %v", err)
	}
	call("GET", "/submissions/sub", "token-student-2", "", 404)
	var published struct {
		DeductionApplied float64                  `json:"deductionApplied"`
		Score            float64                  `json:"score"`
		Deductions       []PublishedDeductionItem `json:"deductions"`
		Appeals          []Appeal                 `json:"appeals"`
	}
	if err := json.Unmarshal(call("GET", "/submissions/sub", "token-student-1", "", 200).Body.Bytes(), &published); err != nil {
		t.Fatal(err)
	}
	if published.DeductionApplied != 5 || published.Score != 5 || len(published.Deductions) != 2 ||
		published.Deductions[0].ConstraintText != "Do not sort" || published.Deductions[0].Reason != "Line 4 calls sort" ||
		len(published.Deductions[0].Evidence) != 1 || published.Deductions[0].Evidence[0].Line != 4 {
		t.Fatalf("unexpected published details: %+v", published)
	}
	first := call("POST", "/verdicts/v1/appeals", "token-student-1", `{"explanation":"The helper sorts, not this line"}`, 201)
	var rejected Appeal
	if err := json.Unmarshal(first.Body.Bytes(), &rejected); err != nil {
		t.Fatal(err)
	}
	call("POST", "/appeals/"+rejected.ID+"/decision", "token-ta-2", `{"decision":"rejected","reason":"The line sorts"}`, 404)
	call("POST", "/appeals/"+rejected.ID+"/decision", "token-ta-1", `{"decision":"rejected","reason":"The line sorts"}`, 200)
	call("POST", "/verdicts/v1/appeals", "token-student-1", `{"explanation":"Try again"}`, 409)
	call("POST", "/appeals/"+rejected.ID+"/decision", "token-ta-1", `{"decision":"accepted","reason":"Changed mind"}`, 409)
	second := call("POST", "/verdicts/v2/appeals", "token-student-1", `{"explanation":"The loop is in a helper"}`, 201)
	var accepted Appeal
	if err := json.Unmarshal(second.Body.Bytes(), &accepted); err != nil {
		t.Fatal(err)
	}
	call("POST", "/appeals/"+accepted.ID+"/decision", "token-ta-1", `{"decision":"accepted","reason":"Helper contains the loop"}`, 200)
	if err := json.Unmarshal(call("GET", "/submissions/sub", "token-student-1", "", 200).Body.Bytes(), &published); err != nil {
		t.Fatal(err)
	}
	if published.Score != 7 || published.DeductionApplied != 3 || len(published.Deductions) != 1 || len(published.Appeals) != 2 ||
		published.Appeals[0].Status != "rejected" || published.Appeals[0].DecisionReason != "The line sorts" ||
		published.Appeals[1].Status != "accepted" || published.Appeals[1].DecidedBy != "ta-alice" {
		t.Fatalf("unexpected appeal outcome: %+v", published)
	}
}

func TestOnlyLatestSubmissionIsCounted(t *testing.T) {
	store := NewInMemoryStore()
	deadline := time.Now().Add(-time.Hour)
	store.AddLab(&Lab{ID: "lab", ClassID: "class-a", ClosesAt: deadline})
	store.AddConstraint(&Constraint{ID: "C1", LabID: "lab", Text: "No sort", Deduction: 3})
	for i, id := range []string{"older", "latest"} {
		status := "judged"
		if id == "older" {
			status = "queued"
		}
		store.Create(&Submission{ID: id, LabID: "lab", StudentID: "student", Status: status, Result: "accepted", CreatedAt: deadline.Add(-time.Duration(2-i) * time.Minute)}, "student", "lab", id, id)
		if err := store.SaveVerdict(&Verdict{ID: "v-" + id, SubmissionID: id, ConstraintID: "C1", Verdict: "violation", Evidence: []EvidenceLine{{Line: 1, Text: "sort();"}}}); err != nil {
			t.Fatal(err)
		}
	}
	store.Create(&Submission{ID: "late", LabID: "lab", StudentID: "student", Status: "judging", Result: "accepted", CreatedAt: deadline.Add(time.Minute)}, "student", "lab", "late", "late")
	if err := store.SaveVerdict(&Verdict{ID: "v-late", SubmissionID: "late", ConstraintID: "C1", Verdict: "violation"}); err != nil {
		t.Fatal(err)
	}
	items, err := store.ReviewItems("lab")
	if err != nil || len(items) != 1 || items[0].SubmissionID != "latest" {
		t.Fatalf("review queue includes superseded submission: %+v, %v", items, err)
	}
	if err := store.ReviewVerdict("v-latest", "violation"); err != nil {
		t.Fatal(err)
	}
	if err := store.PublishLab("lab"); err != nil {
		t.Fatal(err)
	}
	if amount, published, err := store.PublishedDeduction("older"); err != nil || published || amount != 0 {
		t.Fatalf("older submission got published mark: %v, %v, %v", amount, published, err)
	}
	if amount, published, err := store.PublishedDeduction("latest"); err != nil || !published || amount != 3 {
		t.Fatalf("latest submission mark: %v, %v, %v", amount, published, err)
	}
	if amount, published, err := store.PublishedDeduction("late"); err != nil || published || amount != 0 {
		t.Fatalf("late submission got published mark: %v, %v, %v", amount, published, err)
	}
}
