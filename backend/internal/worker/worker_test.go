package worker

import (
	"context"
	"testing"
	"time"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
)

func TestWorkerLifecycle_JudgedExactlyOnce(t *testing.T) {
	store := api.NewInMemoryStore()
	labID := "lab-worker-test"

	store.AddLab(&api.Lab{
		ID:       labID,
		ClassID:  "class-1",
		OpensAt:  time.Now().Add(-1 * time.Hour),
		ClosesAt: time.Now().Add(1 * time.Hour),
	})

	store.AddConstraint(&api.Constraint{
		ID:        "C1",
		LabID:     labID,
		Text:      "Do not use `std::sort`",
		Deduction: 2.0,
		Type:      "hard_rule",
	})
	store.AddConstraint(&api.Constraint{
		ID:        "C2",
		LabID:     labID,
		Text:      "Implement merge sort recursively",
		Deduction: 3.0,
		Type:      "semantic",
	})

	// 1. Worker is stopped. Student submits code.
	subID := "sub-worker-01"
	sub := &api.Submission{
		ID:        subID,
		LabID:     labID,
		StudentID: "u-bob",
		Filename:  "merge.cpp",
		Code:      "void mergeSort() {}",
		Status:    "queued",
		CreatedAt: time.Now().UTC(),
	}
	store.Create(sub, "u-bob", labID, "key-w-1", "fp-w-1")
	_, err := store.EnqueueJob(subID)
	if err != nil {
		t.Fatalf("EnqueueJob failed: %v", err)
	}

	// Verify status is still queued while worker is off
	fetched, _ := store.GetSubmission(subID)
	if fetched.Status != "queued" {
		t.Fatalf("expected status 'queued' before worker starts, got %q", fetched.Status)
	}

	// 2. Start worker and process one job
	w := NewWorker(store, nil, 10*time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	processed, err := w.ProcessNextJob(ctx)
	if err != nil {
		t.Fatalf("ProcessNextJob failed: %v", err)
	}
	if !processed {
		t.Fatal("expected job to be processed, but ProcessNextJob returned false")
	}

	// Verify submission is now judged
	fetched, _ = store.GetSubmission(subID)
	if fetched.Status != "judged" {
		t.Fatalf("expected status 'judged', got %q", fetched.Status)
	}

	// Verify verdicts count
	verdicts := store.VerdictsForSubmission(subID)
	if len(verdicts) != 2 {
		t.Fatalf("expected 2 verdicts, got %d", len(verdicts))
	}

	// 3. Stop worker, restart worker, re-run on same submission (simulating crash/retry)
	// Even if job is re-enqueued and processed again:
	reJob, _ := store.EnqueueJob(subID)
	reProcessed, err := w.ProcessNextJob(ctx)
	if err != nil || !reProcessed {
		t.Fatalf("second ProcessNextJob failed: %v, reJob=%v", err, reJob)
	}

	// Must STILL have exactly 2 verdicts (exact-once guarantee)
	verdictsAfterRestart := store.VerdictsForSubmission(subID)
	if len(verdictsAfterRestart) != 2 {
		t.Fatalf("expected exactly 2 verdicts after worker rerun, got %d", len(verdictsAfterRestart))
	}
}
