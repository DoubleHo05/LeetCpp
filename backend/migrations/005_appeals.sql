ALTER TABLE labs ADD COLUMN IF NOT EXISTS published_at TIMESTAMPTZ;
UPDATE labs SET published_at = NOW() WHERE published AND published_at IS NULL;

CREATE TABLE IF NOT EXISTS appeals (
    id UUID PRIMARY KEY,
    verdict_id UUID NOT NULL UNIQUE REFERENCES verdicts(id) ON DELETE CASCADE,
    student_id TEXT NOT NULL,
    explanation TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'rejected')),
    decision_reason TEXT NOT NULL DEFAULT '',
    decided_by TEXT NOT NULL DEFAULT '',
    prior_deduction NUMERIC(4, 2) NOT NULL,
    new_deduction NUMERIC(4, 2) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    decided_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS appeal_audit (
    id UUID PRIMARY KEY,
    appeal_id UUID NOT NULL REFERENCES appeals(id) ON DELETE CASCADE,
    actor_id TEXT NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('submitted', 'accepted', 'rejected')),
    prior_deduction NUMERIC(4, 2) NOT NULL,
    new_deduction NUMERIC(4, 2) NOT NULL,
    prior_mark NUMERIC(4, 2) NOT NULL,
    new_mark NUMERIC(4, 2) NOT NULL,
    reason TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_appeals_student ON appeals(student_id, created_at);
CREATE INDEX IF NOT EXISTS idx_appeals_status ON appeals(status, created_at);
