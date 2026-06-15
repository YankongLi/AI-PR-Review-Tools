package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	gh "ai-pr-review-assistant/internal/github"
	"ai-pr-review-assistant/internal/review"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestHealth(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := NewRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"status":"ok"}`, recorder.Body.String())
}

func TestGetReviewSkills(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := NewRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/review-skills", nil)

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Contains(t, recorder.Body.String(), "code-review")
	require.Contains(t, recorder.Body.String(), "security-review")
	require.NotContains(t, recorder.Body.String(), "Instruction")
}

func TestCreateReview(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := review.NewMemoryStore()
	fetcher := &fakePullRequestFetcher{
		pr: gh.PullRequest{
			Ref:          gh.PRRef{Owner: "example", Repo: "repo", Number: 12},
			Title:        "Add sync review flow",
			Author:       "alice",
			BaseBranch:   "main",
			HeadBranch:   "feature/review",
			ChangedFiles: 1,
			Additions:    8,
			Deletions:    2,
			Files: []gh.ChangedFile{
				{Filename: "main.go", Status: "modified", Additions: 8, Deletions: 2, Patch: "@@ main"},
			},
		},
	}
	reviewer := &fakeAIReviewer{
		result: review.AIReviewResult{
			Summary: "AI says this PR updates the sync review flow.",
			Findings: []review.AIReviewFinding{
				{
					FilePath:   "main.go",
					LineNumber: 24,
					Severity:   "medium",
					Category:   "logic",
					Title:      "Check status transition",
					Detail:     "The flow should preserve failed states.",
					Suggestion: "Add a regression test for failed fetches.",
					Confidence: 0.84,
				},
			},
			TestSuggestions: []string{"Add an API test for AI failures."},
		},
	}
	router := NewRouterWithDependencies(store, fetcher, reviewer)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/reviews", bytes.NewBufferString(`{
		"pr_url": "https://github.com/example/repo/pull/12",
		"skills": ["code-review", "security-review"]
	}`))
	request.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusAccepted, recorder.Code)

	var got review.Review
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &got))
	require.NotEmpty(t, got.ID)
	require.Equal(t, "https://github.com/example/repo/pull/12", got.PRURL)
	require.Equal(t, "example", got.Owner)
	require.Equal(t, "repo", got.Repo)
	require.Equal(t, 12, got.PRNumber)
	require.Equal(t, []review.ReviewSkill{review.SkillCodeReview, review.SkillSecurityReview}, got.Skills)
	require.Equal(t, review.StatusPending, got.Status)

	got = waitForReviewStatus(t, store, got.ID, review.StatusCompleted)
	require.Equal(t, review.StatusCompleted, got.Status)
	require.Equal(t, "AI says this PR updates the sync review flow.", got.Summary)
	require.JSONEq(t, `{
		"title": "Add sync review flow",
		"summary": "AI says this PR updates the sync review flow.",
		"author": "alice",
		"base_branch": "main",
		"head_branch": "feature/review",
		"changed_file_count": 1,
		"additions": 8,
		"deletions": 2,
		"impact_scope": ["根目录文件", "中风险问题 1 个"],
		"files": [
			{
				"filename": "main.go",
				"status": "modified",
				"additions": 8,
				"deletions": 2,
				"patch": "@@ main"
			}
		],
		"findings": [
			{
				"file_path": "main.go",
				"line_number": 24,
				"severity": "medium",
				"category": "logic",
				"title": "Check status transition",
				"detail": "The flow should preserve failed states.",
				"suggestion": "Add a regression test for failed fetches.",
				"confidence": 0.84
			}
		],
		"test_suggestions": ["Add an API test for AI failures."],
		"review_comments": [
			{
				"file_path": "main.go",
				"line_number": 24,
				"severity": "medium",
				"title": "Check status transition",
				"body": "**MEDIUM / logic: Check status transition**\n\nThe flow should preserve failed states.\n\n建议：Add a regression test for failed fetches.\n\n置信度：84%"
			}
		]
	}`, got.Report)
	require.Equal(t, []gh.PRRef{{Owner: "example", Repo: "repo", Number: 12}}, fetcher.refs())
	require.Equal(t, []string{""}, fetcher.tokens())
	require.Len(t, reviewer.prs(), 1)
	require.Equal(t, "Add sync review flow", reviewer.prs()[0].Title)
	require.Equal(t, [][]review.ReviewSkill{{review.SkillCodeReview, review.SkillSecurityReview}}, reviewer.skills())
}

func TestCreateReviewPassesGitHubTokenToFetcher(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := review.NewMemoryStore()
	fetcher := &fakePullRequestFetcher{
		pr: gh.PullRequest{
			Ref:   gh.PRRef{Owner: "example", Repo: "private-repo", Number: 12},
			Title: "Private PR",
		},
	}
	router := NewRouterWithDependencies(store, fetcher, &fakeAIReviewer{})
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/reviews", bytes.NewBufferString(`{
		"pr_url": "https://github.com/example/private-repo/pull/12",
		"github_token": "  frontend-token  "
	}`))
	request.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusAccepted, recorder.Code)

	var created review.Review
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &created))
	got := waitForReviewStatus(t, store, created.ID, review.StatusCompleted)
	require.Equal(t, review.StatusCompleted, got.Status)
	require.NotContains(t, recorder.Body.String(), "frontend-token")
	require.Equal(t, []string{"frontend-token"}, fetcher.tokens())
}

func TestCreateReviewRequiresPRURL(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := NewRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/reviews", bytes.NewBufferString(`{"pr_url": ""}`))
	request.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestCreateReviewRequiresValidGitHubPRURL(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := NewRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/reviews", bytes.NewBufferString(`{
		"pr_url": "https://gitlab.com/example/repo/-/merge_requests/12"
	}`))
	request.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestCreateReviewRejectsUnsupportedSkill(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := NewRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/reviews", bytes.NewBufferString(`{
		"pr_url": "https://github.com/example/repo/pull/12",
		"skills": ["unknown-skill"]
	}`))
	request.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
	require.Contains(t, recorder.Body.String(), "unsupported review skill")
}

func TestCreateReviewStoresFailedStatusWhenFetchFails(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := review.NewMemoryStore()
	router := NewRouterWithDependencies(
		store,
		&fakePullRequestFetcher{err: errors.New("github unavailable")},
		&fakeAIReviewer{},
	)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/reviews", bytes.NewBufferString(`{
		"pr_url": "https://github.com/example/repo/pull/12"
	}`))
	request.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusAccepted, recorder.Code)

	var created review.Review
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &created))
	require.NotEmpty(t, created.ID)

	got := waitForReviewStatus(t, store, created.ID, review.StatusFailed)
	require.Equal(t, review.StatusFailed, got.Status)
	require.Equal(t, "github unavailable", got.Summary)
}

func TestCreateReviewStoresReadableStatusWhenFetchTimesOut(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := review.NewMemoryStore()
	router := NewRouterWithDependencies(
		store,
		&fakePullRequestFetcher{err: context.DeadlineExceeded},
		&fakeAIReviewer{},
	)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/reviews", bytes.NewBufferString(`{
		"pr_url": "https://github.com/example/repo/pull/12"
	}`))
	request.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusAccepted, recorder.Code)

	var created review.Review
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &created))
	require.NotEmpty(t, created.ID)

	got := waitForReviewStatus(t, store, created.ID, review.StatusFailed)
	require.Equal(t, review.StatusFailed, got.Status)
	require.Contains(t, got.Summary, "外部服务请求超时")
}

func TestCreateReviewStoresFailedStatusWhenAIReviewFails(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := review.NewMemoryStore()
	router := NewRouterWithDependencies(
		store,
		&fakePullRequestFetcher{
			pr: gh.PullRequest{
				Ref:   gh.PRRef{Owner: "example", Repo: "repo", Number: 12},
				Title: "Add sync review flow",
			},
		},
		&fakeAIReviewer{err: errors.New("llm unavailable")},
	)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/reviews", bytes.NewBufferString(`{
		"pr_url": "https://github.com/example/repo/pull/12"
	}`))
	request.Header.Set("Content-Type", "application/json")

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusAccepted, recorder.Code)

	var created review.Review
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &created))
	require.NotEmpty(t, created.ID)

	got := waitForReviewStatus(t, store, created.ID, review.StatusFailed)
	require.Equal(t, review.StatusFailed, got.Status)
	require.Equal(t, "llm unavailable", got.Summary)
}

func TestGetReview(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := review.NewMemoryStore()
	created, err := store.Create(t.Context(), &review.Review{
		PRURL: "https://github.com/example/repo/pull/12",
	})
	require.NoError(t, err)

	router := NewRouterWithStore(store)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/reviews/"+created.ID, nil)

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var got review.Review
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &got))
	require.Equal(t, created.ID, got.ID)
	require.Equal(t, created.PRURL, got.PRURL)
}

func TestListReviews(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := review.NewMemoryStore()
	created, err := store.Create(t.Context(), &review.Review{
		PRURL:    "https://github.com/example/repo/pull/12",
		Owner:    "example",
		Repo:     "repo",
		PRNumber: 12,
		Status:   review.StatusCompleted,
	})
	require.NoError(t, err)

	router := NewRouterWithStore(store)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/reviews", nil)

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var got []review.Review
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &got))
	require.Len(t, got, 1)
	require.Equal(t, created.ID, got[0].ID)
	require.Equal(t, review.StatusCompleted, got[0].Status)
}

func TestGetReviewStatus(t *testing.T) {
	gin.SetMode(gin.TestMode)

	store := review.NewMemoryStore()
	created, err := store.Create(t.Context(), &review.Review{
		PRURL: "https://github.com/example/repo/pull/12",
	})
	require.NoError(t, err)

	router := NewRouterWithStore(store)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/reviews/"+created.ID+"/status", nil)

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.JSONEq(t, `{"id":"`+created.ID+`","status":"pending"}`, recorder.Body.String())
}

func TestGetMissingReview(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := NewRouter()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/reviews/missing", nil)

	router.ServeHTTP(recorder, request)

	require.Equal(t, http.StatusNotFound, recorder.Code)
}

type fakePullRequestFetcher struct {
	mu         sync.Mutex
	pr         gh.PullRequest
	err        error
	seen       []gh.PRRef
	seenTokens []string
}

func (f *fakePullRequestFetcher) FetchPullRequest(_ context.Context, ref gh.PRRef, tokenOverride string) (gh.PullRequest, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.seen = append(f.seen, ref)
	f.seenTokens = append(f.seenTokens, tokenOverride)
	if f.err != nil {
		return gh.PullRequest{}, f.err
	}
	if f.pr.Ref == (gh.PRRef{}) {
		f.pr.Ref = ref
	}
	return f.pr, nil
}

func (f *fakePullRequestFetcher) refs() []gh.PRRef {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]gh.PRRef(nil), f.seen...)
}

func (f *fakePullRequestFetcher) tokens() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.seenTokens...)
}

type fakeAIReviewer struct {
	mu         sync.Mutex
	result     review.AIReviewResult
	err        error
	seen       []gh.PullRequest
	seenSkills [][]review.ReviewSkill
}

func (r *fakeAIReviewer) GenerateReview(_ context.Context, pr gh.PullRequest, skills []review.ReviewSkill) (review.AIReviewResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.seen = append(r.seen, pr)
	r.seenSkills = append(r.seenSkills, append([]review.ReviewSkill(nil), skills...))
	if r.err != nil {
		return review.AIReviewResult{}, r.err
	}
	return r.result, nil
}

func (r *fakeAIReviewer) prs() []gh.PullRequest {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]gh.PullRequest(nil), r.seen...)
}

func (r *fakeAIReviewer) skills() [][]review.ReviewSkill {
	r.mu.Lock()
	defer r.mu.Unlock()

	result := make([][]review.ReviewSkill, len(r.seenSkills))
	for i := range r.seenSkills {
		result[i] = append([]review.ReviewSkill(nil), r.seenSkills[i]...)
	}
	return result
}

func waitForReviewStatus(t *testing.T, store review.Store, id string, status review.ReviewStatus) review.Review {
	t.Helper()

	var got *review.Review
	require.Eventually(t, func() bool {
		var err error
		got, err = store.Get(t.Context(), id)
		return err == nil && got.Status == status
	}, 2*time.Second, 10*time.Millisecond)

	return *got
}
