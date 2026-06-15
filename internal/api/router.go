package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	gh "ai-pr-review-assistant/internal/github"
	"ai-pr-review-assistant/internal/llm/deepseek"
	"ai-pr-review-assistant/internal/review"

	"github.com/gin-gonic/gin"
)

func NewRouter() *gin.Engine {
	return NewRouterWithDependencies(
		review.NewMemoryStore(),
		gh.NewHTTPPullRequestFetcherFromEnv(),
		review.NewAIReviewEngine(deepseek.NewClientFromEnv()),
	)
}

func NewRouterWithStore(store review.Store) *gin.Engine {
	return NewRouterWithDependencies(
		store,
		gh.NewHTTPPullRequestFetcherFromEnv(),
		review.NewAIReviewEngine(deepseek.NewClientFromEnv()),
	)
}

func NewRouterWithDependencies(store review.Store, fetcher gh.PullRequestFetcher, reviewer aiReviewer) *gin.Engine {
	handler := reviewHandler{store: store, fetcher: fetcher, reviewer: reviewer}

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())

	router.GET("/health", health)
	router.GET("/api/review-skills", getReviewSkills)

	reviews := router.Group("/api/reviews")
	reviews.POST("", handler.createReview)
	reviews.GET("", handler.listReviews)
	reviews.GET("/:id", handler.getReview)
	reviews.GET("/:id/status", handler.getReviewStatus)

	return router
}

type reviewHandler struct {
	store    review.Store
	fetcher  gh.PullRequestFetcher
	reviewer aiReviewer
}

type aiReviewer interface {
	GenerateReview(ctx context.Context, pr gh.PullRequest, skills []review.ReviewSkill) (review.AIReviewResult, error)
}

type createReviewRequest struct {
	PRURL       string   `json:"pr_url"`
	GitHubToken string   `json:"github_token"`
	Skills      []string `json:"skills"`
}

func health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status": "ok",
	})
}

func getReviewSkills(c *gin.Context) {
	c.JSON(http.StatusOK, review.ReviewSkillDefinitions())
}

func (h reviewHandler) createReview(c *gin.Context) {
	var req createReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return
	}

	req.PRURL = strings.TrimSpace(req.PRURL)
	req.GitHubToken = strings.TrimSpace(req.GitHubToken)
	if req.PRURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"message": "pr_url is required"})
		return
	}
	ref, err := gh.ParsePRURL(req.PRURL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "invalid github pr_url"})
		return
	}
	skills, err := review.NormalizeReviewSkills(req.Skills)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	item, err := h.store.Create(c.Request.Context(), &review.Review{
		PRURL:    req.PRURL,
		Owner:    ref.Owner,
		Repo:     ref.Repo,
		PRNumber: ref.Number,
		Skills:   skills,
		Status:   review.StatusPending,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "failed to create review"})
		return
	}

	task := *item
	go h.processReview(context.Background(), &task, ref, req.GitHubToken)

	c.JSON(http.StatusAccepted, item)
}

func (h reviewHandler) processReview(ctx context.Context, item *review.Review, ref gh.PRRef, githubToken string) {
	item.Status = review.StatusFetching
	item, err := h.store.Update(ctx, item)
	if err != nil {
		return
	}

	pr, err := h.fetcher.FetchPullRequest(ctx, ref, githubToken)
	if err != nil {
		h.failReview(ctx, item, err)
		return
	}

	item.Status = review.StatusAnalyzing
	item, err = h.store.Update(ctx, item)
	if err != nil {
		return
	}

	aiResult, err := h.reviewer.GenerateReview(ctx, pr, item.Skills)
	if err != nil {
		h.failReview(ctx, item, err)
		return
	}

	item.Status = review.StatusGenerating
	item, err = h.store.Update(ctx, item)
	if err != nil {
		return
	}

	report, summary := review.BuildAIReport(pr, aiResult)
	reportJSON, err := json.Marshal(report)
	if err != nil {
		h.failReview(ctx, item, err)
		return
	}

	item.Summary = summary
	item.Report = string(reportJSON)
	item.Status = review.StatusCompleted
	_, _ = h.store.Update(ctx, item)
}

func (h reviewHandler) failReview(ctx context.Context, item *review.Review, cause error) {
	item.Status = review.StatusFailed
	item.Summary = reviewFailureMessage(cause)
	_, _ = h.store.Update(ctx, item)
}

func reviewFailureMessage(cause error) string {
	if cause == nil {
		return "review failed"
	}

	message := cause.Error()
	if errors.Is(cause, context.DeadlineExceeded) ||
		strings.Contains(message, "Client.Timeout") ||
		strings.Contains(message, "context deadline exceeded") {
		return "外部服务请求超时，请稍后重试；如果 PR 文件较多，可以减少 Review Skills 或稍后再次提交。"
	}
	return message
}

func (h reviewHandler) getReview(c *gin.Context) {
	item, err := h.store.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeStoreError(c, err)
		return
	}

	c.JSON(http.StatusOK, item)
}

func (h reviewHandler) listReviews(c *gin.Context) {
	items, err := h.store.List(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "review store error"})
		return
	}

	c.JSON(http.StatusOK, items)
}

func (h reviewHandler) getReviewStatus(c *gin.Context) {
	item, err := h.store.Get(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeStoreError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":     item.ID,
		"status": item.Status,
	})
}

func writeStoreError(c *gin.Context, err error) {
	if errors.Is(err, review.ErrReviewNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"message": "review not found"})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"message": "review store error"})
}
