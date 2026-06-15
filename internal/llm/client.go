package llm

import "context"

type LLMClient interface {
	GenerateReview(ctx context.Context, input GenerateReviewInput) (GenerateReviewOutput, error)
}

type GenerateReviewInput struct {
	Repository        string             `json:"repository"`
	PullRequestNumber int                `json:"pull_request_number"`
	Title             string             `json:"title"`
	Description       string             `json:"description"`
	Author            string             `json:"author"`
	BaseBranch        string             `json:"base_branch"`
	HeadBranch        string             `json:"head_branch"`
	RepositoryReadme  string             `json:"repository_readme,omitempty"`
	Skills            []ReviewSkillInput `json:"skills,omitempty"`
	Files             []ChangedFileInput `json:"files"`
}

type ReviewSkillInput struct {
	ID          string `json:"id"`
	Instruction string `json:"instruction"`
}

type ChangedFileInput struct {
	Path          string `json:"path"`
	Status        string `json:"status"`
	Additions     int    `json:"additions"`
	Deletions     int    `json:"deletions"`
	Patch         string `json:"patch"`
	SourceContext string `json:"source_context,omitempty"`
	TestContext   string `json:"test_context,omitempty"`
}

type GenerateReviewOutput struct {
	Summary         string          `json:"summary"`
	Findings        []FindingOutput `json:"findings"`
	TestSuggestions []string        `json:"test_suggestions"`
}

type FindingOutput struct {
	FilePath   string  `json:"file_path"`
	LineNumber int     `json:"line_number"`
	Severity   string  `json:"severity"`
	Category   string  `json:"category"`
	Title      string  `json:"title"`
	Detail     string  `json:"detail"`
	Suggestion string  `json:"suggestion"`
	Confidence float64 `json:"confidence"`
}
