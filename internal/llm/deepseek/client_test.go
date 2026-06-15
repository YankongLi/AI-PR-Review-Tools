package deepseek

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ai-pr-review-assistant/internal/llm"

	"github.com/stretchr/testify/require"
)

func TestClientGenerateReview(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/chat/completions", r.URL.Path)
		require.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))

		var request chatCompletionRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		require.Equal(t, "deepseek-test", request.Model)
		require.Equal(t, "json_object", request.ResponseFormat.Type)
		require.Len(t, request.Messages, 2)
		require.Contains(t, request.Messages[1].Content, "Title: Add AI review")
		require.Contains(t, request.Messages[1].Content, "Enabled review skills:")
		require.Contains(t, request.Messages[1].Content, "- security-review:")
		require.Contains(t, request.Messages[1].Content, "Repository README:\n# Hello World")
		require.Contains(t, request.Messages[1].Content, "Patch:\n@@ -1 +1 @@")
		require.Contains(t, request.Messages[1].Content, "Source context:")
		require.Contains(t, request.Messages[1].Content, "1 | package main")
		require.Contains(t, request.Messages[1].Content, "Related test context:")
		require.Contains(t, request.Messages[1].Content, "1 | package main_test")

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{
			"choices": [
				{
					"message": {
						"role": "assistant",
						"content": "{\"summary\":\"Adds AI review\",\"findings\":[{\"file_path\":\"main.go\",\"line_number\":12,\"severity\":\"medium\",\"category\":\"logic\",\"title\":\"Check error handling\",\"detail\":\"Missing branch\",\"suggestion\":\"Add explicit branch\",\"confidence\":0.8}],\"test_suggestions\":[\"Add failure test\"]}"
					}
				}
			]
		}`))
	}))
	defer server.Close()

	client := NewClient(Config{
		APIKey:     "test-key",
		BaseURL:    server.URL,
		Model:      "deepseek-test",
		HTTPClient: server.Client(),
	})

	output, err := client.GenerateReview(context.Background(), llm.GenerateReviewInput{
		Repository:        "octocat/hello-world",
		PullRequestNumber: 12,
		Title:             "Add AI review",
		Description:       "Review PR with AI.",
		Author:            "alice",
		BaseBranch:        "main",
		HeadBranch:        "feature/ai",
		RepositoryReadme:  "# Hello World\n",
		Skills: []llm.ReviewSkillInput{
			{
				ID:          "security-review",
				Instruction: "Focus on security regressions.",
			},
			{
				ID:          "test-suggestion",
				Instruction: "Focus on missing tests.",
			},
		},
		Files: []llm.ChangedFileInput{
			{
				Path:          "main.go",
				Status:        "modified",
				Additions:     1,
				Patch:         "@@ -1 +1 @@",
				SourceContext: "    1 | package main",
				TestContext:   "    1 | package main_test",
			},
		},
	})

	require.NoError(t, err)
	require.Equal(t, "Adds AI review", output.Summary)
	require.Len(t, output.Findings, 1)
	require.Equal(t, "Check error handling", output.Findings[0].Title)
	require.Equal(t, []string{"Add failure test"}, output.TestSuggestions)
}

func TestClientRequiresAPIKey(t *testing.T) {
	client := NewClient(Config{})

	_, err := client.GenerateReview(context.Background(), llm.GenerateReviewInput{})

	require.ErrorIs(t, err, ErrMissingAPIKey)
}

func TestClientReturnsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
	}))
	defer server.Close()

	client := NewClient(Config{
		APIKey:     "bad-key",
		BaseURL:    server.URL,
		HTTPClient: server.Client(),
	})

	_, err := client.GenerateReview(context.Background(), llm.GenerateReviewInput{})

	require.ErrorContains(t, err, "deepseek api returned status 401")
	require.ErrorContains(t, err, "bad key")
}

func TestDecodeReviewOutputStripsMarkdownFence(t *testing.T) {
	output, err := decodeReviewOutput("```json\n{\"summary\":\"ok\",\"findings\":[],\"test_suggestions\":[]}\n```")

	require.NoError(t, err)
	require.Equal(t, "ok", output.Summary)
	require.Empty(t, output.Findings)
	require.Empty(t, output.TestSuggestions)
}
