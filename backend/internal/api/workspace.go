package api

import (
	"encoding/json"

	"net/http"

	"time"
)

type workspace struct {
	UserID   string   `json:"userId"`
	Role     Role     `json:"role"`
	ClassIDs []string `json:"classIds"`
	Labs     []Lab    `json:"labs"`
}

type submissionSummary struct {
	StudentID string    `json:"studentId"`
	ID        string    `json:"id"`
	Filename  string    `json:"filename"`
	Status    string    `json:"status"`
	Result    string    `json:"result,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *PostgresStore) workspace(user *User) (workspace, error) {
	view := workspace{UserID: user.ID, Role: user.Role, ClassIDs: append([]string{}, user.ClassIDs...), Labs: []Lab{}}
	rows, err := s.db.Query(`
		SELECT id, class_id, title, opens_at, closes_at, published FROM labs
		WHERE ($1 = 'admin' OR class_id = ANY($2::text[])) AND ($1 <> 'student' OR opens_at <= NOW())
		ORDER BY published, closes_at DESC, id`, user.Role, view.ClassIDs)
	if err != nil {
		return view, err
	}
	defer rows.Close()
	for rows.Next() {
		var lab Lab
		if err := rows.Scan(&lab.ID, &lab.ClassID, &lab.Title, &lab.OpensAt, &lab.ClosesAt, &lab.Published); err != nil {
			return view, err
		}
		view.Labs = append(view.Labs, lab)
	}
	return view, rows.Err()
}

func (s *PostgresStore) listSubmissions(labID string, studentID *string) ([]submissionSummary, error) {
	rows, err := s.db.Query(`SELECT id, student_id, filename, status, COALESCE(result, ''), created_at
		FROM submissions WHERE lab_id::text = $1 AND ($2::text IS NULL OR student_id = $2) ORDER BY created_at DESC, id DESC`, labID, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []submissionSummary{}
	for rows.Next() {
		var item submissionSummary
		if err := rows.Scan(&item.ID, &item.StudentID, &item.Filename, &item.Status, &item.Result, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func workspaceJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func workspaceFailure(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, r, http.StatusServiceUnavailable, "workspace-unavailable", "Service Unavailable", "could not complete this workspace request")
}

type workspaceStore interface {
	Lab(string) (*Lab, bool)
	workspace(*User) (workspace, error)
	listSubmissions(string, *string) ([]submissionSummary, error)
	GetSubmission(string) (*Submission, bool)
}

func RegisterWorkspace(mux *http.ServeMux, store workspaceStore, auth Authenticator) {
	register := func(pattern string, role Role, handler func(http.ResponseWriter, *http.Request, *User)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			user, ok := auth.Authenticate(r)
			if !ok {
				writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "select a valid demo account")
				return
			}
			if role != "" && user.Role != role {
				writeProblem(w, r, http.StatusForbidden, "role-not-allowed", "Forbidden", "this account cannot perform this action")
				return
			}
			if labID := r.PathValue("labId"); labID != "" {
				lab, found := store.Lab(labID)
				if !found || (user.Role != RoleAdmin && !user.MemberOf(lab.ClassID)) ||
					(user.Role == RoleStudent && time.Now().Before(lab.OpensAt)) {
					writeProblem(w, r, http.StatusNotFound, "lab-not-found", "Not Found", "this lab is not visible to you")
					return
				}
			}
			handler(w, r, user)
		})
	}
	registerStaff := func(pattern string, handler func(http.ResponseWriter, *http.Request)) {
		register(pattern, "", func(w http.ResponseWriter, r *http.Request, user *User) {
			if user.Role != RoleTA && user.Role != RoleAdmin {
				writeProblem(w, r, http.StatusForbidden, "role-not-allowed", "Forbidden", "only staff can view the lab submissions")
				return
			}
			handler(w, r)
		})
	}
	registerStaff("GET /labs/{labId}/staff-submissions", func(w http.ResponseWriter, r *http.Request) {
		items, err := store.listSubmissions(r.PathValue("labId"), nil)
		if err != nil {
			workspaceFailure(w, r)
			return
		}
		workspaceJSON(w, http.StatusOK, items)
	})
	registerStaff("GET /labs/{labId}/staff-submissions/{submissionId}", func(w http.ResponseWriter, r *http.Request) {
		sub, ok := store.GetSubmission(r.PathValue("submissionId"))
		if !ok || sub.LabID != r.PathValue("labId") {
			writeProblem(w, r, http.StatusNotFound, "submission-not-found", "Not Found", "this submission is not visible in this lab")
			return
		}
		workspaceJSON(w, http.StatusOK, struct {
			submissionSummary
			Source      string   `json:"source"`
			TestResults []string `json:"testResults,omitempty"`
		}{
			submissionSummary: submissionSummary{ID: sub.ID, StudentID: sub.StudentID, Filename: sub.Filename,
				Status: sub.Status, Result: sub.Result, CreatedAt: sub.CreatedAt},
			Source:      sub.Code,
			TestResults: sub.TestResults,
		})
	})
	register("GET /workspace", "", func(w http.ResponseWriter, r *http.Request, user *User) {
		view, err := store.workspace(user)
		if err != nil {
			workspaceFailure(w, r)
			return
		}
		workspaceJSON(w, http.StatusOK, view)
	})
	register("GET /labs/{labId}/my-submissions", RoleStudent, func(w http.ResponseWriter, r *http.Request, user *User) {
		items, err := store.listSubmissions(r.PathValue("labId"), &user.ID)
		if err != nil {
			workspaceFailure(w, r)
			return
		}
		workspaceJSON(w, http.StatusOK, items)
	})
}
