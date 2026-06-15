package github

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParsePRURL(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want PRRef
	}{
		{
			name: "https pull URL",
			raw:  "https://github.com/octocat/hello-world/pull/12",
			want: PRRef{Owner: "octocat", Repo: "hello-world", Number: 12},
		},
		{
			name: "URL without scheme",
			raw:  "github.com/octocat/hello-world/pull/12",
			want: PRRef{Owner: "octocat", Repo: "hello-world", Number: 12},
		},
		{
			name: "URL with trailing path",
			raw:  "https://github.com/octocat/hello-world/pull/12/files",
			want: PRRef{Owner: "octocat", Repo: "hello-world", Number: 12},
		},
		{
			name: "URL with query",
			raw:  "https://github.com/octocat/hello-world/pull/12?tab=files",
			want: PRRef{Owner: "octocat", Repo: "hello-world", Number: 12},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParsePRURL(tt.raw)

			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestParsePRURLRejectsInvalidURL(t *testing.T) {
	tests := []string{
		"",
		"https://gitlab.com/octocat/hello-world/-/merge_requests/12",
		"https://github.com/octocat/hello-world",
		"https://github.com/octocat/hello-world/pulls/12",
		"https://github.com/octocat/hello-world/pull/not-a-number",
		"git@github.com:octocat/hello-world.git",
	}

	for _, raw := range tests {
		t.Run(raw, func(t *testing.T) {
			_, err := ParsePRURL(raw)

			require.ErrorIs(t, err, ErrInvalidPRURL)
		})
	}
}
