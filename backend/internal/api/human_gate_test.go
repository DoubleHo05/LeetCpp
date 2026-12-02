package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestSampledQueueAndPublishAPI(t *testing.T) {
	const lab = "seed-lab"
	store, auth := setupTestEnvironment()
	store.AddLab(&Lab{ID: lab, ClassID: "class-a"})
	store.Create(&Submission{ID: "sub", LabID: lab, StudentID: "u-stu1", Status: "judged"}, "u-stu1", lab, "key", "fp")
	add := func(id, verdict string) {
		t.Helper()
		if err := store.SaveVerdict(&Verdict{ID: id, SubmissionID: "sub", ConstraintID: id, Verdict: verdict}); err != nil {
			t.Fatal(err)
		}
	}
	add("violation", "violation")
	add("unsure", "unsure")
	mux := http.NewServeMux()
	mux.Handle("GET /labs/{labId}/review-queue", NewReviewQueueHandler(store, auth))
	mux.Handle("POST /labs/{labId}/publish", NewPublishLabHandler(store, auth))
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
	const ta = "token-ta-1"
	queue := func() []string {
		t.Helper()
		rec := call("GET", "/labs/"+lab+"/review-queue", ta, "", 200)
		var response ReviewQueueResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, item := range response.Items {
			ids = append(ids, item.VerdictID)
		}
		slices.Sort(ids)
		return ids
	}
	for n := 0; n <= 11; n++ {
		if n > 0 {
			add(fmt.Sprintf("pass-%d", n-1), "pass")
		}
		if ids := queue(); len(ids) != 2+(n+9)/10 || !slices.Contains(ids, "unsure") || !slices.Contains(ids, "violation") {
			t.Fatalf("%d passes: unexpected queue %v", n, ids)
		}
	}
	want := []string{"pass-10", "pass-3", "unsure", "violation"}
	const publish = "/labs/" + lab + "/publish"
	for _, id := range want {
		if ids := queue(); !slices.Equal(ids, want) {
			t.Fatalf("fixed seed queue %v, want %v", ids, want)
		}
		call("POST", publish, ta, "", 409)
		body := `{"deduction":0}`
		if id == "violation" {
			body = `{"deduction":2.5}`
		}
		call("POST", "/verdicts/"+id+"/review", ta, body, 200)
	}
	before := call("GET", "/submissions/sub", "token-student-1", "", 200)
	if strings.Contains(before.Body.String(), `"deductionApplied"`) {
		t.Fatalf("unpublished deduction exposed: %s", before.Body)
	}
	call("POST", publish, "token-student-1", "", 403)
	call("POST", publish, "token-ta-2", "", 404)
	state, _ := store.Lab(lab)
	if state.Published {
		t.Fatal("unauthorized request published marks")
	}
	call("POST", publish, ta, "", 200)
	state, _ = store.Lab(lab)
	if !state.Published {
		t.Fatal("reviewed lab still unpublished")
	}
	after := call("GET", "/submissions/sub", "token-student-1", "", 200)
	var result struct{ DeductionApplied *float64 }
	if err := json.Unmarshal(after.Body.Bytes(), &result); err != nil || result.DeductionApplied == nil || *result.DeductionApplied != 2.5 {
		t.Fatalf("expected the TA's published deduction: %s", after.Body)
	}
}
