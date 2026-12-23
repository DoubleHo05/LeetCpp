package api

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"
)

// ReviewItem is a single item in the TA review queue.
type ReviewItem struct {
	Reason           string         `json:"reason,omitempty"`
	VerdictID        string         `json:"verdictId"`
	SubmissionID     string         `json:"submissionId"`
	StudentID        string         `json:"studentId"`
	ConstraintID     string         `json:"constraintId"`
	ConstraintText   string         `json:"constraintText"`
	Verdict          string         `json:"verdict"`
	Evidence         []EvidenceLine `json:"evidence"`
	DefaultDeduction float64        `json:"defaultDeduction"`
	AppliedDeduction float64        `json:"appliedDeduction"`
	Reviewed         bool           `json:"reviewed"`
}

// ReviewQueueResponse is the payload returned by GET /labs/{labId}/review-queue.
type ReviewQueueResponse struct {
	LabID string       `json:"labId"`
	Items []ReviewItem `json:"items"`
}

// ReviewQueueHandler serves GET /labs/{labId}/review-queue.
type ReviewQueueHandler struct {
	store Store
	auth  Authenticator
}

func NewReviewQueueHandler(store Store, auth Authenticator) *ReviewQueueHandler {
	return &ReviewQueueHandler{store: store, auth: auth}
}

func (h *ReviewQueueHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.Authenticate(r)
	if !ok {
		writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing valid credentials")
		return
	}

	if user.Role != RoleTA && user.Role != RoleAdmin {
		writeProblem(w, r, http.StatusForbidden, "role-not-allowed", "Forbidden", "only TAs and admins can view review queue")
		return
	}

	labID := r.PathValue("labId")
	lab, ok := h.store.Lab(labID)
	// TA of another class gets 404 (same as non-existent lab)
	if !ok || (user.Role == RoleTA && !user.MemberOf(lab.ClassID)) {
		writeProblem(w, r, http.StatusNotFound, "lab-not-found", "Lab Not Found", "the requested lab was not found")
		return
	}

	items, err := h.store.ReviewItems(labID)
	if err != nil {
		writeProblem(w, r, http.StatusServiceUnavailable, "review-queue-unavailable", "Review Queue Unavailable", "could not load review queue")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(ReviewQueueResponse{
		LabID: labID,
		Items: items,
	})
}

// ReviewVerdictHandler serves POST /verdicts/{verdictId}/review.
type ReviewVerdictHandler struct {
	store Store
	auth  Authenticator
}

func NewReviewVerdictHandler(store Store, auth Authenticator) *ReviewVerdictHandler {
	return &ReviewVerdictHandler{store: store, auth: auth}
}

func (h *ReviewVerdictHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.Authenticate(r)
	if !ok {
		writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing valid credentials")
		return
	}
	if user.Role != RoleTA && user.Role != RoleAdmin {
		writeProblem(w, r, http.StatusForbidden, "role-not-allowed", "Forbidden", "only TAs can review verdicts")
		return
	}

	verdictID := r.PathValue("verdictId")
	var req struct {
		Verdict   string         `json:"verdict"`
		Evidence  []EvidenceLine `json:"evidence"`
		Deduction *float64       `json:"deduction"`
		Reason    string         `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "invalid review payload")
		return
	}

	if req.Deduction != nil || (req.Verdict != "pass" && req.Verdict != "violation") {
		writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "choose pass or violation; deduction comes from the constraint")
		return
	}
	if len(req.Reason) > 2000 {
		writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "reason is too long")
		return
	}
	for _, line := range req.Evidence {
		if line.Line < 1 || strings.TrimSpace(line.Text) == "" {
			writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "evidence requires a positive line number and code text")
			return
		}
	}
	if err := h.store.ReviewVerdictAs(verdictID, req.Verdict, req.Evidence, user, req.Reason); err != nil {
		if errors.Is(err, errLabPublished) {
			writeProblem(w, r, http.StatusConflict, "lab-already-published", "Lab Already Published", "published verdicts cannot be edited")
			return
		}
		if errors.Is(err, errInvalidReview) {
			writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", err.Error())
			return
		}
		writeProblem(w, r, http.StatusNotFound, "verdict-not-found", "Not Found", err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"verdictId": verdictID,
		"reviewed":  true,
		"verdict":   req.Verdict,
	})
}

// PublishLabHandler serves POST /labs/{labId}/publish.
type PublishLabHandler struct {
	store Store
	auth  Authenticator
}

func NewPublishLabHandler(store Store, auth Authenticator) *PublishLabHandler {
	return &PublishLabHandler{store: store, auth: auth}
}

func (h *PublishLabHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.Authenticate(r)
	if !ok {
		writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing valid credentials")
		return
	}
	if user.Role != RoleTA && user.Role != RoleAdmin {
		writeProblem(w, r, http.StatusForbidden, "role-not-allowed", "Forbidden", "only TAs can publish marks")
		return
	}

	labID := r.PathValue("labId")
	lab, ok := h.store.Lab(labID)
	if !ok || (user.Role == RoleTA && !user.MemberOf(lab.ClassID)) {
		writeProblem(w, r, http.StatusNotFound, "lab-not-found", "Lab Not Found", "the requested lab was not found")
		return
	}

	if err := h.store.PublishLab(labID); err != nil {
		if errors.Is(err, errLabStillOpen) {
			writeProblem(w, r, http.StatusConflict, "submission-window-open", "Publish Refused", err.Error())
			return
		}
		writeProblem(w, r, http.StatusConflict, "unreviewed-verdicts-remain", "Publish Refused", err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"labId":     labID,
		"published": true,
	})
}

// CreateLabHandler serves POST /labs (enables TA to create a lab with constraints).
type CreateLabHandler struct {
	store Store
	auth  Authenticator
}

func NewCreateLabHandler(store Store, auth Authenticator) *CreateLabHandler {
	return &CreateLabHandler{store: store, auth: auth}
}

func (h *CreateLabHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.Authenticate(r)
	if !ok {
		writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing credentials")
		return
	}
	if user.Role != RoleTA && user.Role != RoleAdmin {
		writeProblem(w, r, http.StatusForbidden, "role-not-allowed", "Forbidden", "only TAs can create labs")
		return
	}

	var req struct {
		ID          string        `json:"id"`
		ClassID     string        `json:"classId"`
		Title       string        `json:"title"`
		Statement   string        `json:"statement"`
		OpensAt     time.Time     `json:"opensAt"`
		ClosesAt    time.Time     `json:"closesAt"`
		Constraints []*Constraint `json:"constraints"`
		TestCases   []TestCase    `json:"tests"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "invalid json body")
		return
	}

	if user.Role == RoleTA && !user.MemberOf(req.ClassID) {
		writeProblem(w, r, http.StatusForbidden, "class-not-allowed", "Forbidden", "TA cannot create lab in a class they do not teach")
		return
	}

	if strings.TrimSpace(req.ClassID) == "" || strings.TrimSpace(req.Statement) == "" ||
		len(req.TestCases) == 0 || len(req.TestCases) > 32 || len(req.Constraints) == 0 || len(req.Constraints) > 16 ||
		req.OpensAt.IsZero() || !req.OpensAt.Before(req.ClosesAt) {
		writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "statement, tests, constraints and a valid submission window are required")
		return
	}
	seen := make(map[string]bool, len(req.Constraints))
	for _, constraint := range req.Constraints {
		if constraint == nil || constraint.ID == "" || seen[constraint.ID] || strings.TrimSpace(constraint.Text) == "" || (constraint.Deduction < 0 || constraint.Deduction > 10) {
			writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "constraints require unique IDs, text and non-negative deductions")
			return
		}
		seen[constraint.ID] = true
	}
	for _, test := range req.TestCases {
		if test.ExpectedOutput == nil {
			writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "each test requires expectedOutput")
			return
		}
	}

	if req.ID == "" {
		req.ID = newID()
	} else if !uuidRe.MatchString(req.ID) {
		writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "lab ID must be a UUID")
		return
	}

	lab := &Lab{
		ID:        req.ID,
		ClassID:   req.ClassID,
		Title:     req.Title,
		Statement: req.Statement,
		OpensAt:   req.OpensAt,
		ClosesAt:  req.ClosesAt,
		Published: false,
		TestCases: req.TestCases,
	}
	for _, constraint := range req.Constraints {
		constraint.LabID = lab.ID
	}
	if err := h.store.CreateLab(lab, req.Constraints); err != nil {
		if errors.Is(err, ErrLabExists) {
			writeProblem(w, r, http.StatusConflict, "lab-already-exists", "Lab Already Exists", "choose a different lab ID")
		} else {
			writeProblem(w, r, http.StatusServiceUnavailable, "lab-unavailable", "Lab Unavailable", "could not create lab")
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(lab)
}

// GetSubmissionStatusHandler serves GET /submissions/{submissionId} for student polling.
type GetSubmissionStatusHandler struct {
	store Store
	auth  Authenticator
}

func NewGetSubmissionStatusHandler(store Store, auth Authenticator) *GetSubmissionStatusHandler {
	return &GetSubmissionStatusHandler{store: store, auth: auth}
}

func (h *GetSubmissionStatusHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	user, ok := h.auth.Authenticate(r)
	if !ok {
		writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing credentials")
		return
	}

	subID := r.PathValue("submissionId")
	sub, ok := h.store.GetSubmission(subID)
	if !ok {
		writeProblem(w, r, http.StatusNotFound, "submission-not-found", "Not Found", "submission not found")
		return
	}

	// Student can only see their own submission
	if user.Role == RoleStudent && sub.StudentID != user.ID {
		writeProblem(w, r, http.StatusNotFound, "submission-not-found", "Not Found", "submission not found")
		return
	}

	if user.Role == RoleTA {
		lab, ok := h.store.Lab(sub.LabID)
		if !ok || !user.MemberOf(lab.ClassID) {
			writeProblem(w, r, http.StatusNotFound, "submission-not-found", "Not Found", "submission not found")
			return
		}
	}

	// Product-owner FAQ-08 keeps constraint recommendations private before publication.
	resp := map[string]interface{}{
		"id":        sub.ID,
		"labId":     sub.LabID,
		"studentId": sub.StudentID,
		"filename":  sub.Filename,
		"status":    sub.Status, // "queued", "judging", "judged"
		"createdAt": sub.CreatedAt,
	}
	if sub.Result != "" {
		resp["result"] = sub.Result
		resp["testResults"] = sub.TestResults
	}
	if user.Role == RoleTA || user.Role == RoleAdmin {
		resp["code"] = sub.Code
	}
	if user.Role == RoleStudent {
		amount, published, err := h.store.PublishedDeduction(sub.ID)
		if err != nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "submission-unavailable", "Submission Unavailable", "could not load published deduction")
			return
		}
		if published {
			resp["deductionApplied"] = amount
			score := 0.0
			if sub.Result == "accepted" {
				score = math.Max(0, math.Round((10-amount)*100)/100)
			}
			resp["score"] = score
			items, err := h.store.PublishedDeductions(sub.ID)
			if err != nil {
				writeProblem(w, r, http.StatusServiceUnavailable, "submission-unavailable", "Submission Unavailable", "could not load published deductions")
				return
			}
			resp["deductions"] = items
			appeals, err := h.store.AppealsForSubmission(sub.ID)
			if err != nil {
				writeProblem(w, r, http.StatusServiceUnavailable, "submission-unavailable", "Submission Unavailable", "could not load appeals")
				return
			}
			resp["appeals"] = appeals
		}
	}

	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

// NewGetLabHandler returns the assignment and public constraints to class members.
func NewGetLabHandler(store Store, auth Authenticator) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := auth.Authenticate(r)
		if !ok {
			writeProblem(w, r, http.StatusUnauthorized, "unauthenticated", "Unauthenticated", "missing valid credentials")
			return
		}
		lab, ok := store.Lab(r.PathValue("labId"))
		if !ok || (user.Role != RoleAdmin && !user.MemberOf(lab.ClassID)) ||
			(user.Role == RoleStudent && time.Now().Before(lab.OpensAt)) {
			writeProblem(w, r, http.StatusNotFound, "lab-not-found", "Lab Not Found", "the requested lab was not found")
			return
		}
		constraints, err := store.Constraints(lab.ID)
		if err != nil {
			writeProblem(w, r, http.StatusServiceUnavailable, "lab-unavailable", "Lab Unavailable", "could not load lab constraints")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			*Lab
			Constraints []*Constraint `json:"constraints"`
		}{Lab: lab, Constraints: constraints})
	})
}
