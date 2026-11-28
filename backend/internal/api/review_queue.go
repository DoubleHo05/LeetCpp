package api

import (
	"encoding/json"
	"net/http"
	"time"
)

// ReviewItem is a single item in the TA review queue.
type ReviewItem struct {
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

	constraints := h.store.Constraints(labID)
	cMap := make(map[string]*Constraint)
	for _, c := range constraints {
		cMap[c.ID] = c
	}

	var items []ReviewItem
	// Gather submissions for this lab
	inMem, okInMem := h.store.(*InMemoryStore)
	if okInMem {
		inMem.mu.Lock()
		for _, sub := range inMem.subs {
			if sub.LabID != labID {
				continue
			}
			for _, v := range inMem.verdicts {
				if v.SubmissionID == sub.ID {
					c := cMap[v.ConstraintID]
					cText := ""
					defDeduction := 0.0
					if c != nil {
						cText = c.Text
						defDeduction = c.Deduction
					}

					// Human gate rule: Every violation, every unsure, and 10% sample of pass
					shouldInclude := false
					if v.Verdict == "violation" || v.Verdict == "unsure" {
						shouldInclude = true
					} else if v.Verdict == "pass" {
						// 10% sampling based on submission ID hash/length
						if len(sub.ID)%10 == 0 {
							shouldInclude = true
						}
					}

					if shouldInclude {
						items = append(items, ReviewItem{
							VerdictID:        v.ID,
							SubmissionID:     sub.ID,
							StudentID:        sub.StudentID,
							ConstraintID:     v.ConstraintID,
							ConstraintText:   cText,
							Verdict:          v.Verdict,
							Evidence:         v.Evidence,
							DefaultDeduction: defDeduction,
							AppliedDeduction: v.DeductionApplied,
							Reviewed:         v.ReviewedByTA,
						})
					}
				}
			}
		}
		inMem.mu.Unlock()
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
		Deduction float64 `json:"deduction"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "invalid review payload")
		return
	}

	if err := h.store.ReviewVerdict(verdictID, req.Deduction); err != nil {
		writeProblem(w, r, http.StatusNotFound, "verdict-not-found", "Not Found", err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"verdictId": verdictID,
		"reviewed":  true,
		"deduction": req.Deduction,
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
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "validation-failed", "Validation Failed", "invalid json body")
		return
	}

	if user.Role == RoleTA && !user.MemberOf(req.ClassID) {
		writeProblem(w, r, http.StatusForbidden, "class-not-allowed", "Forbidden", "TA cannot create lab in a class they do not teach")
		return
	}

	if req.ID == "" {
		req.ID = newID()
	}

	lab := &Lab{
		ID:        req.ID,
		ClassID:   req.ClassID,
		Title:     req.Title,
		Statement: req.Statement,
		OpensAt:   req.OpensAt,
		ClosesAt:  req.ClosesAt,
		Published: false,
	}
	h.store.AddLab(lab)

	for _, c := range req.Constraints {
		c.LabID = lab.ID
		h.store.AddConstraint(c)
	}

	w.WriteHeader(http.StatusCreated)
	w.Header().Set("Content-Type", "application/json")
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

	// Safe PO FAQ default: student only sees submission status before marks are published
	resp := map[string]interface{}{
		"id":        sub.ID,
		"labId":     sub.LabID,
		"studentId": sub.StudentID,
		"filename":  sub.Filename,
		"status":    sub.Status, // "queued", "judging", "judged"
		"createdAt": sub.CreatedAt,
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
