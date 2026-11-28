package api

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// Lab is the assignment a submission belongs to. Submissions are accepted
// while now is inside [OpensAt, ClosesAt].
type Lab struct {
	ID        string    `json:"id"`
	ClassID   string    `json:"classId"`
	Title     string    `json:"title,omitempty"`
	Statement string    `json:"statement,omitempty"`
	OpensAt   time.Time `json:"opensAt"`
	ClosesAt  time.Time `json:"closesAt"`
	Published bool      `json:"published"`
}

// Constraint is a rule set by the TA for a lab.
type Constraint struct {
	ID        string  `json:"id"`
	LabID     string  `json:"labId"`
	Text      string  `json:"text"`
	Deduction float64 `json:"deduction"`
	Type      string  `json:"type"` // "hard_rule" or "semantic"
}

// EvidenceLine matches a line in submitted code.
type EvidenceLine struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}

// Verdict represents a judgment on a (submission, constraint) pair.
type Verdict struct {
	ID               string         `json:"id"`
	SubmissionID     string         `json:"submissionId"`
	ConstraintID     string         `json:"constraintId"`
	Verdict          string         `json:"verdict"` // "pass", "violation", "unsure"
	Evidence         []EvidenceLine `json:"evidence"`
	DeductionApplied float64        `json:"deductionApplied"`
	ReviewedByTA     bool           `json:"reviewedByTa"`
	CreatedAt        time.Time      `json:"createdAt"`
}

// Job represents a background queue item for worker processing.
type Job struct {
	ID           string     `json:"id"`
	SubmissionID string     `json:"submissionId"`
	Status       string     `json:"status"` // "pending", "processing", "completed", "failed"
	LockedAt     *time.Time `json:"lockedAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	CompletedAt  *time.Time `json:"completedAt,omitempty"`
}

// ModelCallLog records provider details for every model request.
type ModelCallLog struct {
	ID                string    `json:"id"`
	SubmissionID      string    `json:"submissionId,omitempty"`
	ConstraintID      string    `json:"constraintId,omitempty"`
	ProviderRequestID string    `json:"providerRequestId"`
	ModelName         string    `json:"modelName"`
	TokensIn          int       `json:"tokensIn"`
	TokensOut         int       `json:"tokensOut"`
	DurationMs        int       `json:"durationMs"`
	CostUSD           float64   `json:"costUsd"`
	SkippedReason     string    `json:"skippedReason,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
}

// Submission is the representation returned by POST /labs/{labId}/submissions.
// Field names match docs/contract/post-labs-labid-submissions.md.
type Submission struct {
	ID        string    `json:"id"`
	LabID     string    `json:"labId"`
	StudentID string    `json:"studentId"`
	Filename  string    `json:"filename"`
	SizeBytes int       `json:"sizeBytes"`
	SHA256    string    `json:"sha256"`
	Code      string    `json:"code,omitempty"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store is the persistence the system needs.
type Store interface {
	Lab(id string) (*Lab, bool)
	AddLab(l *Lab)
	ListLabsByClass(classID string) []*Lab
	PublishLab(labID string) error

	FindIdempotent(studentID, labID, key string) (fingerprint string, sub *Submission, ok bool)
	Create(sub *Submission, studentID, labID, key, fingerprint string)
	GetSubmission(id string) (*Submission, bool)
	UpdateSubmissionStatus(id string, status string) error

	AddConstraint(c *Constraint)
	Constraints(labID string) []*Constraint

	EnqueueJob(submissionID string) (*Job, error)
	DequeueJob() (*Job, error)
	CompleteJob(jobID string) error

	SaveVerdict(v *Verdict) error
	VerdictsForSubmission(subID string) []*Verdict
	ReviewVerdict(verdictID string, deduction float64) error

	LogModelCall(log *ModelCallLog) error
	ListModelCallLogs() []*ModelCallLog
}

type idemRecord struct {
	fingerprint string
	sub         *Submission
}

// InMemoryStore is a Store safe for concurrent use.
type InMemoryStore struct {
	mu          sync.Mutex
	labs        map[string]*Lab
	subs        map[string]*Submission
	idem        map[string]idemRecord
	constraints map[string][]*Constraint
	jobs        []*Job
	verdicts    map[string]*Verdict // key: submissionID + ":" + constraintID
	verdictByID map[string]*Verdict // key: verdict.ID
	callLogs    []*ModelCallLog
}

// NewInMemoryStore returns an empty store.
func NewInMemoryStore() *InMemoryStore {
	return &InMemoryStore{
		labs:        map[string]*Lab{},
		subs:        map[string]*Submission{},
		idem:        map[string]idemRecord{},
		constraints: map[string][]*Constraint{},
		jobs:        []*Job{},
		verdicts:    map[string]*Verdict{},
		verdictByID: map[string]*Verdict{},
		callLogs:    []*ModelCallLog{},
	}
}

// AddLab inserts or replaces a lab.
func (s *InMemoryStore) AddLab(l *Lab) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.labs[l.ID] = l
}

// Lab implements Store.
func (s *InMemoryStore) Lab(id string) (*Lab, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.labs[id]
	return l, ok
}

// ListLabsByClass returns labs belonging to classID.
func (s *InMemoryStore) ListLabsByClass(classID string) []*Lab {
	s.mu.Lock()
	defer s.mu.Unlock()
	var res []*Lab
	for _, l := range s.labs {
		if l.ClassID == classID {
			res = append(res, l)
		}
	}
	return res
}

// PublishLab marks a lab as published only if all verdicts have been reviewed.
func (s *InMemoryStore) PublishLab(labID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	l, ok := s.labs[labID]
	if !ok {
		return errors.New("lab not found")
	}

	// Check all submissions in this lab
	for _, sub := range s.subs {
		if sub.LabID != labID {
			continue
		}
		for _, v := range s.verdicts {
			if v.SubmissionID == sub.ID {
				// violation and unsure must be reviewed by TA before publish
				if (v.Verdict == "violation" || v.Verdict == "unsure") && !v.ReviewedByTA {
					return fmt.Errorf("cannot publish: unreviewed verdict %s (verdict=%s) for submission %s", v.ID, v.Verdict, sub.ID)
				}
			}
		}
	}

	l.Published = true
	return nil
}

// FindIdempotent implements Store.
func (s *InMemoryStore) FindIdempotent(studentID, labID, key string) (string, *Submission, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.idem[s.idemKey(studentID, labID, key)]
	return rec.fingerprint, rec.sub, ok
}

// Create implements Store.
func (s *InMemoryStore) Create(sub *Submission, studentID, labID, key, fingerprint string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subs[sub.ID] = sub
	s.idem[s.idemKey(studentID, labID, key)] = idemRecord{fingerprint: fingerprint, sub: sub}
}

// GetSubmission returns a submission by ID.
func (s *InMemoryStore) GetSubmission(id string) (*Submission, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.subs[id]
	return sub, ok
}

// UpdateSubmissionStatus updates the status of a submission.
func (s *InMemoryStore) UpdateSubmissionStatus(id string, status string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.subs[id]
	if !ok {
		return errors.New("submission not found")
	}
	sub.Status = status
	return nil
}

// AddConstraint adds a constraint for a lab.
func (s *InMemoryStore) AddConstraint(c *Constraint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.constraints[c.LabID] = append(s.constraints[c.LabID], c)
}

// Constraints returns all constraints for a lab.
func (s *InMemoryStore) Constraints(labID string) []*Constraint {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*Constraint(nil), s.constraints[labID]...)
}

// EnqueueJob puts a new job on the queue.
func (s *InMemoryStore) EnqueueJob(submissionID string) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := &Job{
		ID:           fmt.Sprintf("job-%d", len(s.jobs)+1),
		SubmissionID: submissionID,
		Status:       "pending",
		CreatedAt:    time.Now().UTC(),
	}
	s.jobs = append(s.jobs, j)
	return j, nil
}

// DequeueJob simulates SELECT ... FOR UPDATE SKIP LOCKED.
func (s *InMemoryStore) DequeueJob() (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.Status == "pending" {
			j.Status = "processing"
			now := time.Now().UTC()
			j.LockedAt = &now
			return j, nil
		}
	}
	return nil, nil // No pending jobs
}

// CompleteJob marks a job as completed.
func (s *InMemoryStore) CompleteJob(jobID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, j := range s.jobs {
		if j.ID == jobID {
			j.Status = "completed"
			now := time.Now().UTC()
			j.CompletedAt = &now
			return nil
		}
	}
	return errors.New("job not found")
}

// SaveVerdict stores or updates a verdict for (submissionID, constraintID).
// Enforces UNIQUE(submission_id, constraint_id) and exact-once semantics.
func (s *InMemoryStore) SaveVerdict(v *Verdict) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := v.SubmissionID + ":" + v.ConstraintID
	if existing, ok := s.verdicts[key]; ok {
		// Update existing verdict (upsert)
		existing.Verdict = v.Verdict
		existing.Evidence = v.Evidence
		existing.DeductionApplied = v.DeductionApplied
		existing.ReviewedByTA = v.ReviewedByTA
		return nil
	}
	s.verdicts[key] = v
	s.verdictByID[v.ID] = v
	return nil
}

// VerdictsForSubmission returns all verdicts for a submission.
func (s *InMemoryStore) VerdictsForSubmission(subID string) []*Verdict {
	s.mu.Lock()
	defer s.mu.Unlock()
	var res []*Verdict
	for _, v := range s.verdicts {
		if v.SubmissionID == subID {
			res = append(res, v)
		}
	}
	return res
}

// ReviewVerdict records TA review decision and deduction for a verdict.
func (s *InMemoryStore) ReviewVerdict(verdictID string, deduction float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.verdictByID[verdictID]
	if !ok {
		return errors.New("verdict not found")
	}
	v.DeductionApplied = deduction
	v.ReviewedByTA = true
	return nil
}

// LogModelCall saves an audit entry for an LLM call.
func (s *InMemoryStore) LogModelCall(log *ModelCallLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.callLogs = append(s.callLogs, log)
	return nil
}

// ListModelCallLogs returns all logged model calls.
func (s *InMemoryStore) ListModelCallLogs() []*ModelCallLog {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*ModelCallLog(nil), s.callLogs...)
}

// CountSubmissions reports how many submissions exist (used by tests).
func (s *InMemoryStore) CountSubmissions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subs)
}

func (s *InMemoryStore) idemKey(studentID, labID, key string) string {
	return studentID + ":" + labID + ":" + key
}
