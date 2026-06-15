package review

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeAIReviewResult(t *testing.T) {
	result := NormalizeAIReviewResult(AIReviewResult{
		Summary: "  summary  ",
		Findings: []AIReviewFinding{
			{
				FilePath:   " internal/api/router.go ",
				LineNumber: -8,
				Severity:   "critical",
				Category:   "error_handling",
				Title:      "  ",
				Detail:     "panic can happen on nil input",
				Suggestion: " add a guard ",
				Confidence: 1.7,
			},
			{
				FilePath:   "internal/api/router.go",
				LineNumber: 0,
				Severity:   "critical",
				Category:   "error_handling",
				Title:      "",
				Detail:     "panic can happen on nil input",
				Suggestion: "add a guard",
				Confidence: 1,
			},
			{
				FilePath: "",
				Title:    "missing file path",
			},
		},
		TestSuggestions: []string{
			" add a regression test ",
			"",
			"Add a regression test",
		},
	})

	require.Equal(t, "summary", result.Summary)
	require.Equal(t, []string{"add a regression test"}, result.TestSuggestions)
	require.Len(t, result.Findings, 1)

	got := result.Findings[0]
	require.Equal(t, "internal/api/router.go", got.FilePath)
	require.Equal(t, 0, got.LineNumber)
	require.Equal(t, "high", got.Severity)
	require.Equal(t, "logic", got.Category)
	require.Equal(t, defaultFindingTitle, got.Title)
	require.Equal(t, "panic can happen on nil input", got.Detail)
	require.Equal(t, "add a guard", got.Suggestion)
	require.Equal(t, 1.0, got.Confidence)
}

func TestNormalizeAIReviewResultInfersCategoryAndSeverity(t *testing.T) {
	result := NormalizeAIReviewResult(AIReviewResult{
		Findings: []AIReviewFinding{
			{
				FilePath:   "auth.go",
				Category:   "",
				Severity:   "",
				Title:      "token can leak through logs",
				Detail:     "",
				Confidence: 0,
			},
		},
	})

	require.Len(t, result.Findings, 1)
	require.Equal(t, "security", result.Findings[0].Category)
	require.Equal(t, "medium", result.Findings[0].Severity)
	require.Equal(t, defaultFindingConfidence, result.Findings[0].Confidence)
	require.Equal(t, defaultFindingDetail, result.Findings[0].Detail)
}
