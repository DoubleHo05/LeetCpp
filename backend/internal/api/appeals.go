package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
)

var (
	errAppealNotFound   = errors.New("appeal not found")
	errAppealNotOpen    = errors.New("lab is not published")
	errAppealExpired    = errors.New("appeal window has closed")
	errAppealDuplicate  = errors.New("deduction already appealed")
	errAppealClosed     = errors.New("appeal already decided")
	errAppealNotAllowed = errors.New("deduction cannot be appealed")
)

// Appeal is one student's request to remove one published deduction.
type Appeal struct {
	ID             string     `json:"id"`
	VerdictID      string     `json:"verdictId"`
	SubmissionID   string     `json:"submissionId"`
	StudentID      string     `json:"studentId"`
	Explanation    string     `json:"explanation"`
	Status         string     `json:"status"`
	DecisionReason string     `json:"decisionReason,omitempty"`
	DecidedBy      string     `json:"decidedBy,omitempty"`
	PriorDeduction float64    `json:"priorDeduction"`
	NewDeduction   float64    `json:"newDeduction"`
	CreatedAt      time.Time  `json:"createdAt"`
	DecidedAt      *time.Time `json:"decidedAt,omitempty"`
}

func (s *InMemoryStore) CreateAppeal(verdictID, studentID, explanation string, now time.Time) (*Appeal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.verdictByID[verdictID]
	if v == nil {
		return nil, errAppealNotFound
	}
	sub := s.subs[v.SubmissionID]
	if sub == nil || sub.StudentID != studentID {
		return nil, errAppealNotFound
	}
	if s.latestSubmissionLocked(sub.LabID, sub.StudentID) != sub {
		return nil, errAppealNotAllowed
	}
	lab := s.labs[sub.LabID]
	if lab == nil || !lab.Published || lab.PublishedAt == nil {
		return nil, errAppealNotOpen
	}
	if now.After(lab.PublishedAt.Add(7 * 24 * time.Hour)) {
		return nil, errAppealExpired
	}
	if v.Verdict != "violation" || !v.ReviewedByTA || v.DeductionApplied <= 0 {
		return nil, errAppealNotAllowed
	}
	if s.appealByVerdict[verdictID] != nil {
		return nil, errAppealDuplicate
	}
	a := &Appeal{ID: newID(), VerdictID: verdictID, SubmissionID: sub.ID,
		StudentID: studentID, Explanation: explanation, Status: "pending",
		PriorDeduction: v.DeductionApplied, NewDeduction: v.DeductionApplied, CreatedAt: now}
	s.appeals[a.ID] = a
	s.appealByVerdict[verdictID] = a
	snapshot := *a
	return &snapshot, nil
}

func (s *InMemoryStore) DecideAppeal(appealID string, actor *User, accept bool, reason string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.appeals[appealID]
	if a == nil {
		return errAppealNotFound
	}
	v := s.verdictByID[a.VerdictID]
	sub := s.subs[a.SubmissionID]
	if v == nil || sub == nil {
		return errAppealNotFound
	}
	lab := s.labs[sub.LabID]
	if lab == nil || (actor.Role != RoleAdmin && !actor.MemberOf(lab.ClassID)) {
		return errAppealNotFound
	}
	if a.Status != "pending" {
		return errAppealClosed
	}
	a.DecisionReason, a.DecidedBy, a.DecidedAt = reason, actor.ID, &now
	if accept {
		a.Status = "accepted"
		a.NewDeduction = 0
		v.DeductionApplied = 0
	} else {
		a.Status = "rejected"
	}
	return nil
}

func (s *InMemoryStore) AppealsForSubmission(submissionID string) ([]Appeal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]Appeal, 0)
	for _, appeal := range s.appeals {
		if appeal.SubmissionID == submissionID {
			items = append(items, *appeal)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.Before(items[j].CreatedAt) })
	return items, nil
}

func (s *InMemoryStore) PendingAppeals(labID string) ([]Appeal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]Appeal, 0)
	for _, appeal := range s.appeals {
		sub := s.subs[appeal.SubmissionID]
		if sub != nil && sub.LabID == labID && appeal.Status == "pending" {
			items = append(items, *appeal)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.Before(items[j].CreatedAt) })
	return items, nil
}

func NewCreateAppealHandler(store Store, auth Authenticator) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.Authenticate(r)
		if !ok {
			writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing credentials")
			return
		}
		if user.Role != RoleStudent {
			writeProblem(w, r, http.StatusForbidden, "role-not-allowed", "Forbidden", "only students may appeal")
			return
		}
		var req struct {
			Explanation string `json:"explanation"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || strings.TrimSpace(req.Explanation) == "" || len(req.Explanation) > 2000 {
			writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "an explanation of at most 2000 characters is required")
			return
		}
		appeal, err := store.CreateAppeal(r.PathValue("verdictId"), user.ID, strings.TrimSpace(req.Explanation), time.Now().UTC())
		if err != nil {
			switch {
			case errors.Is(err, errAppealNotFound):
				writeProblem(w, r, http.StatusNotFound, "deduction-not-found", "Not Found", "deduction not found")
			case errors.Is(err, errAppealNotOpen):
				writeProblem(w, r, http.StatusConflict, "lab-not-published", "Appeal Refused", err.Error())
			case errors.Is(err, errAppealExpired):
				writeProblem(w, r, http.StatusConflict, "appeal-window-closed", "Appeal Refused", err.Error())
			case errors.Is(err, errAppealDuplicate):
				writeProblem(w, r, http.StatusConflict, "appeal-already-exists", "Appeal Refused", err.Error())
			case errors.Is(err, errAppealNotAllowed):
				writeProblem(w, r, http.StatusConflict, "deduction-not-appealable", "Appeal Refused", err.Error())
			default:
				writeProblem(w, r, http.StatusServiceUnavailable, "appeal-unavailable", "Appeal Unavailable", "could not create appeal")
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(appeal)
	})
}

func NewDecideAppealHandler(store Store, auth Authenticator) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.Authenticate(r)
		if !ok {
			writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing credentials")
			return
		}
		if user.Role != RoleTA && user.Role != RoleAdmin {
			writeProblem(w, r, http.StatusForbidden, "role-not-allowed", "Forbidden", "only TAs may decide appeals")
			return
		}
		var req struct {
			Decision string `json:"decision"`
			Reason   string `json:"reason"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || (req.Decision != "accepted" && req.Decision != "rejected") || strings.TrimSpace(req.Reason) == "" || len(req.Reason) > 2000 {
			writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "decision and reason are required")
			return
		}
		err := store.DecideAppeal(r.PathValue("appealId"), user, req.Decision == "accepted", strings.TrimSpace(req.Reason), time.Now().UTC())
		if err != nil {
			if errors.Is(err, errAppealNotFound) {
				writeProblem(w, r, http.StatusNotFound, "appeal-not-found", "Not Found", "appeal not found")
			} else if errors.Is(err, errAppealClosed) {
				writeProblem(w, r, http.StatusConflict, "appeal-already-decided", "Appeal Refused", err.Error())
			} else {
				writeProblem(w, r, http.StatusServiceUnavailable, "appeal-unavailable", "Appeal Unavailable", "could not decide appeal")
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"appealId": r.PathValue("appealId"), "status": req.Decision})
	})
}

func NewListAppealsHandler(store Store, auth Authenticator) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.Authenticate(r)
		if !ok {
			writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing credentials")
			return
		}
		if user.Role != RoleTA && user.Role != RoleAdmin {
			writeProblem(w, r, http.StatusForbidden, "role-not-allowed", "Forbidden", "only TAs may view appeals")
			return
		}
		labID := r.PathValue("labId")
		lab, ok := store.Lab(labID)
		if !ok || (user.Role != RoleAdmin && !user.MemberOf(lab.ClassID)) {
			writeProblem(w, r, http.StatusNotFound, "lab-not-found", "Not Found", "lab not found")
			return
		}
		items, err := store.PendingAppeals(labID)
		if err != nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "appeal-unavailable", "Appeal Unavailable", "could not load appeals")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string][]Appeal{"items": items})
	})
}
