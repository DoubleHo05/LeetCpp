package api

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Lab is the assignment a submission belongs to. Submissions are accepted
// while now is inside [OpensAt, ClosesAt].
type Lab struct {
	ID          string     `json:"id"`
	ClassID     string     `json:"classId"`
	Title       string     `json:"title,omitempty"`
	Statement   string     `json:"statement,omitempty"`
	OpensAt     time.Time  `json:"opensAt"`
	ClosesAt    time.Time  `json:"closesAt"`
	Published   bool       `json:"published"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	TestCases   []TestCase `json:"-"`
}

type TestCase struct {
	Input          string  `json:"input"`
	ExpectedOutput *string `json:"expectedOutput"`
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

// PublishedDeductionItem is a TA-confirmed deduction visible to its student owner.
type PublishedDeductionItem struct {
	VerdictID      string         `json:"verdictId"`
	ConstraintID   string         `json:"constraintId"`
	ConstraintText string         `json:"constraintText"`
	Amount         float64        `json:"amount"`
	Evidence       []EvidenceLine `json:"evidence"`
	Reason         string         `json:"reason"`
}

// Verdict represents a judgment on a (submission, constraint) pair.
type Verdict struct {
	Reason           string         `json:"reason,omitempty"`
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
	SystemPrompt      string    `json:"systemPrompt,omitempty"`
	UserPrompt        string    `json:"userPrompt,omitempty"`
	SkippedReason     string    `json:"skippedReason,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
}

// Submission is the representation returned by POST /labs/{labId}/submissions.
// Field names match docs/contract/post-labs-labid-submissions.md.
type Submission struct {
	ID          string    `json:"id"`
	LabID       string    `json:"labId"`
	StudentID   string    `json:"studentId"`
	Filename    string    `json:"filename"`
	SizeBytes   int       `json:"sizeBytes"`
	SHA256      string    `json:"sha256"`
	Code        string    `json:"code,omitempty"`
	Status      string    `json:"status"`
	Result      string    `json:"result,omitempty"`
	TestResults []string  `json:"testResults,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// SubmissionSummary omits source code and unpublished deductions from lists.
type SubmissionSummary struct {
	ID        string    `json:"id"`
	Filename  string    `json:"filename"`
	Status    string    `json:"status"`
	Result    string    `json:"result,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store is the persistence the system needs.
type Store interface {
	ReserveModelBudget(labID string, amount, limit int64) (bool, error)
	RefundModelBudget(labID string, amount int64) error
	Lab(id string) (*Lab, bool)
	ListLabs() ([]Lab, error)
	CreateLab(lab *Lab, constraints []*Constraint) error
	PublishLab(labID string) error
	FindIdempotent(studentID, labID, key string) (fingerprint string, sub *Submission, ok bool)
	CreateAndEnqueue(sub *Submission, key, fingerprint string) (bool, error)
	GetSubmission(id string) (*Submission, bool)
	ListSubmissions(labID, studentID string) ([]SubmissionSummary, error)
	PublishedDeduction(submissionID string) (amount float64, published bool, err error)
	PublishedDeductions(submissionID string) ([]PublishedDeductionItem, error)
	CreateAppeal(verdictID, studentID, explanation string, now time.Time) (*Appeal, error)
	DecideAppeal(appealID string, actor *User, accept bool, reason string, now time.Time) error
	AppealsForSubmission(submissionID string) ([]Appeal, error)
	PendingAppeals(labID string) ([]Appeal, error)
	Constraints(labID string) ([]*Constraint, error)
	DequeueJob() (*Job, error)
	FinishJob(job *Job, result string, testResults []string, verdicts []*Verdict) error
	RetryJob(job *Job) error
	ReviewItems(labID string) ([]ReviewItem, error)
	ReviewVerdictAs(verdictID, decision string, evidence []EvidenceLine, user *User, reason string) error
	LogModelCall(log *ModelCallLog) error
}

var (
	ErrLabExists     = errors.New("lab already exists")
	errLabPublished  = errors.New("lab already published")
	errLabStillOpen  = errors.New("cannot publish before the submission deadline")
	errInvalidReview = errors.New("invalid verdict decision or evidence")
)

type idemRecord struct {
	fingerprint string
	sub         *Submission
}

// InMemoryStore is a Store safe for concurrent use.
type InMemoryStore struct {
	modelBudget     map[string]int64
	mu              sync.Mutex
	labs            map[string]*Lab
	subs            map[string]*Submission
	idem            map[string]idemRecord
	constraints     map[string][]*Constraint
	jobs            []*Job
	verdicts        map[string]*Verdict // key: submissionID + ":" + constraintID
	verdictByID     map[string]*Verdict // key: verdict.ID
	callLogs        []*ModelCallLog
	appeals         map[string]*Appeal
	appealByVerdict map[string]*Appeal
}

// NewInMemoryStore returns an empty store.
func NewInMemoryStore() *InMemoryStore {
	return &InMemoryStore{
		modelBudget:     make(map[string]int64),
		labs:            map[string]*Lab{},
		subs:            map[string]*Submission{},
		idem:            map[string]idemRecord{},
		constraints:     map[string][]*Constraint{},
		jobs:            []*Job{},
		verdicts:        map[string]*Verdict{},
		verdictByID:     map[string]*Verdict{},
		callLogs:        []*ModelCallLog{},
		appeals:         map[string]*Appeal{},
		appealByVerdict: map[string]*Appeal{},
	}
}

func (s *InMemoryStore) ReserveModelBudget(labID string, amount, limit int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.modelBudget[labID]+amount > limit {
		return false, nil
	}
	s.modelBudget[labID] += amount
	return true, nil
}

func (s *InMemoryStore) RefundModelBudget(labID string, amount int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.modelBudget[labID] -= amount
	return nil
}

// AddLab inserts or replaces a lab.
func (s *InMemoryStore) AddLab(l *Lab) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.labs[l.ID] = l
}

func (s *InMemoryStore) CreateLab(lab *Lab, constraints []*Constraint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.labs[lab.ID] != nil {
		return ErrLabExists
	}
	s.labs[lab.ID] = lab
	s.constraints[lab.ID] = constraints
	return nil
}

// Lab implements Store.
func (s *InMemoryStore) Lab(id string) (*Lab, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.labs[id]
	return l, ok
}

func (s *InMemoryStore) ListLabs() ([]Lab, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	labs := make([]Lab, 0, len(s.labs))
	for _, lab := range s.labs {
		labs = append(labs, *lab)
	}
	sort.Slice(labs, func(i, j int) bool {
		if labs[i].OpensAt.Equal(labs[j].OpensAt) {
			return labs[i].ID < labs[j].ID
		}
		return labs[i].OpensAt.After(labs[j].OpensAt)
	})
	return labs, nil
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

// PublishLab requires judging to finish and the sampled queue to be reviewed.
func (s *InMemoryStore) PublishLab(labID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	l, ok := s.labs[labID]
	if !ok {
		return errors.New("lab not found")
	}
	if time.Now().Before(l.ClosesAt) {
		return errLabStillOpen
	}

	// Only a student's counted submission can block publication.
	for _, sub := range s.subs {
		if sub.LabID != labID || s.latestSubmissionLocked(labID, sub.StudentID) != sub {
			continue
		}
		if sub.Status == "queued" || sub.Status == "judging" {
			return fmt.Errorf("cannot publish: submission %s is awaiting judging", sub.ID)
		}
	}
	for _, item := range s.reviewItemsLocked(labID) {
		if !item.Reviewed {
			return fmt.Errorf("cannot publish: unreviewed verdict %s", item.VerdictID)
		}
	}

	snapshot := *l
	snapshot.Published = true
	if snapshot.PublishedAt == nil {
		now := time.Now().UTC()
		snapshot.PublishedAt = &now
	}
	s.labs[labID] = &snapshot
	return nil
}

// FindIdempotent implements Store.
func (s *InMemoryStore) FindIdempotent(studentID, labID, key string) (string, *Submission, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.idem[s.idemKey(studentID, labID, key)]
	if !ok {
		return "", nil, false
	}
	snapshot := *rec.sub
	return rec.fingerprint, &snapshot, true
}

// Create implements Store.
func (s *InMemoryStore) Create(sub *Submission, studentID, labID, key, fingerprint string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subs[sub.ID] = sub
	snapshot := *sub
	s.idem[s.idemKey(studentID, labID, key)] = idemRecord{fingerprint: fingerprint, sub: &snapshot}
}

func (s *InMemoryStore) CreateAndEnqueue(sub *Submission, key, fingerprint string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idem := s.idemKey(sub.StudentID, sub.LabID, key)
	if _, exists := s.idem[idem]; exists {
		return false, nil
	}
	if lab := s.labs[sub.LabID]; lab != nil && lab.Published {
		return false, errLabPublished
	}
	snapshot := *sub
	s.subs[sub.ID] = &snapshot
	s.idem[idem] = idemRecord{fingerprint: fingerprint, sub: sub}
	s.enqueueJobLocked(sub.ID)
	return true, nil
}

// GetSubmission returns a submission by ID.
func (s *InMemoryStore) GetSubmission(id string) (*Submission, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.subs[id]
	if !ok {
		return nil, false
	}
	snapshot := *sub
	return &snapshot, true
}

func (s *InMemoryStore) ListSubmissions(labID, studentID string) ([]SubmissionSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := []SubmissionSummary{}
	for _, sub := range s.subs {
		if sub.LabID == labID && sub.StudentID == studentID {
			items = append(items, SubmissionSummary{
				ID: sub.ID, Filename: sub.Filename, Status: sub.Status,
				Result: sub.Result, CreatedAt: sub.CreatedAt,
			})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID > items[j].ID
		}
		return items[i].CreatedAt.After(items[j].CreatedAt)
	})
	return items, nil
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
func (s *InMemoryStore) Constraints(labID string) ([]*Constraint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*Constraint(nil), s.constraints[labID]...), nil
}

// EnqueueJob puts a new job on the queue.
func (s *InMemoryStore) EnqueueJob(submissionID string) (*Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enqueueJobLocked(submissionID), nil
}

func (s *InMemoryStore) enqueueJobLocked(submissionID string) *Job {
	j := &Job{
		ID:           fmt.Sprintf("job-%d", len(s.jobs)+1),
		SubmissionID: submissionID,
		Status:       "pending",
		CreatedAt:    time.Now().UTC(),
	}
	s.jobs = append(s.jobs, j)
	return j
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
			if sub := s.subs[j.SubmissionID]; sub != nil {
				sub.Status = "judging"
			}
			snapshot := *j
			return &snapshot, nil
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

func (s *InMemoryStore) FinishJob(claim *Job, result string, testResults []string, verdicts []*Verdict) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, job := range s.jobs {
		if job.ID != claim.ID || job.Status != "processing" || job.LockedAt != claim.LockedAt {
			continue
		}
		sub, ok := s.subs[job.SubmissionID]
		if !ok {
			return errors.New("submission not found")
		}
		for _, verdict := range verdicts {
			if verdict.SubmissionID != sub.ID {
				return errors.New("verdict belongs to another submission")
			}
		}
		for _, verdict := range verdicts {
			s.saveVerdictLocked(verdict)
		}
		sub.Status, sub.Result, sub.TestResults = "judged", result, testResults
		now := time.Now().UTC()
		job.Status, job.CompletedAt = "completed", &now
		return nil
	}
	return errors.New("active job not found")
}

func (s *InMemoryStore) RetryJob(claim *Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, job := range s.jobs {
		if job.ID == claim.ID && job.Status == "processing" && job.LockedAt == claim.LockedAt {
			job.Status, job.LockedAt = "pending", nil
			if sub := s.subs[job.SubmissionID]; sub != nil {
				sub.Status = "queued"
			}
			return nil
		}
	}
	return errors.New("active job not found")
}

// SaveVerdict stores or updates a verdict for (submissionID, constraintID).
// Enforces UNIQUE(submission_id, constraint_id) and exact-once semantics.
func (s *InMemoryStore) SaveVerdict(v *Verdict) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveVerdictLocked(v)
	return nil
}

func (s *InMemoryStore) saveVerdictLocked(v *Verdict) {
	key := v.SubmissionID + ":" + v.ConstraintID
	if existing, ok := s.verdicts[key]; ok {
		// Update existing verdict (upsert)
		existing.Verdict = v.Verdict
		existing.Evidence = v.Evidence
		return
	}
	s.verdicts[key] = v
	s.verdictByID[v.ID] = v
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

func (s *InMemoryStore) PublishedDeduction(submissionID string) (float64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub := s.subs[submissionID]
	if sub == nil {
		return 0, false, nil
	}
	lab := s.labs[sub.LabID]
	if lab == nil || !lab.Published {
		return 0, false, nil
	}
	if s.latestSubmissionLocked(sub.LabID, sub.StudentID) != sub {
		return 0, false, nil
	}
	var amount float64
	for _, verdict := range s.verdicts {
		if verdict.SubmissionID == submissionID && verdict.ReviewedByTA && verdict.Verdict == "violation" {
			amount += verdict.DeductionApplied
		}
	}
	return amount, true, nil
}

func (s *InMemoryStore) PublishedDeductions(submissionID string) ([]PublishedDeductionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub := s.subs[submissionID]
	if sub == nil || s.labs[sub.LabID] == nil || !s.labs[sub.LabID].Published {
		return []PublishedDeductionItem{}, nil
	}
	if s.latestSubmissionLocked(sub.LabID, sub.StudentID) != sub {
		return []PublishedDeductionItem{}, nil
	}
	items := make([]PublishedDeductionItem, 0)
	for _, verdict := range s.verdicts {
		if verdict.SubmissionID != submissionID || !verdict.ReviewedByTA || verdict.Verdict != "violation" || verdict.DeductionApplied <= 0 {
			continue
		}
		item := PublishedDeductionItem{
			VerdictID: verdict.ID, ConstraintID: verdict.ConstraintID,
			Amount: verdict.DeductionApplied, Evidence: append([]EvidenceLine{}, verdict.Evidence...),
			Reason: verdict.Reason,
		}
		if item.Reason == "" {
			item.Reason = "The evidence lines violate this constraint."
		}
		for _, constraint := range s.constraints[sub.LabID] {
			if constraint.ID == verdict.ConstraintID {
				item.ConstraintText = constraint.Text
				break
			}
		}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ConstraintID < items[j].ConstraintID })
	return items, nil
}

// ReviewVerdict records a TA decision without an authenticated actor in tests.
func (s *InMemoryStore) ReviewVerdict(verdictID, decision string) error {
	return s.ReviewVerdictAs(verdictID, decision, nil, nil, "")
}

func (s *InMemoryStore) ReviewVerdictAs(verdictID, decision string, evidence []EvidenceLine, user *User, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.verdictByID[verdictID]
	if !ok {
		return errors.New("verdict not found")
	}
	if user != nil {
		sub := s.subs[v.SubmissionID]
		if sub == nil {
			return errors.New("verdict not found")
		}
		lab := s.labs[sub.LabID]
		if lab == nil || (user.Role != RoleAdmin && !user.MemberOf(lab.ClassID)) {
			return errors.New("verdict not found")
		}
		if lab.Published {
			return errLabPublished
		}
	}
	if decision != "pass" && decision != "violation" {
		return errInvalidReview
	}
	var deduction float64
	if decision == "violation" {
		sub := s.subs[v.SubmissionID]
		if sub == nil {
			return errors.New("verdict not found")
		}
		if (v.Verdict != "violation" && len(evidence) == 0) || (len(evidence) > 0 && !evidenceMatchesCode(evidence, sub.Code)) {
			return errInvalidReview
		}
		found := false
		for _, constraint := range s.constraints[sub.LabID] {
			if constraint.ID == v.ConstraintID {
				deduction = constraint.Deduction
				found = true
				break
			}
		}
		if !found {
			return errInvalidReview
		}
	}
	v.Verdict = decision
	v.DeductionApplied = deduction
	v.ReviewedByTA = true
	if len(evidence) > 0 {
		v.Evidence = append([]EvidenceLine(nil), evidence...)
	}
	if deduction > 0 {
		if strings.TrimSpace(reason) != "" {
			v.Reason = strings.TrimSpace(reason)
		} else if v.Reason == "" {
			v.Reason = "The evidence lines violate this constraint."
		}
	}
	return nil
}

func evidenceMatchesCode(evidence []EvidenceLine, code string) bool {
	lines := strings.Split(code, "\n")
	for _, item := range evidence {
		if item.Line < 1 || item.Line > len(lines) || strings.TrimSpace(item.Text) != strings.TrimSpace(lines[item.Line-1]) {
			return false
		}
	}
	return true
}

func (s *InMemoryStore) ReviewItems(labID string) ([]ReviewItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reviewItemsLocked(labID), nil
}

func (s *InMemoryStore) reviewItemsLocked(labID string) []ReviewItem {
	constraints := make(map[string]*Constraint, len(s.constraints[labID]))
	for _, constraint := range s.constraints[labID] {
		constraints[constraint.ID] = constraint
	}
	items := make([]ReviewItem, 0)
	for _, verdict := range s.verdicts {
		sub := s.subs[verdict.SubmissionID]
		if sub == nil || sub.LabID != labID || s.latestSubmissionLocked(labID, sub.StudentID) != sub {
			continue
		}
		item := ReviewItem{
			Reason:    verdict.Reason,
			VerdictID: verdict.ID, SubmissionID: sub.ID, StudentID: sub.StudentID,
			ConstraintID: verdict.ConstraintID, Verdict: verdict.Verdict,
			Evidence:         append([]EvidenceLine{}, verdict.Evidence...),
			AppliedDeduction: verdict.DeductionApplied, Reviewed: verdict.ReviewedByTA,
		}
		if constraint := constraints[verdict.ConstraintID]; constraint != nil {
			item.ConstraintText = constraint.Text
			item.DefaultDeduction = constraint.Deduction
		}
		items = append(items, item)
	}
	return sampleReviewQueue(labID, items)
}

// latestSubmissionLocked applies FAQ-02's latest-before-deadline rule.
// Callers hold s.mu.
func (s *InMemoryStore) latestSubmissionLocked(labID, studentID string) *Submission {
	lab := s.labs[labID]
	if lab == nil {
		return nil
	}
	var latest *Submission
	for _, sub := range s.subs {
		if sub.LabID != labID || sub.StudentID != studentID || sub.CreatedAt.After(lab.ClosesAt) {
			continue
		}
		if latest == nil || sub.CreatedAt.After(latest.CreatedAt) ||
			(sub.CreatedAt.Equal(latest.CreatedAt) && sub.ID > latest.ID) {
			latest = sub
		}
	}
	return latest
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
