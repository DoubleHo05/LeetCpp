package modeljudge

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
)

var (
	// Matches student ID comments like "// Student ID: 23120001" or "// Author: Nguyen Van A"
	identityRegex = regexp.MustCompile(`(?i)(?:student\s*id|mssv|author|name|sinh\s*vien)[:=\s]+[^\n\r]+`)
)

// CleanCodeAndStripComments removes comments and author identity while strictly
// preserving line numbers by replacing removed content with spaces and keeping newlines.
func CleanCodeAndStripComments(code string) string {
	runes := []rune(code)
	n := len(runes)
	var sb strings.Builder
	i := 0

	inSingleLineComment := false
	inMultiLineComment := false
	inString := false

	for i < n {
		ch := runes[i]
		next := rune(0)
		if i+1 < n {
			next = runes[i+1]
		}

		if inSingleLineComment {
			if ch == '\n' {
				inSingleLineComment = false
				sb.WriteRune('\n')
			} else {
				sb.WriteRune(' ')
			}
			i++
			continue
		}

		if inMultiLineComment {
			if ch == '*' && next == '/' {
				inMultiLineComment = false
				sb.WriteString("  ")
				i += 2
			} else if ch == '\n' {
				sb.WriteRune('\n')
				i++
			} else {
				sb.WriteRune(' ')
				i++
			}
			continue
		}

		if inString {
			if ch == '\\' && i+1 < n {
				sb.WriteRune(ch)
				sb.WriteRune(next)
				i += 2
				continue
			}
			if ch == '"' {
				inString = false
			}
			sb.WriteRune(ch)
			i++
			continue
		}

		if ch == '/' && next == '/' {
			inSingleLineComment = true
			sb.WriteString("  ")
			i += 2
			continue
		}

		if ch == '/' && next == '*' {
			inMultiLineComment = true
			sb.WriteString("  ")
			i += 2
			continue
		}

		if ch == '"' {
			inString = true
			sb.WriteRune(ch)
			i++
			continue
		}

		sb.WriteRune(ch)
		i++
	}

	result := sb.String()
	// Also ensure no identity patterns remain
	result = identityRegex.ReplaceAllStringFunc(result, func(s string) string {
		return strings.Repeat(" ", len(s))
	})

	return result
}

// ValidateModelOutput parses and strictly validates LLM output against the schema and source code.
// If any check fails (syntax error, unknown verdict, evidence mismatch), it falls back to "unsure".
func ValidateModelOutput(rawJSON string, originalCode string, expectedConstraint string) (string, []api.EvidenceLine) {
	// First extract JSON block if model wrapped in markdown ```json ... ```
	cleanedJSON := strings.TrimSpace(rawJSON)
	if idx := strings.Index(cleanedJSON, "```json"); idx != -1 {
		cleanedJSON = cleanedJSON[idx+7:]
		if endIdx := strings.Index(cleanedJSON, "```"); endIdx != -1 {
			cleanedJSON = cleanedJSON[:endIdx]
		}
	} else if idx := strings.Index(cleanedJSON, "```"); idx != -1 {
		cleanedJSON = cleanedJSON[idx+3:]
		if endIdx := strings.Index(cleanedJSON, "```"); endIdx != -1 {
			cleanedJSON = cleanedJSON[:endIdx]
		}
	}
	cleanedJSON = strings.TrimSpace(cleanedJSON)

	var output RawModelOutput
	if err := json.Unmarshal([]byte(cleanedJSON), &output); err != nil {
		// Schema violation -> fallback to unsure
		return "unsure", nil
	}

	verdict := strings.ToLower(strings.TrimSpace(output.Verdict))
	switch verdict {
	case "pass":
		return "pass", nil
	case "violation":
		// Must validate evidence
		lines := strings.Split(originalCode, "\n")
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
			trimmedOrig := strings.TrimSpace(origLine)
			trimmedEv := strings.TrimSpace(ev.Text)

			// Evidence text MUST match submitted code exactly
			if trimmedEv == "" || !strings.Contains(trimmedOrig, trimmedEv) {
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
