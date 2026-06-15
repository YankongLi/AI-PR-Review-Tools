package review

import (
	"testing"

	gh "ai-pr-review-assistant/internal/github"

	"github.com/stretchr/testify/require"
)

func TestBuildMockReport(t *testing.T) {
	report, summary := BuildMockReport(gh.PullRequest{
		Ref:          gh.PRRef{Owner: "octocat", Repo: "hello-world", Number: 12},
		Title:        "Add review flow",
		Author:       "alice",
		BaseBranch:   "main",
		HeadBranch:   "feature/review",
		ChangedFiles: 2,
		Additions:    10,
		Deletions:    3,
		Files: []gh.ChangedFile{
			{Filename: "main.go", Status: "modified", Additions: 8, Deletions: 2, Patch: "@@ main"},
			{Filename: "README.md", Status: "added", Additions: 2, Deletions: 1, Patch: "@@ readme"},
		},
	})

	require.Equal(t, "PR #12 octocat/hello-world changes 2 file(s): +10/-3.", summary)
	require.Equal(t, "Add review flow", report.Title)
	require.Equal(t, summary, report.Summary)
	require.Equal(t, "alice", report.Author)
	require.Equal(t, "main", report.BaseBranch)
	require.Equal(t, "feature/review", report.HeadBranch)
	require.Equal(t, 2, report.ChangedFileCount)
	require.Equal(t, 10, report.Additions)
	require.Equal(t, 3, report.Deletions)
	require.Equal(t, []string{"根目录文件"}, report.ImpactScope)
	require.Equal(t, []MockReportFile{
		{Filename: "main.go", Status: "modified", Additions: 8, Deletions: 2, Patch: "@@ main"},
		{Filename: "README.md", Status: "added", Additions: 2, Deletions: 1, Patch: "@@ readme"},
	}, report.Files)
	require.Empty(t, report.Findings)
	require.Empty(t, report.TestSuggestions)
	require.Empty(t, report.ReviewComments)
	require.NotNil(t, report.Findings)
	require.NotNil(t, report.TestSuggestions)
	require.NotNil(t, report.ReviewComments)
}

func TestBuildAIReport(t *testing.T) {
	report, summary := BuildAIReport(gh.PullRequest{
		Ref:          gh.PRRef{Owner: "octocat", Repo: "hello-world", Number: 12},
		Title:        "Add review flow",
		Author:       "alice",
		BaseBranch:   "main",
		HeadBranch:   "feature/review",
		ChangedFiles: 1,
		Additions:    8,
		Deletions:    2,
		Files: []gh.ChangedFile{
			{Filename: "main.go", Status: "modified", Additions: 8, Deletions: 2, Patch: "@@ main"},
		},
	}, AIReviewResult{
		Summary: "AI summary",
		Findings: []AIReviewFinding{
			{
				FilePath:   "main.go",
				LineNumber: 12,
				Severity:   "medium",
				Category:   "logic",
				Title:      "Check branch",
				Detail:     "Potential edge case.",
				Suggestion: "Add guard.",
				Confidence: 0.8,
			},
		},
		TestSuggestions: []string{"Add edge-case test."},
	})

	require.Equal(t, "AI summary", summary)
	require.Equal(t, "AI summary", report.Summary)
	require.Equal(t, []MockReportFinding{
		{
			FilePath:   "main.go",
			LineNumber: 12,
			Severity:   "medium",
			Category:   "logic",
			Title:      "Check branch",
			Detail:     "Potential edge case.",
			Suggestion: "Add guard.",
			Confidence: 0.8,
		},
	}, report.Findings)
	require.Equal(t, []string{"Add edge-case test."}, report.TestSuggestions)
	require.Equal(t, []string{"根目录文件", "中风险问题 1 个"}, report.ImpactScope)
	require.Equal(t, []MockReviewComment{
		{
			FilePath:   "main.go",
			LineNumber: 12,
			Severity:   "medium",
			Title:      "Check branch",
			Body:       "**MEDIUM / logic: Check branch**\n\nPotential edge case.\n\n建议：Add guard.\n\n置信度：80%",
		},
	}, report.ReviewComments)
}

func TestBuildAIReportKeepsEmptyArrays(t *testing.T) {
	report, _ := BuildAIReport(gh.PullRequest{}, AIReviewResult{})

	require.Empty(t, report.Findings)
	require.Empty(t, report.TestSuggestions)
	require.Empty(t, report.ReviewComments)
	require.NotNil(t, report.Findings)
	require.NotNil(t, report.TestSuggestions)
	require.NotNil(t, report.ReviewComments)
}
