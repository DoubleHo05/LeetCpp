package api

import (
	"encoding/json"
	"net/http"
	"time"
)

// LabSummary contains only the fields needed to find a lab again.
type LabSummary struct {
	ID        string    `json:"id"`
	ClassID   string    `json:"classId"`
	Title     string    `json:"title"`
	OpensAt   time.Time `json:"opensAt"`
	ClosesAt  time.Time `json:"closesAt"`
	Published bool      `json:"published"`
}

// NewListLabsHandler lists labs visible to the caller, without test cases.
func NewListLabsHandler(store Store, auth Authenticator) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.Authenticate(r)
		if !ok {
			writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing valid credentials")
			return
		}
		labs, err := store.ListLabs()
		if err != nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "lab-unavailable", "Lab Unavailable", "could not list labs")
			return
		}
		items := []LabSummary{}
		for _, lab := range labs {
			if user.Role != RoleAdmin && !user.MemberOf(lab.ClassID) {
				continue
			}
			if user.Role == RoleStudent && time.Now().Before(lab.OpensAt) {
				continue
			}
			items = append(items, LabSummary{
				ID: lab.ID, ClassID: lab.ClassID, Title: lab.Title,
				OpensAt: lab.OpensAt, ClosesAt: lab.ClosesAt, Published: lab.Published,
			})
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string][]LabSummary{"items": items})
	})
}

// NewListSubmissionsHandler lists a student's own submissions in one lab.
func NewListSubmissionsHandler(store Store, auth Authenticator) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.Authenticate(r)
		if !ok {
			writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing valid credentials")
			return
		}
		if user.Role != RoleStudent {
			writeProblem(w, r, http.StatusForbidden, "role-not-allowed", "Forbidden", "only students can list their submissions")
			return
		}
		labID := r.PathValue("labId")
		lab, ok := store.Lab(labID)
		if !ok || !user.MemberOf(lab.ClassID) || time.Now().Before(lab.OpensAt) {
			writeProblem(w, r, http.StatusNotFound, "lab-not-found", "Lab Not Found", "the requested lab was not found")
			return
		}
		items, err := store.ListSubmissions(labID, user.ID)
		if err != nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "submission-unavailable", "Submission Unavailable", "could not list submissions")
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string][]SubmissionSummary{"items": items})
	})
}
