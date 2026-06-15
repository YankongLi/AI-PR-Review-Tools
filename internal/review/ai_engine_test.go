package review

import (
	"context"
	"errors"
	"testing"

	gh "ai-pr-review-assistant/internal/github"
	"ai-pr-review-assistant/internal/llm"

	"github.com/stretchr/testify/require"
)

func TestAIReviewEngineGenerateReview(t *testing.T) {
	client := &capturingLLMClient{
		output: llm.GenerateReviewOutput{
			Summary: "The PR updates the review flow.",
			Findings: []llm.FindingOutput{
				{
					FilePath:   "internal/api/router.go",
					LineNumber: 42,
					Severity:   "medium",
					Category:   "error-handling",
					Title:      "Missing error context",
					Detail:     "The error response hides the upstream failure.",
					Suggestion: "Preserve a safe upstream error category.",
					Confidence: 0.82,
				},
			},
			TestSuggestions: []string{
				"Add a test for GitHub fetch failures.",
			},
		},
	}
	engine := NewAIReviewEngine(client)

	result, err := engine.GenerateReview(context.Background(), gh.PullRequest{
		Ref:        gh.PRRef{Owner: "octocat", Repo: "hello-world", Number: 12},
		Title:      "Add AI review",
		Body:       "Generate review suggestions from PR diff.",
		Author:     "alice",
		BaseBranch: "main",
		HeadBranch: "feature/ai-review",
		Readme:     "# Hello World\n",
		Files: []gh.ChangedFile{
			{
				Filename:  "internal/api/router.go",
				Status:    "modified",
				Additions: 18,
				Deletions: 4,
				Patch: `@@ -1 +1 @@
-package old
+package api`,
				Content:      "package api\n",
				TestFilePath: "internal/api/router_test.go",
				TestContent:  "package api_test\n",
			},
		},
	}, []ReviewSkill{SkillSecurityReview, SkillTestSuggestion})

	require.NoError(t, err)
	require.Equal(t, "The PR updates the review flow.", result.Summary)
	require.Len(t, result.Findings, 1)
	require.Equal(t, "Missing error context", result.Findings[0].Title)
	require.Equal(t, []string{"Add a test for GitHub fetch failures."}, result.TestSuggestions)

	require.Equal(t, "octocat/hello-world", client.input.Repository)
	require.Equal(t, 12, client.input.PullRequestNumber)
	require.Equal(t, "Add AI review", client.input.Title)
	require.Equal(t, "Generate review suggestions from PR diff.", client.input.Description)
	require.Equal(t, "alice", client.input.Author)
	require.Equal(t, "main", client.input.BaseBranch)
	require.Equal(t, "feature/ai-review", client.input.HeadBranch)
	require.Equal(t, "# Hello World\n", client.input.RepositoryReadme)
	require.Equal(t, []llm.ReviewSkillInput{
		{
			ID:          "security-review",
			Instruction: "Focus on authentication, authorization, injection, secret exposure, unsafe data handling, and security regressions.",
		},
		{
			ID:          "test-suggestion",
			Instruction: "Focus on missing regression, integration, boundary, and failure-path tests.",
		},
	}, client.input.Skills)
	require.Equal(t, []llm.ChangedFileInput{
		{
			Path:      "internal/api/router.go",
			Status:    "modified",
			Additions: 18,
			Deletions: 4,
			Patch: `@@ -1 +1 @@
-package old
+package api`,
			SourceContext: "Current file context around changed lines:\n--- internal/api/router.go:1-1 ---\n    1 | package api",
			TestContext:   "Related test file context:\n--- internal/api/router_test.go:1-1 ---\n    1 | package api_test",
		},
	}, client.input.Files)
}

func TestAIReviewEngineReturnsLLMError(t *testing.T) {
	engine := NewAIReviewEngine(&capturingLLMClient{
		err: errors.New("llm unavailable"),
	})

	_, err := engine.GenerateReview(context.Background(), gh.PullRequest{}, []ReviewSkill{SkillCodeReview})

	require.ErrorContains(t, err, "llm unavailable")
}

func TestAIReviewEngineRequiresClient(t *testing.T) {
	engine := NewAIReviewEngine(nil)

	_, err := engine.GenerateReview(context.Background(), gh.PullRequest{}, []ReviewSkill{SkillCodeReview})

	require.ErrorIs(t, err, ErrMissingLLMClient)
}

type capturingLLMClient struct {
	input  llm.GenerateReviewInput
	output llm.GenerateReviewOutput
	err    error
}

func (c *capturingLLMClient) GenerateReview(_ context.Context, input llm.GenerateReviewInput) (llm.GenerateReviewOutput, error) {
	c.input = input
	if c.err != nil {
		return llm.GenerateReviewOutput{}, c.err
	}
	return c.output, nil
}
