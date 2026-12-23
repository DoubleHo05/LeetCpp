package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
	"github.com/DoubleHo05/LeetCpp/backend/internal/sandbox"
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

type SubmissionRunner interface {
	Run(ctx context.Context, code, input string) (*sandbox.RunResult, error)
}

// Worker processes jobs from the queue in an isolated background process.
type Worker struct {
	store        api.Store
	judge        Judge
	runner       SubmissionRunner
	pollInterval time.Duration
}

// NewWorker initializes a new background worker.
func NewWorker(store api.Store, judge Judge, runner SubmissionRunner, pollInterval time.Duration) *Worker {
	if judge == nil {
		judge = &SimpleJudge{}
	}
	if pollInterval <= 0 {
		pollInterval = 50 * time.Millisecond
	}
	return &Worker{
		store:        store,
		judge:        judge,
		runner:       runner,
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
		return false, errors.Join(errors.New("submission not found for job"), w.store.RetryJob(job))
	}
	log.Printf("submission_id=%s job_id=%s stage=queue.dequeued queue_age_ms=%d", sub.ID, job.ID, time.Since(job.CreatedAt).Milliseconds())

	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	startedAt := time.Now()
	result, testResults, err := w.runTests(ctx, sub)
	if err != nil {
		log.Printf("submission_id=%s job_id=%s stage=tests.failed duration_ms=%d error=%v", sub.ID, job.ID, time.Since(startedAt).Milliseconds(), err)
		return false, errors.Join(err, w.store.RetryJob(job))
	}
	log.Printf("submission_id=%s job_id=%s stage=tests.completed result=%s duration_ms=%d", sub.ID, job.ID, result, time.Since(startedAt).Milliseconds())
	var verdicts []*api.Verdict
	if result == "accepted" {
		constraints, err := w.store.Constraints(sub.LabID)
		if err != nil {
			return false, errors.Join(err, w.store.RetryJob(job))
		}
		judgeStartedAt := time.Now()
		verdicts, err = w.judge.JudgeSubmission(ctx, sub, constraints)
		if err != nil || ctx.Err() != nil {
			log.Printf("submission_id=%s job_id=%s stage=judge.failed duration_ms=%d error=%v", sub.ID, job.ID, time.Since(judgeStartedAt).Milliseconds(), errors.Join(err, ctx.Err()))
			return false, errors.Join(err, ctx.Err(), w.store.RetryJob(job))
		}
		log.Printf("submission_id=%s job_id=%s stage=judge.completed duration_ms=%d verdict_count=%d", sub.ID, job.ID, time.Since(judgeStartedAt).Milliseconds(), len(verdicts))
	}
	if err := w.store.FinishJob(job, result, testResults, verdicts); err != nil {
		log.Printf("submission_id=%s job_id=%s stage=verdicts.persist_failed error=%v", sub.ID, job.ID, err)
		return false, errors.Join(err, w.store.RetryJob(job))
	}
	log.Printf("submission_id=%s job_id=%s stage=verdicts.persisted result=%s verdict_count=%d total_ms=%d", sub.ID, job.ID, result, len(verdicts), time.Since(startedAt).Milliseconds())
	return true, nil
}

func (w *Worker) runTests(ctx context.Context, sub *api.Submission) (string, []string, error) {
	if w.runner == nil {
		return "accepted", nil, nil
	}
	lab, ok := w.store.Lab(sub.LabID)
	if !ok || len(lab.TestCases) == 0 {
		return "", nil, errors.New("lab has no configured tests")
	}
	overall := "accepted"
	results := make([]string, len(lab.TestCases))
	for i, test := range lab.TestCases {
		if test.ExpectedOutput == nil {
			return "", nil, errors.New("lab test has no expected output")
		}
		testStartedAt := time.Now()
		run, err := w.runner.Run(ctx, sub.Code, test.Input)
		if err != nil {
			return "", nil, err
		}
		results[i] = testResult(run, *test.ExpectedOutput)
		log.Printf("submission_id=%s stage=sandbox.test_completed test_index=%d result=%s duration_ms=%d", sub.ID, i, results[i], time.Since(testStartedAt).Milliseconds())
		if results[i] == "compile_error" {
			for j := range results {
				results[j] = "compile_error"
			}
			return "compile_error", results, nil
		}
		if overall == "accepted" {
			overall = results[i]
		}
	}
	return overall, results, nil
}

func testResult(run *sandbox.RunResult, expected string) string {
	switch {
	case run.OOMKilled:
		return "memory_limit"
	case run.TimedOut || run.ExitCode == 152 || run.ExitCode == 137:
		return "time_limit"
	case run.OutputCapped:
		return "output_limit"
	case run.ExitCode == 100:
		return "compile_error"
	case run.ExitCode != 0:
		return "runtime_error"
	case !slices.Equal(strings.Fields(run.Stdout), strings.Fields(expected)):
		return "wrong_answer"
	default:
		return "accepted"
	}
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
