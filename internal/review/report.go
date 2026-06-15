package review

import (
	"fmt"
	"strings"

	gh "ai-pr-review-assistant/internal/github"
)

type MockReport struct {
	Title            string              `json:"title"`
	Summary          string              `json:"summary"`
	Author           string              `json:"author"`
	BaseBranch       string              `json:"base_branch"`
	HeadBranch       string              `json:"head_branch"`
	ChangedFileCount int                 `json:"changed_file_count"`
	Additions        int                 `json:"additions"`
	Deletions        int                 `json:"deletions"`
	ImpactScope      []string            `json:"impact_scope"`
	Files            []MockReportFile    `json:"files"`
	Findings         []MockReportFinding `json:"findings"`
	TestSuggestions  []string            `json:"test_suggestions"`
	ReviewComments   []MockReviewComment `json:"review_comments"`
}

type MockReportFile struct {
	Filename  string `json:"filename"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Patch     string `json:"patch,omitempty"`
}

type MockReportFinding struct {
	FilePath   string  `json:"file_path"`
	LineNumber int     `json:"line_number"`
	Severity   string  `json:"severity"`
	Category   string  `json:"category"`
	Title      string  `json:"title"`
	Detail     string  `json:"detail"`
	Suggestion string  `json:"suggestion"`
	Confidence float64 `json:"confidence"`
}

type MockReviewComment struct {
	FilePath   string `json:"file_path"`
	LineNumber int    `json:"line_number"`
	Severity   string `json:"severity"`
	Title      string `json:"title"`
	Body       string `json:"body"`
}

func BuildMockReport(pr gh.PullRequest) (MockReport, string) {
	fileCount := len(pr.Files)
	if pr.ChangedFiles > 0 {
		fileCount = pr.ChangedFiles
	}

	summary := fmt.Sprintf(
		"PR #%d %s/%s changes %d file(s): +%d/-%d.",
		pr.Ref.Number,
		pr.Ref.Owner,
		pr.Ref.Repo,
		fileCount,
		pr.Additions,
		pr.Deletions,
	)

	report := MockReport{
		Title:            pr.Title,
		Summary:          summary,
		Author:           pr.Author,
		BaseBranch:       pr.BaseBranch,
		HeadBranch:       pr.HeadBranch,
		ChangedFileCount: fileCount,
		Additions:        pr.Additions,
		Deletions:        pr.Deletions,
		ImpactScope:      buildImpactScope(pr.Files, nil),
		Files:            make([]MockReportFile, 0, len(pr.Files)),
		Findings:         []MockReportFinding{},
		TestSuggestions:  []string{},
		ReviewComments:   []MockReviewComment{},
	}

	for _, file := range pr.Files {
		report.Files = append(report.Files, MockReportFile{
			Filename:  file.Filename,
			Status:    file.Status,
			Additions: file.Additions,
			Deletions: file.Deletions,
			Patch:     file.Patch,
		})
	}

	return report, summary
}

func BuildAIReport(pr gh.PullRequest, result AIReviewResult) (MockReport, string) {
	report, fallbackSummary := BuildMockReport(pr)

	summary := strings.TrimSpace(result.Summary)
	if summary == "" {
		summary = fallbackSummary
	}

	report.Summary = summary
	report.Findings = make([]MockReportFinding, 0, len(result.Findings))
	for _, finding := range result.Findings {
		report.Findings = append(report.Findings, MockReportFinding{
			FilePath:   finding.FilePath,
			LineNumber: finding.LineNumber,
			Severity:   finding.Severity,
			Category:   finding.Category,
			Title:      finding.Title,
			Detail:     finding.Detail,
			Suggestion: finding.Suggestion,
			Confidence: finding.Confidence,
		})
	}
	report.TestSuggestions = append([]string{}, result.TestSuggestions...)
	report.ImpactScope = buildImpactScope(pr.Files, report.Findings)
	report.ReviewComments = buildReviewComments(report.Findings)

	return report, summary
}

func buildImpactScope(files []gh.ChangedFile, findings []MockReportFinding) []string {
	var scope []string
	seen := make(map[string]struct{})

	for _, file := range files {
		area := impactArea(file.Filename)
		if area == "" {
			continue
		}
		if _, ok := seen[area]; ok {
			continue
		}
		seen[area] = struct{}{}
		scope = append(scope, area)
	}

	highCount, mediumCount := 0, 0
	for _, finding := range findings {
		switch finding.Severity {
		case "high":
			highCount++
		case "medium":
			mediumCount++
		}
	}
	if highCount > 0 {
		scope = append(scope, fmt.Sprintf("高风险问题 %d 个", highCount))
	}
	if mediumCount > 0 {
		scope = append(scope, fmt.Sprintf("中风险问题 %d 个", mediumCount))
	}

	if len(scope) == 0 {
		return []string{"影响范围需要结合 PR diff 进一步确认"}
	}
	return scope
}

func impactArea(path string) string {
	switch {
	case strings.HasPrefix(path, "web/"):
		return "前端界面"
	case strings.HasPrefix(path, "internal/api/"):
		return "API 路由与请求处理"
	case strings.HasPrefix(path, "internal/github/"):
		return "GitHub PR 数据获取"
	case strings.HasPrefix(path, "internal/llm/"):
		return "LLM 客户端与 Prompt"
	case strings.HasPrefix(path, "internal/review/"):
		return "Review 引擎与报告生成"
	case strings.HasPrefix(path, "internal/config/"):
		return "服务配置"
	case strings.HasPrefix(path, "cmd/"):
		return "服务启动入口"
	default:
		dir := strings.Trim(path, "/")
		if dir == "" {
			return ""
		}
		if idx := strings.Index(dir, "/"); idx == -1 {
			return "根目录文件"
		} else {
			dir = dir[:idx]
		}
		return dir
	}
}

func buildReviewComments(findings []MockReportFinding) []MockReviewComment {
	comments := make([]MockReviewComment, 0, len(findings))
	for _, finding := range findings {
		comments = append(comments, MockReviewComment{
			FilePath:   finding.FilePath,
			LineNumber: finding.LineNumber,
			Severity:   finding.Severity,
			Title:      finding.Title,
			Body:       formatReviewComment(finding),
		})
	}
	return comments
}

func formatReviewComment(finding MockReportFinding) string {
	var builder strings.Builder
	builder.WriteString(fmt.Sprintf("**%s / %s: %s**\n\n", strings.ToUpper(finding.Severity), finding.Category, finding.Title))
	builder.WriteString(finding.Detail)
	if finding.Suggestion != "" {
		builder.WriteString("\n\n建议：")
		builder.WriteString(finding.Suggestion)
	}
	if finding.Confidence > 0 {
		builder.WriteString(fmt.Sprintf("\n\n置信度：%d%%", int(finding.Confidence*100)))
	}
	return builder.String()
}
