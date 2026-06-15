package review

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMemoryStoreCreateAndGetReview(t *testing.T) {
	store := NewMemoryStore()

	created, err := store.Create(context.Background(), &Review{
		PRURL:  "https://github.com/example/repo/pull/12",
		Skills: []ReviewSkill{SkillCodeReview},
	})
	require.NoError(t, err)
	require.NotEmpty(t, created.ID)
	require.Equal(t, StatusPending, created.Status)
	require.Empty(t, created.Findings)
	require.NotNil(t, created.Findings)
	require.False(t, created.CreatedAt.IsZero())
	require.False(t, created.UpdatedAt.IsZero())

	got, err := store.Get(context.Background(), created.ID)
	require.NoError(t, err)
	require.Equal(t, created.ID, got.ID)
	require.Equal(t, created.PRURL, got.PRURL)
}

func TestMemoryStoreGetMissingReview(t *testing.T) {
	store := NewMemoryStore()

	_, err := store.Get(context.Background(), "missing")

	require.ErrorIs(t, err, ErrReviewNotFound)
}

func TestMemoryStoreListReviewsNewestFirst(t *testing.T) {
	store := NewMemoryStore()

	first, err := store.Create(context.Background(), &Review{
		PRURL: "https://github.com/example/repo/pull/1",
	})
	require.NoError(t, err)
	time.Sleep(time.Millisecond)
	second, err := store.Create(context.Background(), &Review{
		PRURL: "https://github.com/example/repo/pull/2",
	})
	require.NoError(t, err)

	got, err := store.List(context.Background())

	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Equal(t, second.ID, got[0].ID)
	require.Equal(t, first.ID, got[1].ID)
}

func TestMemoryStoreReturnsCopies(t *testing.T) {
	store := NewMemoryStore()

	created, err := store.Create(context.Background(), &Review{
		PRURL:  "https://github.com/example/repo/pull/12",
		Skills: []ReviewSkill{SkillCodeReview},
	})
	require.NoError(t, err)

	created.Status = StatusCompleted
	created.Skills[0] = SkillSecurityReview

	got, err := store.Get(context.Background(), created.ID)
	require.NoError(t, err)
	require.Equal(t, StatusPending, got.Status)
	require.Equal(t, []ReviewSkill{SkillCodeReview}, got.Skills)
}
