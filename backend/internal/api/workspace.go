package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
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

type deductionDetail struct {
	VerdictID  string         `json:"verdictId"`
	Constraint string         `json:"constraint"`
	Amount     float64        `json:"amount"`
	Evidence   []EvidenceLine `json:"evidence"`
	Reason     string         `json:"reason"`
	CanAppeal  bool           `json:"canAppeal"`
}

type appealView struct {
	VerdictID         string     `json:"verdictId"`
	SubmissionID      string     `json:"submissionId"`
	Constraint        string     `json:"constraint"`
	OriginalDeduction float64    `json:"originalDeduction"`
	Explanation       string     `json:"explanation"`
	Status            string     `json:"status"`
	CreatedAt         time.Time  `json:"createdAt"`
	DecidedAt         *time.Time `json:"decidedAt,omitempty"`
	DecidedBy         string     `json:"decidedBy,omitempty"`
	DecisionReason    string     `json:"decisionReason,omitempty"`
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

func (s *PostgresStore) publishedDetails(submissionID, studentID string) ([]deductionDetail, error) {
	rows, err := s.db.Query(`SELECT v.id, c.text, v.deduction_applied, v.evidence, v.review_reason,
		COALESCE(l.published_at >= NOW() - INTERVAL '7 days', false) AND a.verdict_id IS NULL
		FROM verdicts v JOIN submissions s ON s.id = v.submission_id
		JOIN labs l ON l.id = s.lab_id
		JOIN constraints c ON c.lab_id = l.id AND c.id = v.constraint_id
		LEFT JOIN appeals a ON a.verdict_id = v.id
		WHERE s.id = $1 AND s.student_id = $2 AND l.published AND v.reviewed_by_ta AND v.deduction_applied > 0
		ORDER BY v.constraint_id`, submissionID, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []deductionDetail{}
	for rows.Next() {
		var item deductionDetail
		var evidence []byte
		if err := rows.Scan(&item.VerdictID, &item.Constraint, &item.Amount, &evidence, &item.Reason, &item.CanAppeal); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(evidence, &item.Evidence); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) labAppeals(labID string, user *User) ([]appealView, error) {
	rows, err := s.db.Query(`SELECT a.verdict_id, s.id, c.text, a.original_deduction, a.explanation, a.status,
		a.created_at, a.decided_at, COALESCE(a.decided_by, ''), COALESCE(a.decision_reason, '')
		FROM appeals a JOIN verdicts v ON v.id = a.verdict_id
		JOIN submissions s ON s.id = v.submission_id
		JOIN constraints c ON c.lab_id = s.lab_id AND c.id = v.constraint_id
		WHERE s.lab_id = $1 AND ($2 <> 'student' OR s.student_id = $3)
		ORDER BY (a.status = 'pending') DESC, a.created_at DESC`, labID, user.Role, user.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []appealView{}
	for rows.Next() {
		var item appealView
		if err := rows.Scan(&item.VerdictID, &item.SubmissionID, &item.Constraint, &item.OriginalDeduction,
			&item.Explanation, &item.Status, &item.CreatedAt, &item.DecidedAt, &item.DecidedBy, &item.DecisionReason); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

var errAppealWindow = errors.New("appeals require a published deduction within seven days of publication")
var errAppealExists = errors.New("a deduction can be appealed only once")
var errAppealDecided = errors.New("this appeal already has a decision")

func (s *PostgresStore) createAppeal(verdictID, studentID, explanation string) error {
	return s.transaction(func(tx *sql.Tx) error {
		var open bool
		var deduction float64
		err := tx.QueryRow(`SELECT l.published AND COALESCE(l.published_at >= NOW() - INTERVAL '7 days', false), v.deduction_applied
			FROM verdicts v JOIN submissions s ON s.id = v.submission_id JOIN labs l ON l.id = s.lab_id
			WHERE v.id::text = $1 AND s.student_id = $2 AND v.reviewed_by_ta FOR UPDATE OF v`,
			verdictID, studentID).Scan(&open, &deduction)
		if err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM appeals WHERE verdict_id::text = $1)`, verdictID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return errAppealExists
		}
		if !open || deduction <= 0 {
			return errAppealWindow
		}
		_, err = tx.Exec(`INSERT INTO appeals (verdict_id, explanation, original_deduction) VALUES ($1, $2, $3)`, verdictID, explanation, deduction)
		return err
	})
}

func (s *PostgresStore) decideAppeal(verdictID string, user *User, decision, reason string) error {
	return s.transaction(func(tx *sql.Tx) error {
		var status string
		err := tx.QueryRow(`SELECT a.status FROM appeals a JOIN verdicts v ON v.id = a.verdict_id
			JOIN submissions s ON s.id = v.submission_id JOIN labs l ON l.id = s.lab_id
			WHERE a.verdict_id::text = $1 AND l.class_id = ANY($2::text[]) FOR UPDATE OF a`, verdictID, user.ClassIDs).Scan(&status)
		if err != nil {
			return err
		}
		if status != "pending" {
			return errAppealDecided
		}
		if _, err := tx.Exec(`UPDATE appeals SET status = $2, decided_by = $3, decision_reason = $4, decided_at = NOW()
			WHERE verdict_id = $1`, verdictID, decision, user.ID, reason); err != nil {
			return err
		}
		if decision == "accepted" {
			_, err = tx.Exec(`UPDATE verdicts SET deduction_applied = 0 WHERE id = $1`, verdictID)
		}
		return err
	})
}

func workspaceJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func workspaceFailure(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeProblem(w, r, http.StatusNotFound, "appeal-target-not-found", "Not Found", "appeal target is not visible to you")
	case errors.Is(err, errAppealWindow):
		writeProblem(w, r, http.StatusConflict, "appeal-window-closed", "Conflict", err.Error())
	case errors.Is(err, errAppealExists):
		writeProblem(w, r, http.StatusConflict, "appeal-already-exists", "Conflict", err.Error())
	case errors.Is(err, errAppealDecided):
		writeProblem(w, r, http.StatusConflict, "appeal-already-decided", "Conflict", err.Error())
	default:
		writeProblem(w, r, http.StatusServiceUnavailable, "workspace-unavailable", "Service Unavailable", "could not complete this workspace request")
	}
}

type workspaceStore interface {
	Lab(string) (*Lab, bool)
	workspace(*User) (workspace, error)
	listSubmissions(string, *string) ([]submissionSummary, error)
	GetSubmission(string) (*Submission, bool)
	labAppeals(string, *User) ([]appealView, error)
	createAppeal(string, string, string) error
	decideAppeal(string, *User, string, string) error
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
			workspaceFailure(w, r, err)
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
			workspaceFailure(w, r, err)
			return
		}
		workspaceJSON(w, http.StatusOK, view)
	})
	register("GET /labs/{labId}/my-submissions", RoleStudent, func(w http.ResponseWriter, r *http.Request, user *User) {
		items, err := store.listSubmissions(r.PathValue("labId"), &user.ID)
		if err != nil {
			workspaceFailure(w, r, err)
			return
		}
		workspaceJSON(w, http.StatusOK, items)
	})
	register("GET /labs/{labId}/appeals", "", func(w http.ResponseWriter, r *http.Request, user *User) {
		items, err := store.labAppeals(r.PathValue("labId"), user)
		if err != nil {
			workspaceFailure(w, r, err)
			return
		}
		workspaceJSON(w, http.StatusOK, items)
	})
	register("POST /verdicts/{verdictId}/appeal", RoleStudent, func(w http.ResponseWriter, r *http.Request, user *User) {
		var req struct {
			Explanation string `json:"explanation"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req)
		req.Explanation = strings.TrimSpace(req.Explanation)
		if err != nil || req.Explanation == "" || len([]rune(req.Explanation)) > 2000 {
			writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "provide an explanation of up to 2000 characters")
			return
		}
		if err := store.createAppeal(r.PathValue("verdictId"), user.ID, req.Explanation); err != nil {
			workspaceFailure(w, r, err)
			return
		}
		workspaceJSON(w, http.StatusCreated, map[string]string{"status": "pending"})
	})
	register("POST /appeals/{verdictId}/decision", RoleTA, func(w http.ResponseWriter, r *http.Request, user *User) {
		var req struct {
			Decision string `json:"decision"`
			Reason   string `json:"reason"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req)
		req.Reason = strings.TrimSpace(req.Reason)
		if err != nil || (req.Decision != "accepted" && req.Decision != "rejected") || req.Reason == "" || len([]rune(req.Reason)) > 2000 {
			writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "provide an accepted or rejected decision with a reason of up to 2000 characters")
			return
		}
		if err := store.decideAppeal(r.PathValue("verdictId"), user, req.Decision, req.Reason); err != nil {
			workspaceFailure(w, r, err)
			return
		}
		workspaceJSON(w, http.StatusOK, map[string]string{"status": req.Decision})
	})
}
