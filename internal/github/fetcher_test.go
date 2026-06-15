package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHTTPPullRequestFetcherFetchesPRAndFiles(t *testing.T) {
	var sawAuth bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		sawAuth = true

		switch r.URL.String() {
		case "/repos/octocat/hello-world/pulls/12":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"title":"Add review flow",
				"body":"Body text",
				"changed_files":2,
				"additions":10,
				"deletions":3,
				"user":{"login":"alice"},
				"base":{"ref":"main","sha":"base-sha"},
				"head":{"ref":"feature/review","sha":"head-sha"}
			}`))
		case "/repos/octocat/hello-world/pulls/12/files?per_page=100":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[
				{"filename":"main.go","status":"modified","additions":8,"deletions":2,"changes":10,"patch":"@@ patch"},
				{"filename":"README.md","status":"added","additions":2,"deletions":1,"changes":3}
			]`))
		case "/repos/octocat/hello-world/contents/main.go?ref=head-sha":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"content": "cGFja2FnZSBtYWluCg==",
				"encoding": "base64"
			}`))
		case "/repos/octocat/hello-world/contents/main_test.go?ref=head-sha":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"content": "cGFja2FnZSBtYWluX3Rlc3QK",
				"encoding": "base64"
			}`))
		case "/repos/octocat/hello-world/readme?ref=head-sha":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"content": "IyBIZWxsbyBXb3JsZAo=",
				"encoding": "base64"
			}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	fetcher := &HTTPPullRequestFetcher{
		BaseURL: server.URL,
		Token:   "test-token",
		Client:  server.Client(),
	}

	got, err := fetcher.FetchPullRequest(context.Background(), PRRef{
		Owner:  "octocat",
		Repo:   "hello-world",
		Number: 12,
	}, "")

	require.NoError(t, err)
	require.True(t, sawAuth)
	require.Equal(t, "Add review flow", got.Title)
	require.Equal(t, "Body text", got.Body)
	require.Equal(t, "alice", got.Author)
	require.Equal(t, "main", got.BaseBranch)
	require.Equal(t, "feature/review", got.HeadBranch)
	require.Equal(t, "base-sha", got.BaseSHA)
	require.Equal(t, "head-sha", got.HeadSHA)
	require.Equal(t, "# Hello World\n", got.Readme)
	require.Equal(t, 2, got.ChangedFiles)
	require.Equal(t, 10, got.Additions)
	require.Equal(t, 3, got.Deletions)
	require.Len(t, got.Files, 2)
	require.Equal(t, "main.go", got.Files[0].Filename)
	require.Equal(t, "@@ patch", got.Files[0].Patch)
	require.Equal(t, "package main\n", got.Files[0].Content)
	require.Equal(t, "main_test.go", got.Files[0].TestFilePath)
	require.Equal(t, "package main_test\n", got.Files[0].TestContent)
}

func TestHTTPPullRequestFetcherUsesTokenOverride(t *testing.T) {
	var authHeaders []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))

		switch r.URL.String() {
		case "/repos/octocat/private/pulls/12":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{
				"title":"Private PR",
				"user":{"login":"alice"},
				"base":{"ref":"main","sha":"base-sha"},
				"head":{"ref":"feature/private","sha":"head-sha"}
			}`))
		case "/repos/octocat/private/pulls/12/files?per_page=100":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[]`))
		case "/repos/octocat/private/readme?ref=head-sha":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"content":"IyBQcml2YXRlCg==","encoding":"base64"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	fetcher := &HTTPPullRequestFetcher{
		BaseURL: server.URL,
		Token:   "configured-token",
		Client:  server.Client(),
	}

	got, err := fetcher.FetchPullRequest(context.Background(), PRRef{
		Owner:  "octocat",
		Repo:   "private",
		Number: 12,
	}, "frontend-token")

	require.NoError(t, err)
	require.Equal(t, "Private PR", got.Title)
	require.NotEmpty(t, authHeaders)
	for _, header := range authHeaders {
		require.Equal(t, "Bearer frontend-token", header)
	}
	require.Equal(t, "configured-token", fetcher.Token)
}

func TestHTTPPullRequestFetcherReturnsStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	fetcher := &HTTPPullRequestFetcher{
		BaseURL: server.URL,
		Client:  server.Client(),
	}

	_, err := fetcher.FetchPullRequest(context.Background(), PRRef{
		Owner:  "octocat",
		Repo:   "hello-world",
		Number: 12,
	}, "")

	require.ErrorContains(t, err, "github api returned status 404")
}
