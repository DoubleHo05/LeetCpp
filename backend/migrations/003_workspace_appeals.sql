ALTER TABLE labs ADD COLUMN IF NOT EXISTS published_at TIMESTAMPTZ;
ALTER TABLE verdicts ADD COLUMN IF NOT EXISTS review_reason TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS appeals (
    verdict_id UUID PRIMARY KEY REFERENCES verdicts(id) ON DELETE CASCADE,
    explanation TEXT NOT NULL CHECK (length(explanation) BETWEEN 1 AND 2000),
    original_deduction NUMERIC(4, 2) NOT NULL CHECK (original_deduction > 0),
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'rejected')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    decided_at TIMESTAMPTZ,
    decided_by TEXT,
    decision_reason TEXT,
    CHECK ((status = 'pending' AND decided_at IS NULL AND decided_by IS NULL AND decision_reason IS NULL)
        OR (status <> 'pending' AND decided_at IS NOT NULL AND decided_by IS NOT NULL AND decision_reason IS NOT NULL AND length(decision_reason) BETWEEN 1 AND 2000))
);
