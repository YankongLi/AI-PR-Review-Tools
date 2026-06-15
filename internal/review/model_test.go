package review

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeReviewSkillsUsesDefaults(t *testing.T) {
	got, err := NormalizeReviewSkills(nil)

	require.NoError(t, err)
	require.Equal(t, []ReviewSkill{
		SkillCodeReview,
		SkillSecurityReview,
		SkillTestSuggestion,
	}, got)
}

func TestNormalizeReviewSkillsTrimsLowercasesAndDeduplicates(t *testing.T) {
	got, err := NormalizeReviewSkills([]string{
		" Security-Review ",
		"security-review",
		"performance-review",
	})

	require.NoError(t, err)
	require.Equal(t, []ReviewSkill{
		SkillSecurityReview,
		SkillPerformanceReview,
	}, got)
}

func TestNormalizeReviewSkillsRejectsUnsupportedSkill(t *testing.T) {
	_, err := NormalizeReviewSkills([]string{"unknown"})

	require.ErrorContains(t, err, "unsupported review skill")
}
