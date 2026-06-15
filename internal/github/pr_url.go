package github

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

var ErrInvalidPRURL = errors.New("invalid GitHub PR URL")

type PRRef struct {
	Owner  string
	Repo   string
	Number int
}

func ParsePRURL(raw string) (PRRef, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return PRRef{}, ErrInvalidPRURL
	}
	if strings.HasPrefix(raw, "github.com/") {
		raw = "https://" + raw
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return PRRef{}, ErrInvalidPRURL
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return PRRef{}, ErrInvalidPRURL
	}

	host := strings.ToLower(parsed.Hostname())
	if host != "github.com" && host != "www.github.com" {
		return PRRef{}, ErrInvalidPRURL
	}

	parts := strings.Split(strings.Trim(parsed.EscapedPath(), "/"), "/")
	if len(parts) < 4 || parts[2] != "pull" {
		return PRRef{}, ErrInvalidPRURL
	}

	owner, err := url.PathUnescape(parts[0])
	if err != nil {
		return PRRef{}, ErrInvalidPRURL
	}
	repo, err := url.PathUnescape(parts[1])
	if err != nil {
		return PRRef{}, ErrInvalidPRURL
	}
	number, err := strconv.Atoi(parts[3])
	if err != nil || number <= 0 {
		return PRRef{}, ErrInvalidPRURL
	}
	if owner == "" || repo == "" {
		return PRRef{}, ErrInvalidPRURL
	}

	return PRRef{
		Owner:  owner,
		Repo:   repo,
		Number: number,
	}, nil
}
