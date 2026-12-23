package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
	"github.com/DoubleHo05/LeetCpp/backend/internal/appdb"
)

func main() {
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = "8080"
		}
		addr = ":" + port
	}

	db, err := appdb.Open()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	store := api.NewPostgresStore(db)
	auth := api.BearerAuthenticator{Tokens: map[string]*api.User{
		// Test accounts required by rubric & PA3.md:
		// 1 admin, 2 TAs in two different classes, 2 students in the first TA's class
		"admin-token": {ID: "admin-root", Role: api.RoleAdmin, ClassIDs: []string{"class-a", "class-b"}},
		"ta-class-a":  {ID: "ta-alice", Role: api.RoleTA, ClassIDs: []string{"class-a"}},
		"ta-class-b":  {ID: "ta-bob", Role: api.RoleTA, ClassIDs: []string{"class-b"}},
		"student-1":   {ID: "stu-001", Role: api.RoleStudent, ClassIDs: []string{"class-a"}},
		"student-2":   {ID: "stu-002", Role: api.RoleStudent, ClassIDs: []string{"class-a"}},
	}}
	if raw := os.Getenv("LOAD_STUDENT_TOKENS"); raw != "" {
		var tokens []string
		if err := json.Unmarshal([]byte(raw), &tokens); err != nil || len(tokens) != 80 {
			log.Fatal("LOAD_STUDENT_TOKENS must be a JSON array of 80 distinct tokens")
		}
		for i, token := range tokens {
			if token == "" || auth.Tokens[token] != nil {
				log.Fatal("LOAD_STUDENT_TOKENS contains an empty or duplicate token")
			}
			auth.Tokens[token] = &api.User{
				ID: fmt.Sprintf("load-student-%02d", i+1), Role: api.RoleStudent,
				ClassIDs: []string{"class-a"},
			}
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			http.Error(w, "database unavailable", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /version", func(w http.ResponseWriter, r *http.Request) {
		commit := os.Getenv("DEPLOY_COMMIT_SHA")
		if commit == "" {
			if info, ok := debug.ReadBuildInfo(); ok {
				for _, setting := range info.Settings {
					if setting.Key == "vcs.revision" {
						commit = setting.Value
						break
					}
				}
			}
		}
		if commit == "" {
			commit = "unknown"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"commit": commit})
	})
	mux.Handle("GET /labs/{labId}", api.NewGetLabHandler(store, auth))
	mux.Handle("GET /labs", api.NewListLabsHandler(store, auth))
	mux.Handle("POST /labs", api.NewCreateLabHandler(store, auth))
	mux.Handle("GET /labs/{labId}/submissions", api.NewListSubmissionsHandler(store, auth))
	mux.Handle("POST /labs/{labId}/submissions", api.NewSubmitHandler(store, auth, time.Now))
	mux.Handle("GET /labs/{labId}/review-queue", api.NewReviewQueueHandler(store, auth))
	mux.Handle("POST /verdicts/{verdictId}/review", api.NewReviewVerdictHandler(store, auth))
	mux.Handle("POST /labs/{labId}/publish", api.NewPublishLabHandler(store, auth))
	mux.Handle("GET /submissions/{submissionId}", api.NewGetSubmissionStatusHandler(store, auth))
	mux.Handle("POST /verdicts/{verdictId}/appeals", api.NewCreateAppealHandler(store, auth))
	mux.Handle("GET /labs/{labId}/appeals", api.NewListAppealsHandler(store, auth))
	mux.Handle("POST /appeals/{appealId}/decision", api.NewDecideAppealHandler(store, auth))

	log.Printf("LeeTKOB API listening on %s", addr)
	server := &http.Server{
		Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute,
	}
	log.Fatal(server.ListenAndServe())
}
