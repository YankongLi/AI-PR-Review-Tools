package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	maxContextFiles    = 20
	defaultHTTPTimeout = 45 * time.Second
)

type PullRequestFetcher interface {
	FetchPullRequest(ctx context.Context, ref PRRef, tokenOverride string) (PullRequest, error)
}

type PullRequest struct {
	Ref          PRRef
	Title        string
	Body         string
	Author       string
	BaseBranch   string
	HeadBranch   string
	BaseSHA      string
	HeadSHA      string
	Readme       string
	ChangedFiles int
	Additions    int
	Deletions    int
	Files        []ChangedFile
}

type ChangedFile struct {
	Filename     string
	Status       string
	Additions    int
	Deletions    int
	Changes      int
	Patch        string
	Content      string
	TestFilePath string
	TestContent  string
}

type HTTPPullRequestFetcher struct {
	BaseURL string
	Token   string
	Client  *http.Client
}

func NewHTTPPullRequestFetcherFromEnv() *HTTPPullRequestFetcher {
	return &HTTPPullRequestFetcher{
		BaseURL: "https://api.github.com",
		Token:   os.Getenv("GITHUB_TOKEN"),
		Client:  &http.Client{Timeout: defaultHTTPTimeout},
	}
}

func (f *HTTPPullRequestFetcher) FetchPullRequest(ctx context.Context, ref PRRef, tokenOverride string) (PullRequest, error) {
	fetcher := *f
	if tokenOverride != "" {
		fetcher.Token = tokenOverride
	}

	if fetcher.BaseURL == "" {
		fetcher.BaseURL = "https://api.github.com"
	}
	if fetcher.Client == nil {
		fetcher.Client = &http.Client{Timeout: defaultHTTPTimeout}
	}

	var pr githubPullRequestResponse
	if err := fetcher.getJSON(ctx, pullRequestURL(fetcher.BaseURL, ref), &pr); err != nil {
		return PullRequest{}, err
	}

	var files []githubFileResponse
	if err := fetcher.getJSON(ctx, pullRequestFilesURL(fetcher.BaseURL, ref), &files); err != nil {
		return PullRequest{}, err
	}

	mappedFiles := mapFiles(files)
	fetcher.enrichFilesWithContent(ctx, ref, pr.Head.SHA, mappedFiles)
	readme, _ := fetcher.fetchReadme(ctx, ref, pr.Head.SHA)

	return PullRequest{
		Ref:          ref,
		Title:        pr.Title,
		Body:         pr.Body,
		Author:       pr.User.Login,
		BaseBranch:   pr.Base.Ref,
		HeadBranch:   pr.Head.Ref,
		BaseSHA:      pr.Base.SHA,
		HeadSHA:      pr.Head.SHA,
		Readme:       readme,
		ChangedFiles: pr.ChangedFiles,
		Additions:    pr.Additions,
		Deletions:    pr.Deletions,
		Files:        mappedFiles,
	}, nil
}

func (f *HTTPPullRequestFetcher) getJSON(ctx context.Context, target string, out any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if f.Token != "" {
		request.Header.Set("Authorization", "Bearer "+f.Token)
	}

	response, err := f.Client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("github api returned status %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(out); err != nil {
		return err
	}
	return nil
}

type githubPullRequestResponse struct {
	Title        string `json:"title"`
	Body         string `json:"body"`
	ChangedFiles int    `json:"changed_files"`
	Additions    int    `json:"additions"`
	Deletions    int    `json:"deletions"`
	User         struct {
		Login string `json:"login"`
	} `json:"user"`
	Base struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"base"`
	Head struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
}

type githubFileResponse struct {
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Changes   int    `json:"changes"`
	Patch     string `json:"patch"`
}

func mapFiles(files []githubFileResponse) []ChangedFile {
	result := make([]ChangedFile, 0, len(files))
	for _, file := range files {
		result = append(result, ChangedFile{
			Filename:  file.Filename,
			Status:    file.Status,
			Additions: file.Additions,
			Deletions: file.Deletions,
			Changes:   file.Changes,
			Patch:     file.Patch,
		})
	}
	return result
}

func (f *HTTPPullRequestFetcher) enrichFilesWithContent(ctx context.Context, ref PRRef, gitRef string, files []ChangedFile) {
	if gitRef == "" {
		return
	}

	fetched := 0
	for i := range files {
		if fetched >= maxContextFiles {
			return
		}
		if files[i].Status == "removed" || files[i].Patch == "" {
			continue
		}

		content, err := f.fetchFileContent(ctx, ref, gitRef, files[i].Filename)
		if err != nil {
			continue
		}
		files[i].Content = content
		if testPath := candidateTestPath(files[i].Filename); testPath != "" {
			if testContent, err := f.fetchFileContent(ctx, ref, gitRef, testPath); err == nil {
				files[i].TestFilePath = testPath
				files[i].TestContent = testContent
			}
		}
		fetched++
	}
}

func (f *HTTPPullRequestFetcher) fetchFileContent(ctx context.Context, ref PRRef, gitRef string, path string) (string, error) {
	var response githubContentResponse
	if err := f.getJSON(ctx, fileContentURL(f.BaseURL, ref, path, gitRef), &response); err != nil {
		return "", err
	}
	return decodeContentResponse(response)
}

func (f *HTTPPullRequestFetcher) fetchReadme(ctx context.Context, ref PRRef, gitRef string) (string, error) {
	if gitRef == "" {
		return "", nil
	}

	var response githubContentResponse
	if err := f.getJSON(ctx, readmeURL(f.BaseURL, ref, gitRef), &response); err != nil {
		return "", err
	}
	return decodeContentResponse(response)
}

func decodeContentResponse(response githubContentResponse) (string, error) {
	if response.Encoding != "base64" || response.Content == "" {
		return "", nil
	}

	encoded := strings.NewReplacer("\n", "", "\r", "").Replace(response.Content)
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	return string(decoded), nil
}

type githubContentResponse struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
}

func pullRequestURL(baseURL string, ref PRRef) string {
	return fmt.Sprintf("%s/repos/%s/%s/pulls/%d",
		strings.TrimRight(baseURL, "/"),
		url.PathEscape(ref.Owner),
		url.PathEscape(ref.Repo),
		ref.Number,
	)
}

func pullRequestFilesURL(baseURL string, ref PRRef) string {
	return pullRequestURL(baseURL, ref) + "/files?per_page=100"
}

func fileContentURL(baseURL string, ref PRRef, path string, gitRef string) string {
	return fmt.Sprintf("%s/repos/%s/%s/contents/%s?ref=%s",
		strings.TrimRight(baseURL, "/"),
		url.PathEscape(ref.Owner),
		url.PathEscape(ref.Repo),
		escapePath(path),
		url.QueryEscape(gitRef),
	)
}

func readmeURL(baseURL string, ref PRRef, gitRef string) string {
	return fmt.Sprintf("%s/repos/%s/%s/readme?ref=%s",
		strings.TrimRight(baseURL, "/"),
		url.PathEscape(ref.Owner),
		url.PathEscape(ref.Repo),
		url.QueryEscape(gitRef),
	)
}

func escapePath(path string) string {
	parts := strings.Split(path, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func candidateTestPath(path string) string {
	if strings.HasSuffix(path, "_test.go") {
		return ""
	}

	dir, file := splitPath(path)
	if file == "" {
		return ""
	}

	name := strings.TrimSuffix(file, ".go")
	if name == file {
		return ""
	}
	if dir == "" {
		return name + "_test.go"
	}
	return dir + "/" + name + "_test.go"
}

func splitPath(path string) (string, string) {
	lastSlash := strings.LastIndex(path, "/")
	if lastSlash == -1 {
		return "", path
	}
	return path[:lastSlash], path[lastSlash+1:]
}
