package review

import (
	"strconv"
	"strings"
)

const (
	defaultFindingTitle      = "Review finding"
	defaultFindingDetail     = "AI did not provide additional detail."
	defaultFindingConfidence = 0.5
)

func NormalizeAIReviewResult(result AIReviewResult) AIReviewResult {
	normalized := AIReviewResult{
		Summary:         strings.TrimSpace(result.Summary),
		Findings:        make([]AIReviewFinding, 0, len(result.Findings)),
		TestSuggestions: normalizeTestSuggestions(result.TestSuggestions),
	}

	seen := make(map[string]struct{}, len(result.Findings))
	for _, finding := range result.Findings {
		next, ok := normalizeAIReviewFinding(finding)
		if !ok {
			continue
		}

		key := findingKey(next)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		normalized.Findings = append(normalized.Findings, next)
	}

	return normalized
}

func normalizeAIReviewFinding(finding AIReviewFinding) (AIReviewFinding, bool) {
	next := AIReviewFinding{
		FilePath:   strings.TrimSpace(finding.FilePath),
		LineNumber: finding.LineNumber,
		Title:      strings.TrimSpace(finding.Title),
		Detail:     strings.TrimSpace(finding.Detail),
		Suggestion: strings.TrimSpace(finding.Suggestion),
		Confidence: normalizeConfidence(finding.Confidence),
	}
	if next.FilePath == "" {
		return AIReviewFinding{}, false
	}
	if next.LineNumber < 0 {
		next.LineNumber = 0
	}
	if next.Title == "" {
		next.Title = defaultFindingTitle
	}
	if next.Detail == "" {
		next.Detail = defaultFindingDetail
	}

	next.Category = normalizeCategory(finding.Category, next.Title, next.Detail, next.Suggestion)
	next.Severity = normalizeSeverity(finding.Severity, next.Category, next.Confidence, next.Title, next.Detail)

	return next, true
}

func normalizeConfidence(confidence float64) float64 {
	if confidence <= 0 {
		return defaultFindingConfidence
	}
	if confidence > 1 {
		return 1
	}
	return confidence
}

func normalizeCategory(category string, values ...string) string {
	normalized := strings.ToLower(strings.TrimSpace(category))
	normalized = strings.ReplaceAll(normalized, "_", "-")

	switch normalized {
	case "logic", "security", "performance", "maintainability", "test":
		return normalized
	case "bug", "correctness", "error-handling", "error-handling-risk":
		return "logic"
	case "testing", "tests":
		return "test"
	}

	text := strings.ToLower(strings.Join(values, " "))
	switch {
	case containsAny(text, "auth", "permission", "secret", "token", "injection", "xss", "csrf"):
		return "security"
	case containsAny(text, "slow", "memory", "allocation", "latency", "throughput", "performance"):
		return "performance"
	case containsAny(text, "test", "coverage", "regression"):
		return "test"
	case containsAny(text, "panic", "nil", "wrong", "incorrect", "edge case"):
		return "logic"
	default:
		return "maintainability"
	}
}

func normalizeSeverity(severity string, category string, confidence float64, values ...string) string {
	normalized := strings.ToLower(strings.TrimSpace(severity))
	switch normalized {
	case "high", "medium", "low":
		return normalized
	}

	text := strings.ToLower(strings.Join(values, " "))
	if containsAny(text, "data loss", "privilege escalation", "secret leak", "sql injection", "panic", "deadlock") {
		return "high"
	}
	if category == "security" {
		if confidence >= 0.65 {
			return "high"
		}
		return "medium"
	}
	if category == "logic" && confidence >= 0.8 {
		return "medium"
	}
	if category == "performance" && confidence >= 0.75 {
		return "medium"
	}
	if confidence >= 0.9 {
		return "medium"
	}
	return "low"
}

func normalizeTestSuggestions(suggestions []string) []string {
	seen := make(map[string]struct{}, len(suggestions))
	result := make([]string, 0, len(suggestions))
	for _, suggestion := range suggestions {
		next := strings.TrimSpace(suggestion)
		if next == "" {
			continue
		}
		key := strings.ToLower(next)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, next)
	}
	return result
}

func findingKey(finding AIReviewFinding) string {
	return strings.Join([]string{
		strings.ToLower(finding.FilePath),
		strconv.Itoa(finding.LineNumber),
		strings.ToLower(finding.Category),
		strings.ToLower(finding.Title),
	}, "\x00")
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}
