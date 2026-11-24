package modeljudge

import (
	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
)

// RawModelOutput represents the expected JSON response from the LLM.
// Note: per syllabus rule, NO deduction or score fields are allowed.
type RawModelOutput struct {
	Constraint string             `json:"constraint"`
	Verdict    string             `json:"verdict"` // "pass", "violation", "unsure"
	Evidence   []api.EvidenceLine `json:"evidence"`
}

// ModelCallResult contains the validated verdict, evidence, and audit telemetry.
type ModelCallResult struct {
	Verdict           string
	Evidence          []api.EvidenceLine
	ProviderRequestID string
	ModelName         string
	TokensIn          int
	TokensOut         int
	DurationMs        int
	CostUSD           float64
	SkippedReason     string
}
