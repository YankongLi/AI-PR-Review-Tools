package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"ai-pr-review-assistant/internal/llm"
)

const (
	defaultBaseURL = "https://api.deepseek.com"
	defaultModel   = "deepseek-v4-pro"
)

var (
	ErrMissingAPIKey = errors.New("missing deepseek api key")
	ErrEmptyResponse = errors.New("deepseek returned empty response")
)

type Config struct {
	APIKey     string
	BaseURL    string
	Model      string
	HTTPClient *http.Client
}

type Client struct {
	apiKey     string
	baseURL    string
	model      string
	httpClient *http.Client
}

func NewClient(config Config) *Client {
	baseURL := strings.TrimRight(config.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}

	model := config.Model
	if model == "" {
		model = defaultModel
	}

	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 180 * time.Second}
	}

	return &Client{
		apiKey:     config.APIKey,
		baseURL:    baseURL,
		model:      model,
		httpClient: httpClient,
	}
}

func NewClientFromEnv() *Client {
	return NewClient(Config{
		APIKey:  os.Getenv("DEEPSEEK_API_KEY"),
		BaseURL: os.Getenv("DEEPSEEK_BASE_URL"),
		Model:   os.Getenv("DEEPSEEK_MODEL"),
	})
}

func (c *Client) GenerateReview(ctx context.Context, input llm.GenerateReviewInput) (llm.GenerateReviewOutput, error) {
	if c.apiKey == "" {
		return llm.GenerateReviewOutput{}, ErrMissingAPIKey
	}

	payload := chatCompletionRequest{
		Model: c.model,
		Messages: []chatMessage{
			{
				Role:    "system",
				Content: systemPrompt,
			},
			{
				Role:    "user",
				Content: buildUserPrompt(input),
			},
		},
		Temperature: 0.2,
		ResponseFormat: responseFormat{
			Type: "json_object",
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return llm.GenerateReviewOutput{}, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return llm.GenerateReviewOutput{}, err
	}
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return llm.GenerateReviewOutput{}, err
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		responseBody, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return llm.GenerateReviewOutput{}, fmt.Errorf("deepseek api returned status %d: %s", response.StatusCode, strings.TrimSpace(string(responseBody)))
	}

	var completion chatCompletionResponse
	if err := json.NewDecoder(response.Body).Decode(&completion); err != nil {
		return llm.GenerateReviewOutput{}, err
	}
	if len(completion.Choices) == 0 || strings.TrimSpace(completion.Choices[0].Message.Content) == "" {
		return llm.GenerateReviewOutput{}, ErrEmptyResponse
	}

	return decodeReviewOutput(completion.Choices[0].Message.Content)
}

type chatCompletionRequest struct {
	Model          string         `json:"model"`
	Messages       []chatMessage  `json:"messages"`
	Temperature    float64        `json:"temperature"`
	ResponseFormat responseFormat `json:"response_format"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}

const systemPrompt = `You are a senior code review assistant.
Return only valid JSON with this shape:
{
  "summary": "short PR summary",
  "findings": [
    {
      "file_path": "path/to/file",
      "line_number": 0,
      "severity": "high|medium|low",
      "category": "logic|security|performance|maintainability|test",
      "title": "short issue title",
      "detail": "why this matters",
      "suggestion": "specific fix",
      "confidence": 0.0
    }
  ],
  "test_suggestions": ["specific tests to add"]
}`

func buildUserPrompt(input llm.GenerateReviewInput) string {
	var prompt strings.Builder
	prompt.WriteString(fmt.Sprintf("Repository: %s\n", input.Repository))
	prompt.WriteString(fmt.Sprintf("Pull Request: #%d\n", input.PullRequestNumber))
	prompt.WriteString(fmt.Sprintf("Title: %s\n", input.Title))
	prompt.WriteString(fmt.Sprintf("Description:\n%s\n", input.Description))
	prompt.WriteString(fmt.Sprintf("Author: %s\n", input.Author))
	prompt.WriteString(fmt.Sprintf("Base branch: %s\n", input.BaseBranch))
	prompt.WriteString(fmt.Sprintf("Head branch: %s\n\n", input.HeadBranch))
	if len(input.Skills) > 0 {
		prompt.WriteString("Enabled review skills:\n")
		for _, skill := range input.Skills {
			prompt.WriteString(fmt.Sprintf("- %s: %s\n", skill.ID, skill.Instruction))
		}
		prompt.WriteString("\n")
	}
	if strings.TrimSpace(input.RepositoryReadme) != "" {
		prompt.WriteString("Repository README:\n")
		prompt.WriteString(limitPromptText(input.RepositoryReadme, 8000))
		prompt.WriteString("\n\n")
	}
	prompt.WriteString("Changed files and patches:\n")

	for _, file := range input.Files {
		prompt.WriteString(fmt.Sprintf("\nFile: %s\n", file.Path))
		prompt.WriteString(fmt.Sprintf("Status: %s, +%d/-%d\n", file.Status, file.Additions, file.Deletions))
		prompt.WriteString("Patch:\n")
		prompt.WriteString(file.Patch)
		prompt.WriteString("\n")
		if strings.TrimSpace(file.SourceContext) != "" {
			prompt.WriteString("Source context:\n")
			prompt.WriteString(file.SourceContext)
			prompt.WriteString("\n")
		}
		if strings.TrimSpace(file.TestContext) != "" {
			prompt.WriteString("Related test context:\n")
			prompt.WriteString(file.TestContext)
			prompt.WriteString("\n")
		}
	}

	return prompt.String()
}

func limitPromptText(value string, maxBytes int) string {
	if len(value) <= maxBytes {
		return value
	}
	return value[:maxBytes] + "\n[truncated]"
}

func decodeReviewOutput(content string) (llm.GenerateReviewOutput, error) {
	content = strings.TrimSpace(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var output llm.GenerateReviewOutput
	if err := json.Unmarshal([]byte(content), &output); err != nil {
		return llm.GenerateReviewOutput{}, err
	}
	return output, nil
}

var _ llm.LLMClient = (*Client)(nil)
