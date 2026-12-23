package api

import (
	"database/sql"
	"errors"
	"math"
	"time"
)

func (s *PostgresStore) CreateAppeal(verdictID, studentID, explanation string, now time.Time) (*Appeal, error) {
	var appeal *Appeal
	err := s.transaction(func(tx *sql.Tx) error {
		var subID, ownerID, verdict string
		var amount float64
		var reviewed, published bool
		var publishedAt sql.NullTime
		err := tx.QueryRow(`
			SELECT s.id, s.student_id, v.verdict, v.deduction_applied, v.reviewed_by_ta, l.published, l.published_at
			FROM verdicts v JOIN submissions s ON s.id = v.submission_id
			JOIN labs l ON l.id = s.lab_id
			WHERE v.id::text = $1
			AND s.id = (SELECT latest.id FROM submissions latest WHERE latest.lab_id = s.lab_id AND latest.student_id = s.student_id AND latest.created_at <= l.closes_at ORDER BY latest.created_at DESC, latest.id DESC LIMIT 1)
			FOR UPDATE OF v, l`, verdictID).
			Scan(&subID, &ownerID, &verdict, &amount, &reviewed, &published, &publishedAt)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && ownerID != studentID) {
			return errAppealNotFound
		}
		if err != nil {
			return err
		}
		if !published || !publishedAt.Valid {
			return errAppealNotOpen
		}
		if now.After(publishedAt.Time.Add(7 * 24 * time.Hour)) {
			return errAppealExpired
		}
		if verdict != "violation" || !reviewed || amount <= 0 {
			return errAppealNotAllowed
		}
		a := &Appeal{ID: newID(), VerdictID: verdictID, SubmissionID: subID,
			StudentID: studentID, Explanation: explanation, Status: "pending",
			PriorDeduction: amount, NewDeduction: amount, CreatedAt: now}
		result, err := tx.Exec(`
			INSERT INTO appeals (id, verdict_id, student_id, explanation, prior_deduction, new_deduction, created_at)
			VALUES ($1, $2, $3, $4, $5, $5, $6) ON CONFLICT (verdict_id) DO NOTHING`,
			a.ID, verdictID, studentID, explanation, amount, now)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return errAppealDuplicate
		}
		var total float64
		if err := tx.QueryRow(`SELECT COALESCE(SUM(deduction_applied), 0) FROM verdicts
			WHERE submission_id = $1 AND reviewed_by_ta AND verdict = 'violation'`, subID).Scan(&total); err != nil {
			return err
		}
		mark := math.Max(0, math.Round((10-total)*100)/100)
		_, err = tx.Exec(`
			INSERT INTO appeal_audit (id, appeal_id, actor_id, action, prior_deduction, new_deduction, prior_mark, new_mark, reason, created_at)
			VALUES ($1, $2, $3, 'submitted', $4, $4, $5, $5, $6, $7)`,
			newID(), a.ID, studentID, amount, mark, explanation, now)
		if err != nil {
			return err
		}
		appeal = a
		return nil
	})
	return appeal, err
}

func (s *PostgresStore) DecideAppeal(appealID string, actor *User, accept bool, reason string, now time.Time) error {
	return s.transaction(func(tx *sql.Tx) error {
		var status, classID, submissionID string
		var amount float64
		err := tx.QueryRow(`
			SELECT a.status, l.class_id, v.deduction_applied, s.id
			FROM appeals a JOIN verdicts v ON v.id = a.verdict_id
			JOIN submissions s ON s.id = v.submission_id JOIN labs l ON l.id = s.lab_id
			WHERE a.id::text = $1 FOR UPDATE OF a, v, l`, appealID).
			Scan(&status, &classID, &amount, &submissionID)
		if errors.Is(err, sql.ErrNoRows) {
			return errAppealNotFound
		}
		if err != nil {
			return err
		}
		if actor.Role != RoleAdmin && !actor.MemberOf(classID) {
			return errAppealNotFound
		}
		if status != "pending" {
			return errAppealClosed
		}
		var total float64
		if err := tx.QueryRow(`SELECT COALESCE(SUM(deduction_applied), 0) FROM verdicts
			WHERE submission_id = $1 AND reviewed_by_ta AND verdict = 'violation'`, submissionID).Scan(&total); err != nil {
			return err
		}
		priorMark := math.Max(0, math.Round((10-total)*100)/100)
		newMark := priorMark
		decision := "rejected"
		newAmount := amount
		if accept {
			decision = "accepted"
			newAmount = 0
			newMark = math.Max(0, math.Round((10-total+amount)*100)/100)
			if _, err := tx.Exec(`UPDATE verdicts SET deduction_applied = 0 WHERE id = (SELECT verdict_id FROM appeals WHERE id::text = $1)`, appealID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`
			UPDATE appeals SET status = $2, decision_reason = $3, decided_by = $4, decided_at = $5, new_deduction = $6
			WHERE id::text = $1`, appealID, decision, reason, actor.ID, now, newAmount); err != nil {
			return err
		}
		_, err = tx.Exec(`
			INSERT INTO appeal_audit (id, appeal_id, actor_id, action, prior_deduction, new_deduction, prior_mark, new_mark, reason, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			newID(), appealID, actor.ID, decision, amount, newAmount, priorMark, newMark, reason, now)
		return err
	})
}

func (s *PostgresStore) AppealsForSubmission(submissionID string) ([]Appeal, error) {
	return readAppeals(s.db, `v.submission_id::text = $1`, submissionID)
}

func (s *PostgresStore) PendingAppeals(labID string) ([]Appeal, error) {
	return readAppeals(s.db, `s.lab_id::text = $1 AND a.status = 'pending'`, labID)
}

func readAppeals(db *sql.DB, predicate, id string) ([]Appeal, error) {
	rows, err := db.Query(`
		SELECT a.id, a.verdict_id, v.submission_id, a.student_id, a.explanation, a.status,
			a.decision_reason, a.decided_by, a.prior_deduction, a.new_deduction, a.created_at, a.decided_at
		FROM appeals a JOIN verdicts v ON v.id = a.verdict_id JOIN submissions s ON s.id = v.submission_id
		WHERE `+predicate+` ORDER BY a.created_at, a.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Appeal, 0)
	for rows.Next() {
		var a Appeal
		if err := rows.Scan(&a.ID, &a.VerdictID, &a.SubmissionID, &a.StudentID, &a.Explanation,
			&a.Status, &a.DecisionReason, &a.DecidedBy, &a.PriorDeduction, &a.NewDeduction,
			&a.CreatedAt, &a.DecidedAt); err != nil {
			return nil, err
		}
		items = append(items, a)
	}
	return items, rows.Err()
}
