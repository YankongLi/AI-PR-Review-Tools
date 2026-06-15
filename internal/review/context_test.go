package review

import (
	"strings"
	"testing"

	gh "ai-pr-review-assistant/internal/github"

	"github.com/stretchr/testify/require"
)

func TestBuildChangedFileContext(t *testing.T) {
	content := strings.Join([]string{
		"package main",
		"",
		"func add(a int, b int) int {",
		"	return a + b",
		"}",
		"",
		"func main() {",
		"	_ = add(1, 2)",
		"}",
	}, "\n")

	got := BuildChangedFileContext(gh.ChangedFile{
		Filename: "main.go",
		Patch: `@@ -1,5 +1,5 @@
 package main
 
 func add(a int, b int) int {
-	return a - b
+	return a + b
 }`,
		Content: content,
	})

	require.Contains(t, got, "Current file context around changed lines:")
	require.Contains(t, got, "--- main.go:1-9 ---")
	require.Contains(t, got, "    4 | \treturn a + b")
}

func TestBuildChangedFileContextReturnsEmptyWithoutContent(t *testing.T) {
	got := BuildChangedFileContext(gh.ChangedFile{
		Filename: "main.go",
		Patch:    "@@ -1 +1 @@\n+package main",
	})

	require.Empty(t, got)
}

func TestBuildRelatedTestFileContext(t *testing.T) {
	got := BuildRelatedTestFileContext(gh.ChangedFile{
		Filename:     "main.go",
		TestFilePath: "main_test.go",
		TestContent: strings.Join([]string{
			"package main",
			"",
			"func TestAdd(t *testing.T) {}",
		}, "\n"),
	})

	require.Contains(t, got, "Related test file context:")
	require.Contains(t, got, "--- main_test.go:1-3 ---")
}

func TestChangedLineRangesMergesNearbyLines(t *testing.T) {
	got := changedLineRanges(`@@ -10,4 +10,5 @@
line 10
+line 11
line 12
+line 13`, 30, 2)

	require.Equal(t, []lineRange{{start: 8, end: 13}}, got)
}
