package llm

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLLMClientContract(t *testing.T) {
	client := fakeClient{
		output: GenerateReviewOutput{
			Summary: "summary",
			Findings: []FindingOutput{
				{
					FilePath:   "main.go",
					LineNumber: 12,
					Severity:   "medium",
					Title:      "Potential issue",
					Confidence: 0.8,
				},
			},
			TestSuggestions: []string{"Add a regression test."},
		},
	}

	output, err := client.GenerateReview(context.Background(), GenerateReviewInput{
		Repository:        "octocat/hello-world",
		PullRequestNumber: 12,
		Title:             "Add review flow",
		Files: []ChangedFileInput{
			{Path: "main.go", Status: "modified", Additions: 8, Deletions: 2},
		},
	})

	require.NoError(t, err)
	require.Equal(t, "summary", output.Summary)
	require.Len(t, output.Findings, 1)
	require.Equal(t, "Add a regression test.", output.TestSuggestions[0])
}

type fakeClient struct {
	output GenerateReviewOutput
}

func (c fakeClient) GenerateReview(context.Context, GenerateReviewInput) (GenerateReviewOutput, error) {
	return c.output, nil
}

var _ LLMClient = fakeClient{}
