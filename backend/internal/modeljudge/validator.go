package modeljudge

import (
	"encoding/json"
	"io"
	"regexp"
	"strings"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
	"github.com/DoubleHo05/LeetCpp/backend/internal/hardrules"
)

var (
	// Matches student ID comments like "// Student ID: 23120001" or "// Author: Nguyen Van A"
	identityRegex = regexp.MustCompile(`(?i)(?:student\s*id|mssv|author|name|sinh\s*vien)[:=\s]+[^\n\r]+`)
)

// CleanCodeAndStripComments removes comments and author identity while strictly
// preserving line numbers by replacing removed content with spaces and keeping newlines.
func CleanCodeAndStripComments(code string) string {
	result := hardrules.StripComments(code)
	// Also ensure no identity patterns remain
	result = identityRegex.ReplaceAllStringFunc(result, func(s string) string {
		return strings.Repeat(" ", len(s))
	})

	return result
}

// ValidateModelOutput parses and strictly validates LLM output against the schema and source code.
// If any check fails (syntax error, unknown verdict, evidence mismatch), it falls back to "unsure".
func ValidateModelOutput(rawJSON string, originalCode string, expectedConstraint string) (string, []api.EvidenceLine) {
	// encoding/json normally accepts repeated and case-insensitive field names.
	keys := json.NewDecoder(strings.NewReader(rawJSON))
	if first, err := keys.Token(); err != nil || first != json.Delim('{') {
		return "unsure", nil
	}
	seen := make(map[string]bool)
	for keys.More() {
		key, err := keys.Token()
		name, ok := key.(string)
		var value json.RawMessage
		if err != nil || !ok || seen[name] || (name != "constraint" && name != "verdict" && name != "evidence") || keys.Decode(&value) != nil {
			return "unsure", nil
		}
		seen[name] = true
	}
	decoder := json.NewDecoder(strings.NewReader(rawJSON))
	decoder.DisallowUnknownFields()
	var output RawModelOutput
	if err := decoder.Decode(&output); err != nil {
		return "unsure", nil
	}
	var extra json.RawMessage
	if decoder.Decode(&extra) != io.EOF || output.Constraint != expectedConstraint || output.Evidence == nil {
		return "unsure", nil
	}

	switch output.Verdict {
	case "pass":
		if len(output.Evidence) != 0 {
			return "unsure", nil
		}
		return "pass", nil
	case "violation":
		// Must validate evidence
		lines := strings.Split(originalCode, "\n")
		cleanedLines := strings.Split(CleanCodeAndStripComments(originalCode), "\n")
		var validatedEvidence []api.EvidenceLine

		if len(output.Evidence) == 0 {
			// A violation without evidence is invalid -> unsure
			return "unsure", nil
		}

		for _, ev := range output.Evidence {
			if ev.Line < 1 || ev.Line > len(lines) {
				// Line out of range -> unsure
				return "unsure", nil
			}
			origLine := lines[ev.Line-1]
			trimmedSource := strings.TrimSpace(cleanedLines[ev.Line-1])
			trimmedEv := strings.TrimSpace(ev.Text)

			if trimmedEv == "" || trimmedSource != trimmedEv {
				return "unsure", nil
			}

			validatedEvidence = append(validatedEvidence, api.EvidenceLine{
				Line: ev.Line,
				Text: origLine,
			})
		}
		return "violation", validatedEvidence
	case "unsure":
		return "unsure", nil
	default:
		// Unknown verdict string -> fallback to unsure
		return "unsure", nil
	}
}
