package review

import (
	"context"
	"errors"
	"fmt"

	gh "ai-pr-review-assistant/internal/github"
	"ai-pr-review-assistant/internal/llm"
)

var ErrMissingLLMClient = errors.New("missing llm client")

type AIReviewEngine struct {
	client llm.LLMClient
}

type AIReviewResult struct {
	Summary         string
	Findings        []AIReviewFinding
	TestSuggestions []string
}

type AIReviewFinding struct {
	FilePath   string
	LineNumber int
	Severity   string
	Category   string
	Title      string
	Detail     string
	Suggestion string
	Confidence float64
}

func NewAIReviewEngine(client llm.LLMClient) *AIReviewEngine {
	return &AIReviewEngine{client: client}
}

func (e *AIReviewEngine) GenerateReview(ctx context.Context, pr gh.PullRequest, skills []ReviewSkill) (AIReviewResult, error) {
	if e.client == nil {
		return AIReviewResult{}, ErrMissingLLMClient
	}

	output, err := e.client.GenerateReview(ctx, buildLLMInput(pr, skills))
	if err != nil {
		return AIReviewResult{}, err
	}

	return NormalizeAIReviewResult(AIReviewResult{
		Summary:         output.Summary,
		Findings:        mapAIReviewFindings(output.Findings),
		TestSuggestions: append([]string(nil), output.TestSuggestions...),
	}), nil
}

func buildLLMInput(pr gh.PullRequest, skills []ReviewSkill) llm.GenerateReviewInput {
	files := make([]llm.ChangedFileInput, 0, len(pr.Files))
	for _, file := range pr.Files {
		files = append(files, llm.ChangedFileInput{
			Path:          file.Filename,
			Status:        file.Status,
			Additions:     file.Additions,
			Deletions:     file.Deletions,
			Patch:         file.Patch,
			SourceContext: BuildChangedFileContext(file),
			TestContext:   BuildRelatedTestFileContext(file),
		})
	}

	return llm.GenerateReviewInput{
		Repository:        fmt.Sprintf("%s/%s", pr.Ref.Owner, pr.Ref.Repo),
		PullRequestNumber: pr.Ref.Number,
		Title:             pr.Title,
		Description:       pr.Body,
		Author:            pr.Author,
		BaseBranch:        pr.BaseBranch,
		HeadBranch:        pr.HeadBranch,
		RepositoryReadme:  pr.Readme,
		Skills:            mapReviewSkills(skills),
		Files:             files,
	}
}

func mapReviewSkills(skills []ReviewSkill) []llm.ReviewSkillInput {
	normalized, err := NormalizeReviewSkills(reviewSkillsToStrings(skills))
	if err != nil {
		normalized = DefaultReviewSkills()
	}

	result := make([]llm.ReviewSkillInput, 0, len(normalized))
	for _, skill := range normalized {
		definition, ok := ReviewSkillDefinitionByID(skill)
		if !ok {
			continue
		}
		result = append(result, llm.ReviewSkillInput{
			ID:          string(definition.ID),
			Instruction: definition.Instruction,
		})
	}
	return result
}

func reviewSkillsToStrings(skills []ReviewSkill) []string {
	result := make([]string, 0, len(skills))
	for _, skill := range skills {
		result = append(result, string(skill))
	}
	return result
}

func mapAIReviewFindings(findings []llm.FindingOutput) []AIReviewFinding {
	result := make([]AIReviewFinding, 0, len(findings))
	for _, finding := range findings {
		result = append(result, AIReviewFinding{
			FilePath:   finding.FilePath,
			LineNumber: finding.LineNumber,
			Severity:   finding.Severity,
			Category:   finding.Category,
			Title:      finding.Title,
			Detail:     finding.Detail,
			Suggestion: finding.Suggestion,
			Confidence: finding.Confidence,
		})
	}
	return result
}
