package review

import (
	"fmt"
	"strings"
	"time"
)

type ReviewStatus string

const (
	StatusPending    ReviewStatus = "pending"
	StatusFetching   ReviewStatus = "fetching"
	StatusAnalyzing  ReviewStatus = "analyzing"
	StatusGenerating ReviewStatus = "generating"
	StatusCompleted  ReviewStatus = "completed"
	StatusFailed     ReviewStatus = "failed"
)

type FindingSeverity string

const (
	SeverityHigh   FindingSeverity = "high"
	SeverityMedium FindingSeverity = "medium"
	SeverityLow    FindingSeverity = "low"
)

type ReviewSkill string

const (
	SkillCodeReview        ReviewSkill = "code-review"
	SkillSecurityReview    ReviewSkill = "security-review"
	SkillTestSuggestion    ReviewSkill = "test-suggestion"
	SkillPerformanceReview ReviewSkill = "performance-review"
)

type Review struct {
	ID        string        `json:"id"`
	PRURL     string        `json:"pr_url"`
	Owner     string        `json:"owner,omitempty"`
	Repo      string        `json:"repo,omitempty"`
	PRNumber  int           `json:"pr_number,omitempty"`
	Skills    []ReviewSkill `json:"skills,omitempty"`
	Status    ReviewStatus  `json:"status"`
	Summary   string        `json:"summary,omitempty"`
	Report    string        `json:"report,omitempty"`
	Findings  []Finding     `json:"findings"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
}

type Finding struct {
	ID         string          `json:"id"`
	ReviewID   string          `json:"review_id"`
	FilePath   string          `json:"file_path"`
	LineNumber int             `json:"line_number,omitempty"`
	Severity   FindingSeverity `json:"severity"`
	Category   string          `json:"category,omitempty"`
	Title      string          `json:"title"`
	Detail     string          `json:"detail"`
	Suggestion string          `json:"suggestion,omitempty"`
	Confidence float64         `json:"confidence,omitempty"`
}

func DefaultReviewSkills() []ReviewSkill {
	definitions := ReviewSkillDefinitions()
	result := make([]ReviewSkill, 0, len(definitions))
	for _, definition := range definitions {
		if definition.Default {
			result = append(result, definition.ID)
		}
	}
	if len(result) == 0 {
		return []ReviewSkill{SkillCodeReview}
	}
	return result
}

func NormalizeReviewSkills(values []string) ([]ReviewSkill, error) {
	if len(values) == 0 {
		return DefaultReviewSkills(), nil
	}

	seen := make(map[ReviewSkill]struct{}, len(values))
	skills := make([]ReviewSkill, 0, len(values))
	for _, value := range values {
		skill := ReviewSkill(strings.ToLower(strings.TrimSpace(value)))
		if skill == "" {
			continue
		}
		if !IsSupportedReviewSkill(skill) {
			return nil, fmt.Errorf("unsupported review skill: %s", value)
		}
		if _, ok := seen[skill]; ok {
			continue
		}
		seen[skill] = struct{}{}
		skills = append(skills, skill)
	}
	if len(skills) == 0 {
		return DefaultReviewSkills(), nil
	}
	return skills, nil
}

func IsSupportedReviewSkill(skill ReviewSkill) bool {
	_, ok := ReviewSkillDefinitionByID(skill)
	return ok
}
