-- 001_initial_schema.sql
-- PostgreSQL schema for LeeTKOB (PA#3)

CREATE TABLE IF NOT EXISTS labs (
    id UUID PRIMARY KEY,
    class_id TEXT NOT NULL,
    title TEXT NOT NULL,
    statement TEXT NOT NULL,
    opens_at TIMESTAMPTZ NOT NULL,
    closes_at TIMESTAMPTZ NOT NULL,
    published BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS constraints (
    id TEXT NOT NULL,
    lab_id UUID NOT NULL REFERENCES labs(id) ON DELETE CASCADE,
    text TEXT NOT NULL,
    deduction NUMERIC(4, 2) NOT NULL DEFAULT 0.00,
    type TEXT NOT NULL DEFAULT 'semantic', -- 'hard_rule' or 'semantic'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (lab_id, id)
);

CREATE TABLE IF NOT EXISTS submissions (
    id UUID PRIMARY KEY,
    lab_id UUID NOT NULL REFERENCES labs(id) ON DELETE CASCADE,
    student_id TEXT NOT NULL,
    filename TEXT NOT NULL,
    size_bytes INTEGER NOT NULL,
    sha256 TEXT NOT NULL,
    code TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'queued', -- 'queued', 'judging', 'judged'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS idempotency_records (
    student_id TEXT NOT NULL,
    lab_id UUID NOT NULL REFERENCES labs(id) ON DELETE CASCADE,
    idempotency_key TEXT NOT NULL,
    fingerprint TEXT NOT NULL,
    submission_id UUID NOT NULL REFERENCES submissions(id) ON DELETE CASCADE,
    response_body JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (student_id, lab_id, idempotency_key)
);

CREATE TABLE IF NOT EXISTS jobs (
    id UUID PRIMARY KEY,
    submission_id UUID NOT NULL REFERENCES submissions(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'pending', -- 'pending', 'processing', 'completed', 'failed'
    locked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS verdicts (
    id UUID PRIMARY KEY,
    submission_id UUID NOT NULL REFERENCES submissions(id) ON DELETE CASCADE,
    constraint_id TEXT NOT NULL,
    verdict TEXT NOT NULL, -- 'pass', 'violation', 'unsure'
    evidence JSONB NOT NULL DEFAULT '[]',
    deduction_applied NUMERIC(4, 2) NOT NULL DEFAULT 0.00,
    reviewed_by_ta BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (submission_id, constraint_id)
);

CREATE TABLE IF NOT EXISTS model_call_logs (
    id UUID PRIMARY KEY,
    submission_id UUID REFERENCES submissions(id) ON DELETE SET NULL,
    constraint_id TEXT,
    provider_request_id TEXT NOT NULL,
    model_name TEXT NOT NULL,
    tokens_in INTEGER NOT NULL,
    tokens_out INTEGER NOT NULL,
    duration_ms INTEGER NOT NULL,
    cost_usd NUMERIC(8, 6) NOT NULL,
    skipped_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_jobs_pending ON jobs(created_at ASC) WHERE status = 'pending';
CREATE INDEX IF NOT EXISTS idx_submissions_lab ON submissions(lab_id);
CREATE INDEX IF NOT EXISTS idx_verdicts_submission ON verdicts(submission_id);
