package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func setupTestEnvironment() (*InMemoryStore, Authenticator) {
	store := NewInMemoryStore()
	auth := BearerAuthenticator{Tokens: map[string]*User{
		"token-ta-1":      {ID: "ta-alice", Role: RoleTA, ClassIDs: []string{"class-a"}},
		"token-ta-2":      {ID: "ta-bob", Role: RoleTA, ClassIDs: []string{"class-b"}},
		"token-student-1": {ID: "u-stu1", Role: RoleStudent, ClassIDs: []string{"class-a"}},
		"token-student-2": {ID: "u-stu2", Role: RoleStudent, ClassIDs: []string{"class-a"}},
	}}
	return store, auth
}

func TestReviewQueue_AuthorizationAndOwnership(t *testing.T) {
	store, auth := setupTestEnvironment()
	labID := "7c9e6679-7425-40de-944b-e07fc1f90ae7"

	store.AddLab(&Lab{
		ID:       labID,
		ClassID:  "class-a",
		OpensAt:  time.Now().Add(-1 * time.Hour),
		ClosesAt: time.Now().Add(1 * time.Hour),
	})

	store.AddConstraint(&Constraint{
		ID:        "C1",
		LabID:     labID,
		Text:      "Do not use `std::sort`",
		Deduction: 3.0,
	})

	subID := "sub-1"
	store.Create(&Submission{
		ID:        subID,
		LabID:     labID,
		StudentID: "u-stu1",
		Filename:  "sort.cpp",
		Status:    "judged",
		CreatedAt: time.Now().UTC(),
	}, "u-stu1", labID, "key-1", "fp-1")

	_ = store.SaveVerdict(&Verdict{
		ID:           "v-1",
		SubmissionID: subID,
		ConstraintID: "C1",
		Verdict:      "violation",
		Evidence:     []EvidenceLine{{Line: 12, Text: "std::sort(a, a + n);"}},
		ReviewedByTA: false,
		CreatedAt:    time.Now().UTC(),
	})

	handler := NewReviewQueueHandler(store, auth)

	// Case 1: TA of class-a requests review queue -> 200 OK
	req1 := httptest.NewRequest(http.MethodGet, "/labs/"+labID+"/review-queue", nil)
	req1.SetPathValue("labId", labID)
	req1.Header.Set("Authorization", "Bearer token-ta-1")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for class TA, got %d", rec1.Code)
	}

	var resp ReviewQueueResponse
	if err := json.NewDecoder(rec1.Body).Decode(&resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if len(resp.Items) != 1 {
		t.Fatalf("expected 1 item in review queue, got %d", len(resp.Items))
	}
	if resp.Items[0].Verdict != "violation" {
		t.Errorf("expected verdict 'violation', got %q", resp.Items[0].Verdict)
	}

	// Case 2: TA of another class (class-b) requests review queue -> 404 Not Found (privacy rule)
	req2 := httptest.NewRequest(http.MethodGet, "/labs/"+labID+"/review-queue", nil)
	req2.SetPathValue("labId", labID)
	req2.Header.Set("Authorization", "Bearer token-ta-2")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for TA of another class, got %d", rec2.Code)
	}

	// Case 3: Student requests review queue -> 403 Forbidden
	req3 := httptest.NewRequest(http.MethodGet, "/labs/"+labID+"/review-queue", nil)
	req3.SetPathValue("labId", labID)
	req3.Header.Set("Authorization", "Bearer token-student-1")
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for student, got %d", rec3.Code)
	}
}

func TestReviewVerdictAndPublishEnforcement(t *testing.T) {
	store, auth := setupTestEnvironment()
	labID := "7c9e6679-7425-40de-944b-e07fc1f90ae7"

	store.AddLab(&Lab{
		ID:       labID,
		ClassID:  "class-a",
		OpensAt:  time.Now().Add(-1 * time.Hour),
		ClosesAt: time.Now().Add(1 * time.Hour),
	})

	subID := "sub-pub-test"
	store.Create(&Submission{
		ID:        subID,
		LabID:     labID,
		StudentID: "u-stu1",
		Status:    "judged",
		CreatedAt: time.Now().UTC(),
	}, "u-stu1", labID, "key-p1", "fp-p1")

	verdictID := "v-unreviewed-pub"
	_ = store.SaveVerdict(&Verdict{
		ID:           verdictID,
		SubmissionID: subID,
		ConstraintID: "C1",
		Verdict:      "violation",
		ReviewedByTA: false,
		CreatedAt:    time.Now().UTC(),
	})

	pubHandler := NewPublishLabHandler(store, auth)
	reviewHandler := NewReviewVerdictHandler(store, auth)

	otherTA := httptest.NewRequest(http.MethodPost, "/verdicts/"+verdictID+"/review", bytes.NewBufferString(`{"deduction":3}`))
	otherTA.SetPathValue("verdictId", verdictID)
	otherTA.Header.Set("Authorization", "Bearer token-ta-2")
	otherTAResponse := httptest.NewRecorder()
	reviewHandler.ServeHTTP(otherTAResponse, otherTA)
	if otherTAResponse.Code != http.StatusNotFound {
		t.Fatalf("cross-class review returned %d, want 404", otherTAResponse.Code)
	}

	// 1. Try to publish before reviewing -> must refuse with 409 Conflict
	pubReq1 := httptest.NewRequest(http.MethodPost, "/labs/"+labID+"/publish", nil)
	pubReq1.SetPathValue("labId", labID)
	pubReq1.Header.Set("Authorization", "Bearer token-ta-1")
	pubRec1 := httptest.NewRecorder()
	pubHandler.ServeHTTP(pubRec1, pubReq1)

	if pubRec1.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when publishing with unreviewed verdicts, got %d", pubRec1.Code)
	}

	// 2. TA reviews verdict and sets deduction
	revBody := bytes.NewBufferString(`{"deduction": 3.0}`)
	revReq := httptest.NewRequest(http.MethodPost, "/verdicts/"+verdictID+"/review", revBody)
	revReq.SetPathValue("verdictId", verdictID)
	revReq.Header.Set("Authorization", "Bearer token-ta-1")
	revRec := httptest.NewRecorder()
	reviewHandler.ServeHTTP(revRec, revReq)

	if revRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK on review verdict, got %d", revRec.Code)
	}

	// 3. Now publish must succeed
	pubReq2 := httptest.NewRequest(http.MethodPost, "/labs/"+labID+"/publish", nil)
	pubReq2.SetPathValue("labId", labID)
	pubReq2.Header.Set("Authorization", "Bearer token-ta-1")
	pubRec2 := httptest.NewRecorder()
	pubHandler.ServeHTTP(pubRec2, pubReq2)

	if pubRec2.Code != http.StatusOK {
		t.Fatalf("expected 200 OK after reviewing, got %d", pubRec2.Code)
	}
}

func TestReviewQueueIncludesUnreviewedPass(t *testing.T) {
	store, auth := setupTestEnvironment()
	store.AddLab(&Lab{ID: "lab", ClassID: "class-a"})
	store.Create(&Submission{ID: "sub", LabID: "lab", Status: "judged"}, "student", "lab", "key", "fingerprint")
	if err := store.SaveVerdict(&Verdict{ID: "pass", SubmissionID: "sub", Verdict: "pass"}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/labs/lab/review-queue", nil)
	req.SetPathValue("labId", "lab")
	req.Header.Set("Authorization", "Bearer token-ta-1")
	rec := httptest.NewRecorder()
	NewReviewQueueHandler(store, auth).ServeHTTP(rec, req)
	var response ReviewQueueResponse
	if err := json.NewDecoder(rec.Body).Decode(&response); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || len(response.Items) != 1 || response.Items[0].Verdict != "pass" {
		t.Fatalf("got HTTP %d with items %+v, want one pass", rec.Code, response.Items)
	}
	if err := store.PublishLab("lab"); err == nil {
		t.Fatal("published a lab with an unreviewed pass")
	}
}

func TestStudentSubmissionPolling_BeforePublish(t *testing.T) {
	store, auth := setupTestEnvironment()
	subID := "sub-poll-1"
	labID := "lab-poll"

	store.Create(&Submission{
		ID:        subID,
		LabID:     labID,
		StudentID: "u-stu1",
		Filename:  "merge.cpp",
		Status:    "judged",
		CreatedAt: time.Now().UTC(),
	}, "u-stu1", labID, "key-poll", "fp-poll")

	handler := NewGetSubmissionStatusHandler(store, auth)

	req := httptest.NewRequest(http.MethodGet, "/submissions/"+subID, nil)
	req.SetPathValue("submissionId", subID)
	req.Header.Set("Authorization", "Bearer token-student-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rec.Code)
	}

	var resp map[string]interface{}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode failed: %v", err)
	}
	if resp["status"] != "judged" {
		t.Errorf("expected status 'judged', got %v", resp["status"])
	}
	// Verify verdict is NOT revealed to student before publish
	if _, hasVerdict := resp["verdict"]; hasVerdict {
		t.Error("verdict revealed to student before marks are published!")
	}
}
