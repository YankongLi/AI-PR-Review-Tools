package review

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	gh "ai-pr-review-assistant/internal/github"
)

const (
	contextRadius   = 20
	maxContextBytes = 12000
	maxTestLines    = 120
)

var hunkHeaderPattern = regexp.MustCompile(`\+(\d+)(?:,(\d+))?`)

func BuildChangedFileContext(file gh.ChangedFile) string {
	content := strings.TrimRight(file.Content, "\n")
	if content == "" || file.Patch == "" {
		return ""
	}

	lines := strings.Split(content, "\n")
	ranges := changedLineRanges(file.Patch, len(lines), contextRadius)
	if len(ranges) == 0 {
		return ""
	}

	var builder strings.Builder
	builder.WriteString("Current file context around changed lines:\n")
	for _, r := range ranges {
		if builder.Len() >= maxContextBytes {
			break
		}

		builder.WriteString(fmt.Sprintf("--- %s:%d-%d ---\n", file.Filename, r.start, r.end))
		for lineNumber := r.start; lineNumber <= r.end; lineNumber++ {
			if builder.Len() >= maxContextBytes {
				builder.WriteString("[context truncated]\n")
				return builder.String()
			}
			builder.WriteString(fmt.Sprintf("%5d | %s\n", lineNumber, lines[lineNumber-1]))
		}
	}

	return strings.TrimSpace(builder.String())
}

func BuildRelatedTestFileContext(file gh.ChangedFile) string {
	content := strings.TrimRight(file.TestContent, "\n")
	if content == "" {
		return ""
	}
	path := file.TestFilePath
	if path == "" {
		path = file.Filename
	}
	return renderFileExcerpt(path, content, "Related test file context", maxTestLines)
}

func renderFileExcerpt(path string, content string, label string, maxLines int) string {
	lines := strings.Split(content, "\n")
	if len(lines) == 0 {
		return ""
	}

	end := len(lines)
	truncated := false
	if maxLines > 0 && end > maxLines {
		end = maxLines
		truncated = true
	}

	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("%s:\n", label))
	builder.WriteString(fmt.Sprintf("--- %s:1-%d ---\n", path, end))
	for lineNumber := 1; lineNumber <= end; lineNumber++ {
		builder.WriteString(fmt.Sprintf("%5d | %s\n", lineNumber, lines[lineNumber-1]))
	}
	if truncated {
		builder.WriteString("[context truncated]\n")
	}

	return strings.TrimSpace(builder.String())
}

type lineRange struct {
	start int
	end   int
}

func changedLineRanges(patch string, lineCount int, radius int) []lineRange {
	var ranges []lineRange
	newLine := 0

	for _, line := range strings.Split(patch, "\n") {
		if strings.HasPrefix(line, "@@") {
			newLine = parseHunkNewStart(line)
			continue
		}
		if newLine == 0 {
			continue
		}

		switch {
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
			continue
		case strings.HasPrefix(line, "+"):
			ranges = append(ranges, boundedRange(newLine, lineCount, radius))
			newLine++
		case strings.HasPrefix(line, "-"):
			continue
		case strings.HasPrefix(line, " "):
			newLine++
		}
	}

	return mergeLineRanges(ranges)
}

func parseHunkNewStart(header string) int {
	match := hunkHeaderPattern.FindStringSubmatch(header)
	if len(match) < 2 {
		return 0
	}
	start, err := strconv.Atoi(match[1])
	if err != nil || start < 1 {
		return 0
	}
	return start
}

func boundedRange(lineNumber int, lineCount int, radius int) lineRange {
	start := lineNumber - radius
	if start < 1 {
		start = 1
	}
	end := lineNumber + radius
	if end > lineCount {
		end = lineCount
	}
	return lineRange{start: start, end: end}
}

func mergeLineRanges(ranges []lineRange) []lineRange {
	if len(ranges) == 0 {
		return nil
	}

	merged := []lineRange{ranges[0]}
	for _, next := range ranges[1:] {
		last := &merged[len(merged)-1]
		if next.start <= last.end+1 {
			if next.end > last.end {
				last.end = next.end
			}
			continue
		}
		merged = append(merged, next)
	}
	return merged
}
