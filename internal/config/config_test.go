package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadConfigFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(`
server:
  port: "9090"
github:
  token: "github-token"
  api_base_url: "http://github-api.local"
deepseek:
  api_key: "deepseek-key"
  base_url: "http://deepseek.local"
  model: "deepseek-test"
`), 0o600))

	got, err := Load(path)

	require.NoError(t, err)
	require.Equal(t, "9090", got.Server.Port)
	require.Equal(t, "github-token", got.GitHub.Token)
	require.Equal(t, "http://github-api.local", got.GitHub.APIBaseURL)
	require.Equal(t, "deepseek-key", got.DeepSeek.APIKey)
	require.Equal(t, "http://deepseek.local", got.DeepSeek.BaseURL)
	require.Equal(t, "deepseek-test", got.DeepSeek.Model)
}

func TestLoadUsesEnvironmentDefaults(t *testing.T) {
	t.Setenv("SERVER_PORT", "7070")
	t.Setenv("GITHUB_TOKEN", "github-token")
	t.Setenv("DEEPSEEK_API_KEY", "deepseek-key")
	t.Setenv("DEEPSEEK_MODEL", "deepseek-test")

	got, err := Load("")

	require.NoError(t, err)
	require.Equal(t, "7070", got.Server.Port)
	require.Equal(t, "github-token", got.GitHub.Token)
	require.Equal(t, "https://api.github.com", got.GitHub.APIBaseURL)
	require.Equal(t, "deepseek-key", got.DeepSeek.APIKey)
	require.Equal(t, "https://api.deepseek.com", got.DeepSeek.BaseURL)
	require.Equal(t, "deepseek-test", got.DeepSeek.Model)
}
