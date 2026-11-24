package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
)

// Judge evaluates a submission against a set of constraints.
type Judge interface {
	JudgeSubmission(ctx context.Context, sub *api.Submission, constraints []*api.Constraint) ([]*api.Verdict, error)
}

// SimpleJudge is a default fallback judge when no external engine is plugged in.
type SimpleJudge struct{}

func (j *SimpleJudge) JudgeSubmission(ctx context.Context, sub *api.Submission, constraints []*api.Constraint) ([]*api.Verdict, error) {
	var verdicts []*api.Verdict
	for _, c := range constraints {
		verdicts = append(verdicts, &api.Verdict{
			ID:           fmt.Sprintf("v-%s-%s", sub.ID, c.ID),
			SubmissionID: sub.ID,
			ConstraintID: c.ID,
			Verdict:      "pass",
			Evidence:     nil,
			ReviewedByTA: false,
			CreatedAt:    time.Now().UTC(),
		})
	}
	return verdicts, nil
}

// Worker processes jobs from the queue in an isolated background process.
type Worker struct {
	store        api.Store
	judge        Judge
	pollInterval time.Duration
}

// NewWorker initializes a new background worker.
func NewWorker(store api.Store, judge Judge, pollInterval time.Duration) *Worker {
	if judge == nil {
		judge = &SimpleJudge{}
	}
	if pollInterval <= 0 {
		pollInterval = 50 * time.Millisecond
	}
	return &Worker{
		store:        store,
		judge:        judge,
		pollInterval: pollInterval,
	}
}

// ProcessNextJob dequeues and processes a single job. Returns true if a job was processed.
func (w *Worker) ProcessNextJob(ctx context.Context) (bool, error) {
	job, err := w.store.DequeueJob()
	if err != nil {
		return false, fmt.Errorf("dequeue failed: %w", err)
	}
	if job == nil {
		return false, nil
	}

	sub, ok := w.store.GetSubmission(job.SubmissionID)
	if !ok {
		_ = w.store.CompleteJob(job.ID)
		return false, errors.New("submission not found for job")
	}

	_ = w.store.UpdateSubmissionStatus(sub.ID, "judging")

	constraints := w.store.Constraints(sub.LabID)
	verdicts, err := w.judge.JudgeSubmission(ctx, sub, constraints)
	if err != nil {
		// On unexpected error, record unsure verdicts
		for _, c := range constraints {
			_ = w.store.SaveVerdict(&api.Verdict{
				ID:           fmt.Sprintf("v-%s-%s", sub.ID, c.ID),
				SubmissionID: sub.ID,
				ConstraintID: c.ID,
				Verdict:      "unsure",
				Evidence:     nil,
				ReviewedByTA: false,
				CreatedAt:    time.Now().UTC(),
			})
		}
	} else {
		for _, v := range verdicts {
			_ = w.store.SaveVerdict(v)
		}
	}

	_ = w.store.UpdateSubmissionStatus(sub.ID, "judged")
	_ = w.store.CompleteJob(job.ID)
	return true, nil
}

// Run starts the worker event loop until the context is canceled.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for {
				processed, err := w.ProcessNextJob(ctx)
				if err != nil {
					log.Printf("worker error: %v", err)
				}
				if !processed {
					break
				}
			}
		}
	}
}
