package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
)

func main() {
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	store := api.NewInMemoryStore()
	auth := api.BearerAuthenticator{Tokens: map[string]*api.User{
		// Test accounts required by rubric & PA3.md:
		// 1 admin, 2 TAs in two different classes, 2 students in the first TA's class
		"admin-token": {ID: "admin-root", Role: api.RoleAdmin, ClassIDs: []string{"class-a", "class-b"}},
		"ta-class-a":  {ID: "ta-alice", Role: api.RoleTA, ClassIDs: []string{"class-a"}},
		"ta-class-b":  {ID: "ta-bob", Role: api.RoleTA, ClassIDs: []string{"class-b"}},
		"student-1":   {ID: "stu-001", Role: api.RoleStudent, ClassIDs: []string{"class-a"}},
		"student-2":   {ID: "stu-002", Role: api.RoleStudent, ClassIDs: []string{"class-a"}},
	}}

	mux := http.NewServeMux()
	mux.Handle("POST /labs", api.NewCreateLabHandler(store, auth))
	mux.Handle("POST /labs/{labId}/submissions", api.NewSubmitHandler(store, auth, time.Now))
	mux.Handle("GET /labs/{labId}/review-queue", api.NewReviewQueueHandler(store, auth))
	mux.Handle("POST /verdicts/{verdictId}/review", api.NewReviewVerdictHandler(store, auth))
	mux.Handle("POST /labs/{labId}/publish", api.NewPublishLabHandler(store, auth))
	mux.Handle("GET /submissions/{submissionId}", api.NewGetSubmissionStatusHandler(store, auth))

	log.Printf("LeeTKOB API listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
