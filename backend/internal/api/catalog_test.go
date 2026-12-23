package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCatalogListsOnlyVisibleLabsAndOwnSubmissions(t *testing.T) {
	store, auth := setupTestEnvironment()
	accounts := auth.(BearerAuthenticator)
	accounts.Tokens["token-student-2"] = &User{ID: "u-stu2", Role: RoleStudent, ClassIDs: []string{"class-a"}}
	now := time.Now().UTC()
	store.AddLab(&Lab{ID: "open-a", ClassID: "class-a", Title: "Open A", OpensAt: now.Add(-time.Hour)})
	store.AddLab(&Lab{ID: "future-a", ClassID: "class-a", Title: "Future A", OpensAt: now.Add(time.Hour)})
	store.AddLab(&Lab{ID: "open-b", ClassID: "class-b", Title: "Open B", OpensAt: now.Add(-time.Hour)})
	store.Create(&Submission{ID: "own", LabID: "open-a", StudentID: "u-stu1", Filename: "mine.cpp", Code: "private code", Status: "judged", Result: "accepted", CreatedAt: now}, "u-stu1", "open-a", "own-key", "fp")
	store.Create(&Submission{ID: "other", LabID: "open-a", StudentID: "u-stu2", Filename: "other.cpp", Status: "judged", CreatedAt: now}, "u-stu2", "open-a", "other-key", "fp")
	mux := http.NewServeMux()
	mux.Handle("GET /labs", NewListLabsHandler(store, accounts))
	mux.Handle("GET /labs/{labId}/submissions", NewListSubmissionsHandler(store, accounts))
	call := func(path, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s as %s: got %d, want %d: %s", path, token, rec.Code, want, rec.Body)
		}
		return rec
	}
	call("/labs", "", http.StatusUnauthorized)
	var labs struct {
		Items []LabSummary `json:"items"`
	}
	if err := json.Unmarshal(call("/labs", "token-student-1", http.StatusOK).Body.Bytes(), &labs); err != nil {
		t.Fatal(err)
	}
	if len(labs.Items) != 1 || labs.Items[0].ID != "open-a" {
		t.Fatalf("student saw wrong labs: %+v", labs.Items)
	}
	if err := json.Unmarshal(call("/labs", "token-ta-1", http.StatusOK).Body.Bytes(), &labs); err != nil {
		t.Fatal(err)
	}
	if len(labs.Items) != 2 {
		t.Fatalf("TA should see both class-a labs: %+v", labs.Items)
	}
	if err := json.Unmarshal(call("/labs", "token-ta-2", http.StatusOK).Body.Bytes(), &labs); err != nil {
		t.Fatal(err)
	}
	if len(labs.Items) != 1 || labs.Items[0].ID != "open-b" {
		t.Fatalf("other TA saw wrong labs: %+v", labs.Items)
	}
	call("/labs/open-a/submissions", "", http.StatusUnauthorized)
	call("/labs/open-a/submissions", "token-ta-1", http.StatusForbidden)
	call("/labs/open-b/submissions", "token-student-1", http.StatusNotFound)
	call("/labs/future-a/submissions", "token-student-1", http.StatusNotFound)
	response := call("/labs/open-a/submissions", "token-student-1", http.StatusOK)
	if strings.Contains(response.Body.String(), "private code") || strings.Contains(response.Body.String(), "other.cpp") {
		t.Fatalf("list exposed private data: %s", response.Body)
	}
	var subs struct {
		Items []SubmissionSummary `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &subs); err != nil {
		t.Fatal(err)
	}
	if len(subs.Items) != 1 || subs.Items[0].ID != "own" {
		t.Fatalf("student saw wrong submissions: %+v", subs.Items)
	}
}
