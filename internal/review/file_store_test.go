package review

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFileStorePersistsAndReloadsReviews(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "reviews.json")
	store, err := NewFileStore(path)
	require.NoError(t, err)

	created, err := store.Create(context.Background(), &Review{
		PRURL:    "https://github.com/example/repo/pull/12",
		Owner:    "example",
		Repo:     "repo",
		PRNumber: 12,
		Skills:   []ReviewSkill{SkillCodeReview},
		Status:   StatusPending,
	})
	require.NoError(t, err)

	created.Status = StatusCompleted
	created.Summary = "AI review completed."
	created.Report = `{"summary":"AI review completed."}`
	updated, err := store.Update(context.Background(), created)
	require.NoError(t, err)
	require.Equal(t, StatusCompleted, updated.Status)

	reloaded, err := NewFileStore(path)
	require.NoError(t, err)

	got, err := reloaded.Get(context.Background(), created.ID)
	require.NoError(t, err)
	require.Equal(t, created.ID, got.ID)
	require.Equal(t, "https://github.com/example/repo/pull/12", got.PRURL)
	require.Equal(t, StatusCompleted, got.Status)
	require.Equal(t, "AI review completed.", got.Summary)
	require.Equal(t, `{"summary":"AI review completed."}`, got.Report)
	require.Equal(t, []ReviewSkill{SkillCodeReview}, got.Skills)
}

func TestFileStoreLoadsMissingCacheAsEmptyStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "reviews.json")

	store, err := NewFileStore(path)
	require.NoError(t, err)

	got, err := store.List(context.Background())
	require.NoError(t, err)
	require.Empty(t, got)
}
