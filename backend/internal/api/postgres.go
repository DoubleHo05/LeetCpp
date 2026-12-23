package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

var _ Store = (*PostgresStore)(nil)

func (s *PostgresStore) ReserveModelBudget(labID string, amount, limit int64) (bool, error) {
	result, err := s.db.Exec(`UPDATE labs SET model_budget_used_micros = model_budget_used_micros + $2
		WHERE id = $1 AND model_budget_used_micros + $2 <= $3`, labID, amount, limit)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s *PostgresStore) RefundModelBudget(labID string, amount int64) error {
	_, err := s.db.Exec(`UPDATE labs SET model_budget_used_micros = model_budget_used_micros - $2 WHERE id = $1`, labID, amount)
	return err
}

func (s *PostgresStore) transaction(apply func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := apply(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PostgresStore) Lab(id string) (*Lab, bool) {
	var lab Lab
	var tests []byte
	err := s.db.QueryRow(`
		SELECT id, class_id, title, statement, opens_at, closes_at, published, published_at, test_cases
		FROM labs WHERE id::text = $1`, id).Scan(
		&lab.ID, &lab.ClassID, &lab.Title, &lab.Statement, &lab.OpensAt, &lab.ClosesAt, &lab.Published, &lab.PublishedAt, &tests)
	if err == nil {
		err = json.Unmarshal(tests, &lab.TestCases)
	}
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("read lab: %v", err)
		}
		return nil, false
	}
	return &lab, true
}

func (s *PostgresStore) ListLabs() ([]Lab, error) {
	rows, err := s.db.Query(`SELECT id, class_id, title, opens_at, closes_at, published
		FROM labs ORDER BY opens_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	labs := []Lab{}
	for rows.Next() {
		var lab Lab
		if err := rows.Scan(&lab.ID, &lab.ClassID, &lab.Title, &lab.OpensAt, &lab.ClosesAt, &lab.Published); err != nil {
			return nil, err
		}
		labs = append(labs, lab)
	}
	return labs, rows.Err()
}

func (s *PostgresStore) CreateLab(lab *Lab, constraints []*Constraint) error {
	tests, err := json.Marshal(lab.TestCases)
	if err != nil {
		return err
	}
	return s.transaction(func(tx *sql.Tx) error {
		result, err := tx.Exec(`
			INSERT INTO labs (id, class_id, title, statement, opens_at, closes_at, test_cases)
			VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (id) DO NOTHING`,
			lab.ID, lab.ClassID, lab.Title, lab.Statement, lab.OpensAt, lab.ClosesAt, tests)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrLabExists
		}
		for _, constraint := range constraints {
			if _, err := tx.Exec(`
				INSERT INTO constraints (lab_id, id, text, deduction, type) VALUES ($1, $2, $3, $4, $5)`,
				lab.ID, constraint.ID, constraint.Text, constraint.Deduction, constraint.Type); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *PostgresStore) PublishLab(labID string) error {
	return s.transaction(func(tx *sql.Tx) error {
		var closesAt time.Time
		if err := tx.QueryRow("SELECT closes_at FROM labs WHERE id = $1 FOR UPDATE", labID).Scan(&closesAt); err != nil {
			return err
		}
		if time.Now().Before(closesAt) {
			return errLabStillOpen
		}
		var pending bool
		err := tx.QueryRow(`
			SELECT EXISTS (
				SELECT 1 FROM submissions s
				JOIN labs l ON l.id = s.lab_id
				WHERE s.lab_id = $1 AND s.status IN ('queued', 'judging')
				AND s.id = (SELECT latest.id FROM submissions latest WHERE latest.lab_id = s.lab_id AND latest.student_id = s.student_id AND latest.created_at <= l.closes_at ORDER BY latest.created_at DESC, latest.id DESC LIMIT 1)
			)`, labID).Scan(&pending)
		if err != nil {
			return err
		}
		if pending {
			return errors.New("cannot publish while submissions or verdicts await review")
		}
		queue, err := readReviewQueue(tx, labID)
		if err != nil {
			return err
		}
		for _, item := range queue {
			if !item.Reviewed {
				return errors.New("cannot publish while verdicts await review")
			}
		}
		_, err = tx.Exec("UPDATE labs SET published = true, published_at = COALESCE(published_at, NOW()) WHERE id = $1", labID)
		return err
	})
}

func (s *PostgresStore) FindIdempotent(studentID, labID, key string) (string, *Submission, bool) {
	var fingerprint string
	var body []byte
	err := s.db.QueryRow(`
		SELECT fingerprint, response_body FROM idempotency_records
		WHERE student_id = $1 AND lab_id = $2 AND idempotency_key = $3`, studentID, labID, key).Scan(&fingerprint, &body)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("read submission receipt: %v", err)
		}
		return "", nil, false
	}
	var submission Submission
	if err := json.Unmarshal(body, &submission); err != nil {
		log.Printf("decode submission receipt: %v", err)
		return "", nil, false
	}
	return fingerprint, &submission, true
}

var errDuplicateSubmission = errors.New("duplicate submission receipt")

func (s *PostgresStore) CreateAndEnqueue(sub *Submission, key, fingerprint string) (bool, error) {
	body, err := json.Marshal(sub)
	if err != nil {
		return false, err
	}
	err = s.transaction(func(tx *sql.Tx) error {
		var published bool
		if err := tx.QueryRow("SELECT published FROM labs WHERE id = $1 FOR UPDATE", sub.LabID).Scan(&published); err != nil {
			return err
		}
		if published {
			return errLabPublished
		}
		if _, err := tx.Exec(`
			INSERT INTO submissions (id, lab_id, student_id, filename, size_bytes, sha256, code, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			sub.ID, sub.LabID, sub.StudentID, sub.Filename, sub.SizeBytes, sub.SHA256, sub.Code, sub.Status, sub.CreatedAt); err != nil {
			return err
		}
		result, err := tx.Exec(`
			INSERT INTO idempotency_records (student_id, lab_id, idempotency_key, fingerprint, submission_id, response_body)
			VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT DO NOTHING`,
			sub.StudentID, sub.LabID, key, fingerprint, sub.ID, body)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return errDuplicateSubmission
		}
		_, err = tx.Exec("INSERT INTO jobs (id, submission_id) VALUES ($1, $2)", newID(), sub.ID)
		return err
	})
	if errors.Is(err, errDuplicateSubmission) {
		return false, nil
	}
	return err == nil, err
}

func (s *PostgresStore) GetSubmission(id string) (*Submission, bool) {
	var sub Submission
	var testResults []byte
	err := s.db.QueryRow(`
		SELECT id, lab_id, student_id, filename, size_bytes, sha256, code, status, result, test_results, created_at
		FROM submissions WHERE id::text = $1`, id).Scan(
		&sub.ID, &sub.LabID, &sub.StudentID, &sub.Filename, &sub.SizeBytes, &sub.SHA256,
		&sub.Code, &sub.Status, &sub.Result, &testResults, &sub.CreatedAt)
	if err == nil {
		err = json.Unmarshal(testResults, &sub.TestResults)
	}
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("read submission: %v", err)
		}
		return nil, false
	}
	return &sub, true
}

func (s *PostgresStore) ListSubmissions(labID, studentID string) ([]SubmissionSummary, error) {
	rows, err := s.db.Query(`SELECT id, filename, status, result, created_at FROM submissions
		WHERE lab_id::text = $1 AND student_id = $2 ORDER BY created_at DESC, id DESC`, labID, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []SubmissionSummary{}
	for rows.Next() {
		var item SubmissionSummary
		if err := rows.Scan(&item.ID, &item.Filename, &item.Status, &item.Result, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) Constraints(labID string) ([]*Constraint, error) {
	rows, err := s.db.Query("SELECT id, text, deduction, type FROM constraints WHERE lab_id = $1 ORDER BY id", labID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var constraints []*Constraint
	for rows.Next() {
		constraint := &Constraint{LabID: labID}
		if err := rows.Scan(&constraint.ID, &constraint.Text, &constraint.Deduction, &constraint.Type); err != nil {
			return nil, err
		}
		constraints = append(constraints, constraint)
	}
	return constraints, rows.Err()
}

func (s *PostgresStore) DequeueJob() (*Job, error) {
	var job Job
	err := s.transaction(func(tx *sql.Tx) error {
		err := tx.QueryRow(`
			WITH claim AS (
				SELECT id FROM jobs
				WHERE status = 'pending' OR (status = 'processing' AND locked_at < NOW() - INTERVAL '15 minutes')
				ORDER BY created_at, id LIMIT 1 FOR UPDATE SKIP LOCKED
			)
			UPDATE jobs AS j SET status = 'processing', locked_at = clock_timestamp()
			FROM claim WHERE j.id = claim.id
			RETURNING j.id, j.submission_id, j.status, j.locked_at, j.created_at`).Scan(
			&job.ID, &job.SubmissionID, &job.Status, &job.LockedAt, &job.CreatedAt)
		if err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE submissions SET status = 'judging' WHERE id = $1", job.SubmissionID)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *PostgresStore) FinishJob(job *Job, result string, testResults []string, verdicts []*Verdict) error {
	results, err := json.Marshal(append([]string{}, testResults...))
	if err != nil {
		return err
	}
	return s.transaction(func(tx *sql.Tx) error {
		submissionID, err := updateJob(tx, job, "completed")
		if err != nil {
			return err
		}
		for _, verdict := range verdicts {
			if verdict.SubmissionID != submissionID {
				return errors.New("verdict belongs to another submission")
			}
			evidence, err := json.Marshal(append([]EvidenceLine{}, verdict.Evidence...))
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`
				INSERT INTO verdicts (id, submission_id, constraint_id, verdict, evidence, reason)
				VALUES ($1, $2, $3, $4, $5, $6) ON CONFLICT (submission_id, constraint_id) DO NOTHING`,
				newID(), submissionID, verdict.ConstraintID, verdict.Verdict, evidence, verdict.Reason); err != nil {
				return err
			}
		}
		_, err = tx.Exec("UPDATE submissions SET status = 'judged', result = $2, test_results = $3 WHERE id = $1", submissionID, result, results)
		return err
	})
}

func (s *PostgresStore) RetryJob(job *Job) error {
	return s.transaction(func(tx *sql.Tx) error {
		submissionID, err := updateJob(tx, job, "pending")
		if err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE submissions SET status = 'queued' WHERE id = $1", submissionID)
		return err
	})
}

func updateJob(tx *sql.Tx, job *Job, status string) (string, error) {
	var submissionID string
	err := tx.QueryRow(`
		UPDATE jobs SET status = $3::text, locked_at = NULL,
		completed_at = CASE WHEN $3 = 'completed' THEN NOW() ELSE NULL END
		WHERE id = $1 AND locked_at = $2 AND status = 'processing' RETURNING submission_id`,
		job.ID, job.LockedAt, status).Scan(&submissionID)
	if err != nil {
		return "", fmt.Errorf("close job claim: %w", err)
	}
	return submissionID, nil
}

func (s *PostgresStore) PublishedDeduction(submissionID string) (float64, bool, error) {
	var amount float64
	err := s.db.QueryRow(`
		SELECT COALESCE((
			SELECT SUM(v.deduction_applied) FROM verdicts v
			WHERE v.submission_id = s.id AND v.reviewed_by_ta AND v.verdict = 'violation'
		), 0)
		FROM submissions s JOIN labs l ON l.id = s.lab_id
		WHERE s.id = $1 AND l.published
		AND s.id = (SELECT latest.id FROM submissions latest WHERE latest.lab_id = s.lab_id AND latest.student_id = s.student_id AND latest.created_at <= l.closes_at ORDER BY latest.created_at DESC, latest.id DESC LIMIT 1)`, submissionID).Scan(&amount)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return amount, err == nil, err
}

func (s *PostgresStore) PublishedDeductions(submissionID string) ([]PublishedDeductionItem, error) {
	rows, err := s.db.Query(`
		SELECT v.id, v.constraint_id, c.text, v.deduction_applied, v.evidence, v.reason
		FROM submissions s
		JOIN labs l ON l.id = s.lab_id AND l.published
		JOIN verdicts v ON v.submission_id = s.id
		JOIN constraints c ON c.lab_id = s.lab_id AND c.id = v.constraint_id
		WHERE s.id = $1 AND v.reviewed_by_ta AND v.verdict = 'violation' AND v.deduction_applied > 0
		AND s.id = (SELECT latest.id FROM submissions latest WHERE latest.lab_id = s.lab_id AND latest.student_id = s.student_id AND latest.created_at <= l.closes_at ORDER BY latest.created_at DESC, latest.id DESC LIMIT 1)
		ORDER BY v.constraint_id`, submissionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]PublishedDeductionItem, 0)
	for rows.Next() {
		var item PublishedDeductionItem
		var evidence []byte
		if err := rows.Scan(&item.VerdictID, &item.ConstraintID, &item.ConstraintText, &item.Amount, &evidence, &item.Reason); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(evidence, &item.Evidence); err != nil {
			return nil, err
		}
		if item.Reason == "" {
			item.Reason = "The evidence lines violate this constraint."
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) ReviewItems(labID string) ([]ReviewItem, error) {
	return readReviewQueue(s.db, labID)
}

func readReviewQueue(db interface {
	Query(string, ...any) (*sql.Rows, error)
}, labID string) ([]ReviewItem, error) {
	rows, err := db.Query(`
		SELECT v.id, s.id, s.student_id, v.constraint_id, COALESCE(c.text, ''), v.verdict, v.evidence, COALESCE(c.deduction, 0), v.deduction_applied, v.reviewed_by_ta, v.reason
		FROM submissions s JOIN labs l ON l.id = s.lab_id JOIN verdicts v ON v.submission_id = s.id
		LEFT JOIN constraints c ON c.lab_id = s.lab_id AND c.id = v.constraint_id
		WHERE s.lab_id = $1
		AND s.id = (SELECT latest.id FROM submissions latest WHERE latest.lab_id = s.lab_id AND latest.student_id = s.student_id AND latest.created_at <= l.closes_at ORDER BY latest.created_at DESC, latest.id DESC LIMIT 1)
		ORDER BY s.created_at, s.id, c.id`, labID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ReviewItem, 0)
	for rows.Next() {
		var item ReviewItem
		var evidence []byte
		if err := rows.Scan(&item.VerdictID, &item.SubmissionID, &item.StudentID, &item.ConstraintID,
			&item.ConstraintText, &item.Verdict, &evidence, &item.DefaultDeduction, &item.AppliedDeduction, &item.Reviewed, &item.Reason); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(evidence, &item.Evidence); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return sampleReviewQueue(labID, items), nil
}

func (s *PostgresStore) ReviewVerdictAs(id, decision string, evidence []EvidenceLine, user *User, reason string) error {
	return s.transaction(func(tx *sql.Tx) error {
		var classID string
		var published bool
		var currentReason string
		var verdict string
		var code string
		var constraintDeduction sql.NullFloat64
		var currentEvidence []byte
		err := tx.QueryRow(`
			SELECT l.class_id, l.published, v.reason, v.verdict, c.deduction, v.evidence, s.code FROM verdicts v
			JOIN submissions s ON s.id = v.submission_id JOIN labs l ON l.id = s.lab_id
			LEFT JOIN constraints c ON c.lab_id = s.lab_id AND c.id = v.constraint_id
			WHERE v.id::text = $1 FOR UPDATE OF l, v`, id).Scan(&classID, &published, &currentReason, &verdict, &constraintDeduction, &currentEvidence, &code)
		if err != nil {
			return err
		}
		if user != nil && user.Role != RoleAdmin && !user.MemberOf(classID) {
			return sql.ErrNoRows
		}
		if published {
			return errLabPublished
		}
		if decision != "pass" && decision != "violation" {
			return errInvalidReview
		}
		if decision == "violation" && (!constraintDeduction.Valid || (verdict != "violation" && len(evidence) == 0) || (len(evidence) > 0 && !evidenceMatchesCode(evidence, code))) {
			return errInvalidReview
		}
		var deduction float64
		if decision == "violation" {
			deduction = constraintDeduction.Float64
		}
		if len(evidence) > 0 {
			currentEvidence, err = json.Marshal(evidence)
			if err != nil {
				return err
			}
		}
		if deduction > 0 {
			if strings.TrimSpace(reason) != "" {
				currentReason = strings.TrimSpace(reason)
			} else if currentReason == "" {
				currentReason = "The evidence lines violate this constraint."
			}
		}
		_, err = tx.Exec("UPDATE verdicts SET reviewed_by_ta = true, verdict = $2, deduction_applied = $3, reason = $4, evidence = $5 WHERE id = $1", id, decision, deduction, currentReason, currentEvidence)
		return err
	})
}

func (s *PostgresStore) LogModelCall(call *ModelCallLog) error {
	_, err := s.db.Exec(`
		INSERT INTO model_call_logs (id, submission_id, constraint_id, provider_request_id, model_name,
			tokens_in, tokens_out, duration_ms, cost_usd, skipped_reason, system_prompt, user_prompt, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		newID(), call.SubmissionID, call.ConstraintID, call.ProviderRequestID, call.ModelName,
		call.TokensIn, call.TokensOut, call.DurationMs, call.CostUSD, call.SkippedReason,
		call.SystemPrompt, call.UserPrompt, call.CreatedAt)
	return err
}
