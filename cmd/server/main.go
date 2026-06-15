package main

import (
	"flag"
	"log"
	"net/http"
	"strings"
	"time"

	"ai-pr-review-assistant/internal/api"
	"ai-pr-review-assistant/internal/config"
	gh "ai-pr-review-assistant/internal/github"
	"ai-pr-review-assistant/internal/llm/deepseek"
	"ai-pr-review-assistant/internal/review"
)

func main() {
	configPath := flag.String("config", "", "path to config yaml")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	store, err := review.NewFileStore(review.DefaultReviewCachePath)
	if err != nil {
		log.Fatalf("load review cache: %v", err)
	}

	router := api.NewRouterWithDependencies(
		store,
		&gh.HTTPPullRequestFetcher{
			BaseURL: cfg.GitHub.APIBaseURL,
			Token:   cfg.GitHub.Token,
			Client:  &http.Client{Timeout: 45 * time.Second},
		},
		review.NewAIReviewEngine(deepseek.NewClient(deepseek.Config{
			APIKey:  cfg.DeepSeek.APIKey,
			BaseURL: cfg.DeepSeek.BaseURL,
			Model:   cfg.DeepSeek.Model,
		})),
	)

	addr := cfg.Server.Port
	if !strings.HasPrefix(addr, ":") {
		addr = ":" + addr
	}

	log.Printf("api server listening on %s", addr)
	if err := router.Run(addr); err != nil {
		log.Fatalf("api server stopped: %v", err)
	}
}
