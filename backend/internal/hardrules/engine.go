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

// StripComments preserves byte offsets and line numbers.
func StripComments(code string) string { return maskSource(code, false) }

func maskSource(code string, maskLiterals bool) string {
	buf := []byte(code)
	for i := 0; i < len(code); {
		start := i
		mask := true
		switch {
		case strings.HasPrefix(code[i:], "//"):
			i += 2
			for i < len(code) && code[i] != '\n' {
				if strings.HasPrefix(code[i:], "\\\n") {
					i += 2
				} else if strings.HasPrefix(code[i:], "\\\r\n") {
					i += 3
				} else {
					i++
				}
			}
		case strings.HasPrefix(code[i:], "/*"):
			end := strings.Index(code[i+2:], "*/")
			i = len(code)
			if end >= 0 {
				i = start + 2 + end + 2
			}
		case strings.HasPrefix(code[i:], `R"`):
			raw := code[i+2:]
			delimEnd := strings.IndexByte(raw, '(')
			if delimEnd < 0 || delimEnd > 16 ||
				strings.ContainsAny(raw[:delimEnd], " \t\n\r)\\") {
				i++
				continue
			}
			closing := ")" + raw[:delimEnd] + `"`
			body := i + 2 + delimEnd + 1
			end := strings.Index(code[body:], closing)
			i = len(code)
			if end >= 0 {
				i = body + end + len(closing)
			}
			mask = maskLiterals
		case code[i] == '"' || code[i] == '\'':
			quote := code[i]
			i++
			for i < len(code) {
				switch {
				case code[i] == '\\' && i+1 < len(code):
					i += 2
				case code[i] == quote:
					i++
					goto literalDone
				default:
					i++
				}
			}
		literalDone:
			mask = maskLiterals
		default:
			i++
			continue
		}
		if mask {
			for j := start; j < i; j++ {
				if buf[j] != '\n' && buf[j] != '\r' {
					buf[j] = ' '
				}
			}
		}
	}
	return string(buf)
}

var sourceToken = regexp.MustCompile(`[a-zA-Z_][a-zA-Z0-9_]*|::|->|[^\s]`)

type token struct {
	text string
	line int
}

func tokenize(code string) []token {
	var tokens []token
	line, offset := 1, 0
	for _, bounds := range sourceToken.FindAllStringIndex(code, -1) {
		line += strings.Count(code[offset:bounds[0]], "\n")
		tokens = append(tokens, token{code[bounds[0]:bounds[1]], line})
		offset = bounds[1]
	}
	return tokens
}

func qualifiedName(tokens []token, start int) (string, int) {
	var name strings.Builder
	name.WriteString(tokens[start].text)
	i := start + 1
	for i+1 < len(tokens) && tokens[i].text == "::" && isIdentifier(tokens[i+1].text) {
		name.WriteString("::")
		name.WriteString(tokens[i+1].text)
		i += 2
	}
	return name.String(), i
}

func isIdentifier(value string) bool {
	c := value[0]
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

type scope struct {
	parent       int
	declarations map[string]bool
}

func declarationScopes(tokens []token) ([]int, []scope) {
	locations := make([]int, len(tokens))
	scopes := []scope{{parent: -1, declarations: map[string]bool{}}}
	active := 0
	for i, tok := range tokens {
		locations[i] = active
		switch tok.text {
		case "{":
			scopes = append(scopes, scope{parent: active, declarations: map[string]bool{}})
			active = len(scopes) - 1
		case "}":
			if active != 0 {
				active = scopes[active].parent
			}
		default:
			if i == 0 || i+1 == len(tokens) || !isIdentifier(tok.text) || tokens[i+1].text != "(" {
				continue
			}
			switch tokens[i-1].text {
			case "return", "else", "do", "throw":
				continue
			}
			if !isIdentifier(tokens[i-1].text) {
				continue
			}
			depth := 1
			for j := i + 2; j+1 < len(tokens); j++ {
				switch tokens[j].text {
				case "(":
					depth++
				case ")":
					depth--
				}
				if depth == 0 {
					if tokens[j+1].text == "{" {
						scopes[active].declarations[tok.text] = true
					}
					break
				}
			}
		}
	}
	return locations, scopes
}

func declaredLocally(scopes []scope, id int, name string) bool {
	for id >= 0 {
		if scopes[id].declarations[name] {
			return true
		}
		id = scopes[id].parent
	}
	return false
}

// EvaluateConstraint looks for named C++ constructs in the token stream.
func (e *Engine) EvaluateConstraint(code, constraintText string) (RuleResult, bool) {
	names, decided := ExtractBannedNames(constraintText)
	if !decided {
		return RuleResult{}, false
	}
	banned := make(map[string]bool, len(names))
	for _, name := range names {
		banned[strings.TrimPrefix(name, "::")] = true
	}
	if banned["std::sort"] {
		banned["std::ranges::sort"] = true
	}

	tokens := tokenize(maskSource(code, true))
	locations, scopes := declarationScopes(tokens)
	lines := strings.Split(code, "\n")
	imports := map[string]string{}
	aliases := map[string]string{}
	var namespaces []string
	for i := 0; i < len(tokens); {
		current := tokens[i]
		if current.text == "using" && i+1 < len(tokens) {
			if i+2 < len(tokens) && tokens[i+1].text == "namespace" {
				name, next := qualifiedName(tokens, i+2)
				namespaces = append(namespaces, name)
				i = next
				continue
			}
			name, next := qualifiedName(tokens, i+1)
			if prefix, suffix, ok := strings.Cut(name, "::"); ok && next < len(tokens) && tokens[next].text == ";" {
				imports[suffix[strings.LastIndex(suffix, ":")+1:]] = prefix + "::" + suffix
				i = next
				continue
			}
		}
		if current.text == "namespace" && i+3 < len(tokens) && tokens[i+2].text == "=" {
			name, next := qualifiedName(tokens, i+3)
			aliases[tokens[i+1].text] = name
			i = next
			continue
		}
		if !isIdentifier(current.text) {
			i++
			continue
		}
		name, next := qualifiedName(tokens, i)
		member := i > 0 && (tokens[i-1].text == "." || tokens[i-1].text == "->")
		if prefix, suffix, ok := strings.Cut(name, "::"); ok && aliases[prefix] != "" {
			name = aliases[prefix] + "::" + suffix
		}
		found := banned[name]
		if !member && !strings.Contains(name, "::") && !declaredLocally(scopes, locations[i], name) {
			found = found || banned[imports[name]]
			for _, namespace := range namespaces {
				found = found || banned[namespace+"::"+name]
			}
		}
		if found {
			return RuleResult{
				Verdict:  "violation",
				Evidence: []api.EvidenceLine{{Line: current.line, Text: lines[current.line-1]}},
			}, true
		}
		i = next
	}
	return RuleResult{Verdict: "pass"}, true
}
