package hardrules

import (
	"regexp"
	"strings"

	"github.com/DoubleHo05/LeetCpp/backend/internal/api"
)

var (
	banConstraintPrefixRegex = regexp.MustCompile(`(?i)^(?:Do\s+not\s+use|Do\s+not\s+call)\b`)
	backtickRegex            = regexp.MustCompile("`([^`]+)`")
)

// ExtractBannedNames parses a constraint string. If it begins with
// "Do not use" or "Do not call", it extracts all names inside backticks.
func ExtractBannedNames(constraint string) ([]string, bool) {
	trimmed := strings.TrimSpace(constraint)
	if !banConstraintPrefixRegex.MatchString(trimmed) {
		return nil, false
	}

	matches := backtickRegex.FindAllStringSubmatch(trimmed, -1)
	if len(matches) == 0 {
		return nil, false
	}

	var banned []string
	for _, m := range matches {
		if len(m) > 1 {
			banned = append(banned, strings.TrimSpace(m[1]))
		}
	}
	return banned, true
}

// RuleResult contains the verdict and evidence produced by hard rules.
type RuleResult struct {
	Verdict  string             `json:"verdict"` // "pass" or "violation"
	Evidence []api.EvidenceLine `json:"evidence"`
}

// Engine performs syntax-aware checks on C++ source code.
type Engine struct{}

// NewEngine creates a new hard rules engine.
func NewEngine() *Engine {
	return &Engine{}
}

// StripCommentsAndStrings returns the code with comments and string literals replaced
// by whitespace to preserve exact character and line counts.
func StripCommentsAndStrings(code string) string {
	var sb strings.Builder
	runes := []rune(code)
	n := len(runes)
	i := 0

	inSingleLineComment := false
	inMultiLineComment := false
	inString := false
	inChar := false
	inRawString := false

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
				sb.WriteString("  ")
				i += 2
			} else if ch == '"' {
				inString = false
				sb.WriteRune(' ')
				i++
			} else if ch == '\n' {
				sb.WriteRune('\n')
				i++
			} else {
				sb.WriteRune(' ')
				i++
			}
			continue
		}

		if inChar {
			if ch == '\\' && i+1 < n {
				sb.WriteString("  ")
				i += 2
			} else if ch == '\'' {
				inChar = false
				sb.WriteRune(' ')
				i++
			} else if ch == '\n' {
				sb.WriteRune('\n')
				i++
			} else {
				sb.WriteRune(' ')
				i++
			}
			continue
		}

		if inRawString {
			if ch == ')' && next == '"' {
				inRawString = false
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

		// Check entry into comments or strings
		if ch == 'R' && next == '"' && i+2 < n && runes[i+2] == '(' {
			inRawString = true
			sb.WriteString("   ")
			i += 3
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
			sb.WriteRune(' ')
			i++
			continue
		}

		if ch == '\'' {
			inChar = true
			sb.WriteRune(' ')
			i++
			continue
		}

		sb.WriteRune(ch)
		i++
	}

	return sb.String()
}

// EvaluateConstraint checks if a code violates a constraint using AST/syntax-aware parsing.
// Returns (result, true) if hard rule decided the constraint.
// Returns (RuleResult{}, false) if this is a semantic constraint for the model.
func (e *Engine) EvaluateConstraint(code, constraintText string) (RuleResult, bool) {
	bannedNames, isBanConstraint := ExtractBannedNames(constraintText)
	if !isBanConstraint {
		return RuleResult{}, false
	}

	cleaned := StripCommentsAndStrings(code)
	cleanedLines := strings.Split(cleaned, "\n")
	origLines := strings.Split(code, "\n")

	hasUsingNamespaceStd := strings.Contains(cleaned, "using namespace std;")

	for lineIdx, line := range cleanedLines {
		for _, banned := range bannedNames {
			if isBannedCallOnLine(line, banned, hasUsingNamespaceStd, cleaned) {
				origText := ""
				if lineIdx < len(origLines) {
					origText = origLines[lineIdx]
				}
				return RuleResult{
					Verdict: "violation",
					Evidence: []api.EvidenceLine{
						{
							Line: lineIdx + 1,
							Text: origText,
						},
					},
				}, true
			}
		}
	}

	// No violation found -> pass!
	return RuleResult{
		Verdict:  "pass",
		Evidence: nil,
	}, true
}

func isBannedCallOnLine(line, banned string, hasUsingStd bool, fullCleaned string) bool {
	// Normalize banned (e.g. "std::sort" -> target "std::sort")
	if banned == "std::sort" {
		// Matches direct qualified std::sort(...) or ::std::sort(...) or std::ranges::sort(...)
		// Must not be preceded by another namespace (e.g. MyLib::std::sort) or dot/arrow
		patterns := []string{
			`(?:::)?std::sort\s*\(`,
			`(?:::)?std::ranges::sort\s*\(`,
		}
		for _, p := range patterns {
			re := regexp.MustCompile(p)
			loc := re.FindStringIndex(line)
			if loc != nil {
				start := loc[0]
				prefix := line[:start]
				trimmedPrefix := strings.TrimRight(prefix, " \t")
				if strings.HasSuffix(trimmedPrefix, ".") || strings.HasSuffix(trimmedPrefix, "->") || strings.HasSuffix(trimmedPrefix, "::") {
					continue
				}
				return true
			}
		}

		// If using namespace std; is present, check for unqualified sort(...)
		if hasUsingStd {
			re := regexp.MustCompile(`\bsort\s*\(`)
			locs := re.FindAllStringIndex(line, -1)
			for _, loc := range locs {
				start := loc[0]
				prefix := line[:start]
				trimmedPrefix := strings.TrimRight(prefix, " \t")
				// Must not be preceded by namespace (::) or member accessor (. or ->)
				if strings.HasSuffix(trimmedPrefix, ".") || strings.HasSuffix(trimmedPrefix, "->") || strings.HasSuffix(trimmedPrefix, "::") {
					continue
				}
				// Also check if user defined their own function `sort` in global or local scope
				if !isUserDefinedFunction(fullCleaned, "sort") {
					return true
				}
			}
		}
	} else if banned == "std::stable_sort" {
		re := regexp.MustCompile(`(?:::)?std::stable_sort\s*\(`)
		if re.MatchString(line) {
			return true
		}
	} else if banned == "qsort" {
		re := regexp.MustCompile(`\bqsort\s*\(`)
		locs := re.FindAllStringIndex(line, -1)
		for _, loc := range locs {
			start := loc[0]
			prefix := line[:start]
			trimmedPrefix := strings.TrimRight(prefix, " \t")
			if strings.HasSuffix(trimmedPrefix, ".") || strings.HasSuffix(trimmedPrefix, "->") || strings.HasSuffix(trimmedPrefix, "::") {
				continue
			}
			return true
		}
	} else {
		// Generic banned identifier
		escaped := regexp.QuoteMeta(banned)
		re := regexp.MustCompile(`\b` + escaped + `\s*\(`)
		if re.MatchString(line) {
			return true
		}
	}

	return false
}

func isUserDefinedFunction(fullCleaned, funcName string) bool {
	// Look for definitions like "void sort(", "int sort(", "auto sort("
	pattern := `(?:void|int|bool|auto|template\s*<[^>]*>\s*void)\s+` + regexp.QuoteMeta(funcName) + `\s*\(`
	re := regexp.MustCompile(pattern)
	return re.MatchString(fullCleaned)
}
