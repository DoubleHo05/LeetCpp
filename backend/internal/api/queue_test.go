package api

import (
	"testing"
	"time"
)

func TestQueueEnqueueAndDequeue(t *testing.T) {
	store := NewInMemoryStore()

	// Initially queue is empty
	job, err := store.DequeueJob()
	if err != nil {
		t.Fatalf("unexpected error dequeuing empty queue: %v", err)
	}
	if job != nil {
		t.Fatalf("expected nil job from empty queue, got %+v", job)
	}

	// Enqueue a job
	created, err := store.EnqueueJob("sub-001")
	if err != nil {
		t.Fatalf("EnqueueJob failed: %v", err)
	}
	if created.Status != "pending" {
		t.Errorf("expected job status 'pending', got %q", created.Status)
	}

	// Dequeue the job
	dequeued, err := store.DequeueJob()
	if err != nil {
		t.Fatalf("DequeueJob failed: %v", err)
	}
	if dequeued == nil {
		t.Fatal("expected a job, got nil")
	}
	if dequeued.SubmissionID != "sub-001" {
		t.Errorf("expected submission ID 'sub-001', got %q", dequeued.SubmissionID)
	}
	if dequeued.Status != "processing" {
		t.Errorf("expected job status 'processing', got %q", dequeued.Status)
	}
	if dequeued.LockedAt == nil {
		t.Error("expected LockedAt to be set on dequeued job")
	}

	// Completing the job
	if err := store.CompleteJob(dequeued.ID); err != nil {
		t.Fatalf("CompleteJob failed: %v", err)
	}

	// Dequeue again should be empty
	next, err := store.DequeueJob()
	if err != nil || next != nil {
		t.Fatalf("expected empty queue after completion, got job=%+v, err=%v", next, err)
	}
}

func TestJudgedExactlyOnce(t *testing.T) {
	store := NewInMemoryStore()
	subID := "sub-exactly-once"

	// Simulate first judging run (worker processes submission)
	v1 := &Verdict{
		ID:           "v-1",
		SubmissionID: subID,
		ConstraintID: "C1",
		Verdict:      "violation",
		Evidence:     []EvidenceLine{{Line: 12, Text: "std::sort(a, a + n);"}},
		CreatedAt:    time.Now().UTC(),
	}
	if err := store.SaveVerdict(v1); err != nil {
		t.Fatalf("SaveVerdict failed: %v", err)
	}

	v2 := &Verdict{
		ID:           "v-2",
		SubmissionID: subID,
		ConstraintID: "C2",
		Verdict:      "pass",
		Evidence:     nil,
		CreatedAt:    time.Now().UTC(),
	}
	if err := store.SaveVerdict(v2); err != nil {
		t.Fatalf("SaveVerdict failed: %v", err)
	}

	// Verify we have 2 verdicts
	verdicts := store.VerdictsForSubmission(subID)
	if len(verdicts) != 2 {
		t.Fatalf("expected 2 verdicts, got %d", len(verdicts))
	}

	// Simulate worker was killed and restarts: judging runs a second time on the same submission
	v1Repeat := &Verdict{
		ID:           "v-1-repeat",
		SubmissionID: subID,
		ConstraintID: "C1",
		Verdict:      "violation",
		Evidence:     []EvidenceLine{{Line: 12, Text: "std::sort(a, a + n);"}},
		CreatedAt:    time.Now().UTC(),
	}
	if err := store.SaveVerdict(v1Repeat); err != nil {
		t.Fatalf("SaveVerdict on repeat failed: %v", err)
	}

	v2Repeat := &Verdict{
		ID:           "v-2-repeat",
		SubmissionID: subID,
		ConstraintID: "C2",
		Verdict:      "pass",
		Evidence:     nil,
		CreatedAt:    time.Now().UTC(),
	}
	if err := store.SaveVerdict(v2Repeat); err != nil {
		t.Fatalf("SaveVerdict on repeat failed: %v", err)
	}

	// Must be exactly one set of verdicts stored, NOT 4!
	verdictsAfterRepeat := store.VerdictsForSubmission(subID)
	if len(verdictsAfterRepeat) != 2 {
		t.Fatalf("expected exactly 2 verdicts after repeated judging, got %d (violated exact-once guarantee)", len(verdictsAfterRepeat))
	}
}

func TestPublishRefusalWithUnreviewedVerdicts(t *testing.T) {
	store := NewInMemoryStore()
	labID := "7c9e6679-7425-40de-944b-e07fc1f90ae7"
	subID := "0d5f2a9c-1d4e-4a5b-9c3e-8f7a6b5c4d3e"

	store.AddLab(&Lab{
		ID:       labID,
		ClassID:  "class-a",
		OpensAt:  time.Now().Add(-3 * time.Hour),
		ClosesAt: time.Now().Add(-1 * time.Hour),
	})
	store.AddConstraint(&Constraint{ID: "C1", LabID: labID, Text: "No sort", Deduction: 3})

	store.Create(&Submission{
		ID:        subID,
		LabID:     labID,
		StudentID: "u-alice",
		Filename:  "sort.cpp",
		Status:    "judged",
		CreatedAt: time.Now().Add(-2 * time.Hour).UTC(),
	}, "u-alice", labID, "key-1", "fp-1")

	// Store an unreviewed violation verdict
	verdict := &Verdict{
		ID:           "v-unreviewed",
		SubmissionID: subID,
		ConstraintID: "C1",
		Verdict:      "violation",
		Evidence:     []EvidenceLine{{Line: 12, Text: "std::sort(a, a + n);"}},
		ReviewedByTA: false,
		CreatedAt:    time.Now().UTC(),
	}
	if err := store.SaveVerdict(verdict); err != nil {
		t.Fatalf("SaveVerdict failed: %v", err)
	}

	// Attempting to publish must fail!
	if err := store.PublishLab(labID); err == nil {
		t.Fatal("expected PublishLab to fail when unreviewed violation verdicts exist, but it succeeded")
	}

	// TA reviews the verdict and applies deduction
	if err := store.ReviewVerdict(verdict.ID, "violation"); err != nil {
		t.Fatalf("ReviewVerdict failed: %v", err)
	}

	// Now publish must succeed!
	if err := store.PublishLab(labID); err != nil {
		t.Fatalf("expected PublishLab to succeed after review, got error: %v", err)
	}

	lab, ok := store.Lab(labID)
	if !ok || !lab.Published {
		t.Fatal("expected lab.Published to be true")
	}
}
