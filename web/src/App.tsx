import { useCallback, useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import './App.css'

type ReviewStatus =
  | 'pending'
  | 'fetching'
  | 'analyzing'
  | 'generating'
  | 'completed'
  | 'failed'

type ReviewSkill =
  | 'code-review'
  | 'security-review'
  | 'test-suggestion'
  | 'performance-review'

type Review = {
  id: string
  pr_url: string
  owner?: string
  repo?: string
  pr_number?: number
  skills?: ReviewSkill[]
  status: ReviewStatus
  summary?: string
  report?: string
  created_at?: string
  updated_at?: string
}

type ReportFile = {
  filename: string
  status: string
  additions: number
  deletions: number
  patch?: string
}

type ReportFinding = {
  file_path: string
  line_number: number
  severity: string
  category: string
  title: string
  detail: string
  suggestion: string
  confidence: number
}

type ReviewComment = {
  file_path: string
  line_number: number
  severity: string
  title: string
  body: string
}

type MockReport = {
  title: string
  summary: string
  author: string
  base_branch: string
  head_branch: string
  changed_file_count: number
  additions: number
  deletions: number
  impact_scope: string[]
  files: ReportFile[]
  findings: ReportFinding[]
  test_suggestions: string[]
  review_comments: ReviewComment[]
}

const apiBaseURL = import.meta.env.VITE_API_BASE_URL ?? ''

const availableSkills: Array<{
  id: ReviewSkill
  label: string
  description: string
  default: boolean
}> = [
  {
    id: 'code-review',
    label: '代码审查',
    description: '逻辑、边界、错误处理',
    default: true,
  },
  {
    id: 'security-review',
    label: '安全审查',
    description: '权限、注入、敏感信息',
    default: true,
  },
  {
    id: 'test-suggestion',
    label: '测试建议',
    description: '回归、边界、失败路径',
    default: true,
  },
  {
    id: 'performance-review',
    label: '性能审查',
    description: 'IO、内存、并发、扩展性',
    default: false,
  },
]

const statusText: Record<ReviewStatus, string> = {
  pending: '任务已创建',
  fetching: '正在拉取 PR',
  analyzing: '正在执行 AI Review',
  generating: '正在生成报告',
  completed: 'Review 已完成',
  failed: 'Review 失败',
}

const statusDetail: Record<ReviewStatus, string> = {
  pending: '任务已进入队列，正在等待后台流程开始。',
  fetching: '正在读取 GitHub PR 信息、文件列表、diff 和源码上下文。',
  analyzing: '正在把 PR 描述、diff、README 和代码上下文交给 AI 分析。',
  generating: 'AI 已返回结果，正在整理结构化报告。',
  completed: '报告已经生成，可以查看风险点、测试建议和改动文件。',
  failed: '后台任务没有完成，请查看失败原因后重新提交。',
}

const statusProgress: Record<ReviewStatus, number> = {
  pending: 12,
  fetching: 38,
  analyzing: 72,
  generating: 90,
  completed: 100,
  failed: 100,
}

const pipelineSteps = [
  {
    title: '解析链接',
    description: '创建 Review 任务',
    statuses: ['pending'] as ReviewStatus[],
  },
  {
    title: '拉取 PR',
    description: '获取 diff 和上下文',
    statuses: ['fetching'] as ReviewStatus[],
  },
  {
    title: 'AI Review',
    description: '分析风险并生成报告',
    statuses: ['analyzing', 'generating'] as ReviewStatus[],
  },
]

function parseReport(review: Review | null): MockReport | null {
  if (!review?.report) {
    return null
  }

  try {
    const parsed = JSON.parse(review.report) as MockReport
    return {
      ...parsed,
      impact_scope: Array.isArray(parsed.impact_scope)
        ? parsed.impact_scope
        : [],
      files: Array.isArray(parsed.files) ? parsed.files : [],
      findings: Array.isArray(parsed.findings) ? parsed.findings : [],
      test_suggestions: Array.isArray(parsed.test_suggestions)
        ? parsed.test_suggestions
        : [],
      review_comments: Array.isArray(parsed.review_comments)
        ? parsed.review_comments
        : [],
    }
  } catch {
    return null
  }
}

function getPipelineState(status: ReviewStatus | undefined, index: number) {
  if (!status) {
    return 'idle'
  }
  if (status === 'failed') {
    return 'failed'
  }
  if (status === 'completed') {
    return 'done'
  }

  const activeIndex = pipelineSteps.findIndex((step) =>
    step.statuses.includes(status),
  )
  if (activeIndex === -1) {
    return 'idle'
  }
  if (index < activeIndex) {
    return 'done'
  }
  if (index === activeIndex) {
    return 'active'
  }
  return 'idle'
}

function buildReviewCommentMarkdown(comments: ReviewComment[]) {
  return comments
    .map((comment) => {
      const target = comment.line_number
        ? `${comment.file_path}:${comment.line_number}`
        : comment.file_path
      return `### ${comment.title}\n\n${target}\n\n${comment.body}`
    })
    .join('\n\n---\n\n')
}

function sanitizeFilenameSegment(value: string | number | undefined) {
  return String(value ?? 'unknown')
    .trim()
    .replace(/[^a-zA-Z0-9._-]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .toLowerCase() || 'unknown'
}

function buildReportMarkdown(
  review: Review,
  report: MockReport,
  commentsMarkdown: string,
) {
  const lines = [
    `# ${report.title || `PR Review #${review.pr_number ?? ''}`}`.trim(),
    '',
    '## 基本信息',
    '',
    `- 仓库: ${review.owner ?? '-'} / ${review.repo ?? '-'}`,
    `- PR: #${review.pr_number ?? '-'}`,
    `- 链接: ${review.pr_url}`,
    `- 作者: ${report.author || '-'}`,
    `- 分支: ${report.head_branch || '-'} -> ${report.base_branch || '-'}`,
    `- 变更: ${report.changed_file_count} 个文件, +${report.additions} / -${report.deletions}`,
    '',
    '## AI 摘要',
    '',
    report.summary || '没有生成摘要。',
    '',
    '## 主要影响范围',
    '',
    ...(report.impact_scope.length
      ? report.impact_scope.map((item) => `- ${item}`)
      : ['没有生成明确影响范围。']),
    '',
    '## AI 风险点',
    '',
    ...(report.findings.length
      ? report.findings.flatMap((finding, index) => [
          `### ${index + 1}. ${finding.title}`,
          '',
          `- 位置: ${finding.file_path}:${finding.line_number || '-'}`,
          `- 严重级别: ${finding.severity}`,
          `- 分类: ${finding.category}`,
          `- 置信度: ${Math.round(finding.confidence * 100)}%`,
          '',
          finding.detail || '没有详细说明。',
          '',
          finding.suggestion ? `建议: ${finding.suggestion}` : '',
          '',
        ])
      : ['AI 没有返回风险点。']),
    '',
    '## 测试建议',
    '',
    ...(report.test_suggestions.length
      ? report.test_suggestions.map((suggestion, index) => `${index + 1}. ${suggestion}`)
      : ['AI 没有返回测试建议。']),
    '',
    '## GitHub Review 评论',
    '',
    commentsMarkdown || '没有可复制评论。',
    '',
    '## 改动文件',
    '',
    ...(report.files.length
      ? report.files.map(
          (file) =>
            `- ${file.filename} (${file.status}) +${file.additions} / -${file.deletions}`,
        )
      : ['没有返回改动文件。']),
    '',
  ]

  return lines.filter((line, index, all) => {
    return line !== '' || all[index - 1] !== ''
  }).join('\n')
}

function App() {
  const [prUrl, setPrUrl] = useState(
    'https://github.com/octocat/Hello-World/pull/1',
  )
  const [githubToken, setGithubToken] = useState('')
  const [review, setReview] = useState<Review | null>(null)
  const [reviewHistory, setReviewHistory] = useState<Review[]>([])
  const [openFilePath, setOpenFilePath] = useState('')
  const [error, setError] = useState('')
  const [isSubmitting, setIsSubmitting] = useState(false)
  const [hasCopiedComments, setHasCopiedComments] = useState(false)
  const [reviewSkills, setReviewSkills] = useState(availableSkills)
  const [selectedSkills, setSelectedSkills] = useState<ReviewSkill[]>([
    'code-review',
    'security-review',
    'test-suggestion',
  ])

  const report = parseReport(review)
  const openFile = report?.files.find((file) => file.filename === openFilePath)
  const reviewCommentMarkdown = report
    ? buildReviewCommentMarkdown(report.review_comments)
    : ''
  const isReviewRunning =
    review != null && review.status !== 'completed' && review.status !== 'failed'
  const isBusy = isSubmitting || isReviewRunning
  const progress = review ? statusProgress[review.status] : 0
  const canSubmit = !isBusy && selectedSkills.length > 0
  const skillLabel = (skill: ReviewSkill) =>
    reviewSkills.find((item) => item.id === skill)?.label ?? skill

  function toggleSkill(skill: ReviewSkill) {
    setSelectedSkills((current) =>
      current.includes(skill)
        ? current.filter((item) => item !== skill)
        : [...current, skill],
    )
  }

  async function copyReviewComments() {
    if (!reviewCommentMarkdown) {
      return
    }
    try {
      await navigator.clipboard.writeText(reviewCommentMarkdown)
      setHasCopiedComments(true)
      window.setTimeout(() => setHasCopiedComments(false), 1800)
    } catch {
      setError('复制失败，请手动复制评论内容。')
    }
  }

  function downloadReviewReport() {
    if (!review || !report) {
      setError('报告还没有生成，暂时不能下载。')
      return
    }

    const markdown = buildReportMarkdown(review, report, reviewCommentMarkdown)
    const blob = new Blob([markdown], { type: 'text/markdown;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    const owner = sanitizeFilenameSegment(review.owner)
    const repo = sanitizeFilenameSegment(review.repo)
    const prNumber = sanitizeFilenameSegment(review.pr_number)

    link.href = url
    link.download = `ai-review-${owner}-${repo}-pr-${prNumber}.md`
    document.body.appendChild(link)
    link.click()
    link.remove()
    URL.revokeObjectURL(url)
  }

  const loadReviewHistory = useCallback(async () => {
    try {
      const response = await fetch(`${apiBaseURL}/api/reviews`)
      const payload = (await response.json()) as Review[]
      if (!response.ok || !Array.isArray(payload)) {
        return null
      }
      return payload
    } catch {
      // History is an enhancement; keep the current review flow usable if it fails.
      return null
    }
  }, [])

  const fetchReviewHistory = useCallback(async () => {
    const payload = await loadReviewHistory()
    if (payload) {
      setReviewHistory(payload)
    }
  }, [loadReviewHistory])

  useEffect(() => {
    const reviewID = review?.id
    if (!reviewID || !isReviewRunning) {
      return
    }

    const controller = new AbortController()

    async function pollReview() {
      try {
        const response = await fetch(`${apiBaseURL}/api/reviews/${reviewID}`, {
          signal: controller.signal,
        })
        const payload = await response.json()
        if (!response.ok) {
          throw new Error(payload.message ?? 'Review status request failed')
        }
        const nextReview = payload as Review
        setReview(nextReview)
        if (
          nextReview.status === 'completed' ||
          nextReview.status === 'failed'
        ) {
          void fetchReviewHistory()
        }
      } catch (err) {
        if (err instanceof DOMException && err.name === 'AbortError') {
          return
        }
        setError(
          err instanceof Error ? err.message : 'Review status request failed',
        )
      }
    }

    void pollReview()
    const intervalID = window.setInterval(() => {
      void pollReview()
    }, 1500)

    return () => {
      controller.abort()
      window.clearInterval(intervalID)
    }
  }, [fetchReviewHistory, isReviewRunning, review?.id])

  useEffect(() => {
    let cancelled = false

    async function fetchReviewSkills() {
      try {
        const response = await fetch(`${apiBaseURL}/api/review-skills`)
        const payload = (await response.json()) as typeof availableSkills
        if (!response.ok || !Array.isArray(payload) || payload.length === 0) {
          return
        }
        if (cancelled) {
          return
        }

        setReviewSkills(payload)
        const defaults = payload
          .filter((skill) => skill.default)
          .map((skill) => skill.id)
        if (defaults.length > 0) {
          setSelectedSkills(defaults)
        }
      } catch {
        // Keep bundled fallback skills when the API is unavailable.
      }
    }

    void fetchReviewSkills()

    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    let cancelled = false

    void loadReviewHistory().then((payload) => {
      if (!cancelled && payload) {
        setReviewHistory(payload)
      }
    })

    return () => {
      cancelled = true
    }
  }, [loadReviewHistory])

  async function submitReview(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError('')
    if (selectedSkills.length === 0) {
      setError('请至少选择一个 Review Skill')
      return
    }
    setReview(null)
    setOpenFilePath('')
    setIsSubmitting(true)

    try {
      const response = await fetch(`${apiBaseURL}/api/reviews`, {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify({
          pr_url: prUrl.trim(),
          github_token: githubToken.trim(),
          skills: selectedSkills,
        }),
      })

      const payload = await response.json()
      if (!response.ok) {
        throw new Error(payload.message ?? 'Review request failed')
      }

      setReview(payload as Review)
      setHasCopiedComments(false)
      void fetchReviewHistory()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Review request failed')
    } finally {
      setIsSubmitting(false)
    }
  }

  return (
    <main className="app-shell">
      <section className="hero-panel">
        <p className="eyebrow">AI PR Review Tools</p>
        <h1>
          智能分析 PR
          <span>生成 Review 报告</span>
        </h1>
        <p className="intro">
          当前流程会解析 PR 链接、拉取代码变更和上下文，调用 AI
          生成摘要、风险点和测试建议。
        </p>

        <form className="review-form" onSubmit={submitReview}>
          <label htmlFor="pr-url">GitHub Pull Request 链接</label>
          <div className="input-row">
            <input
              id="pr-url"
              name="pr-url"
              type="url"
              value={prUrl}
              onChange={(event) => setPrUrl(event.target.value)}
              placeholder="https://github.com/owner/repo/pull/123"
              required
            />
            <button type="submit" disabled={!canSubmit}>
              {isBusy ? 'Review 中...' : '开始 Review'}
            </button>
          </div>

          <div className="token-config">
            <div className="token-config-heading">
              <label htmlFor="github-token">私人仓库 GitHub Token</label>
              <small>仅用于本次拉取 PR，不会写入 Review 历史。</small>
            </div>
            <input
              id="github-token"
              name="github-token"
              type="password"
              value={githubToken}
              onChange={(event) => setGithubToken(event.target.value)}
              placeholder="ghp_xxx 或 GitHub fine-grained token"
              autoComplete="off"
              disabled={isBusy}
            />
          </div>

          <div className="skill-picker">
            <div className="skill-picker-heading">
              <span>Review Skills</span>
              <small>选择本次 AI Review 的关注方向</small>
            </div>
            <div className="skill-grid">
              {reviewSkills.map((skill) => (
                <label
                  className={`skill-option ${
                    selectedSkills.includes(skill.id) ? 'skill-selected' : ''
                  }`}
                  key={skill.id}
                >
                  <input
                    type="checkbox"
                    checked={selectedSkills.includes(skill.id)}
                    disabled={isBusy}
                    onChange={() => toggleSkill(skill.id)}
                  />
                  <span>
                    <strong>{skill.label}</strong>
                    <small>{skill.description}</small>
                  </span>
                </label>
              ))}
            </div>
          </div>
        </form>

        {error && <div className="alert">{error}</div>}

        {review && (
          <div className={`task-status task-${review.status}`} aria-live="polite">
            <div className="task-status-row">
              <strong>{statusText[review.status]}</strong>
              <span>{progress}%</span>
            </div>
            <div className="progress-track" aria-hidden="true">
              <div
                className="progress-bar"
                style={{ width: `${progress}%` }}
              />
            </div>
            <p>{statusDetail[review.status]}</p>
            {review.status === 'failed' && review.summary && (
              <div className="failure-detail">
                <span>失败原因</span>
                <p>{review.summary}</p>
              </div>
            )}
          </div>
        )}
      </section>

      <section className="status-grid" aria-label="Review pipeline">
        {pipelineSteps.map((step, index) => (
          <article
            className={`pipeline-card pipeline-${getPipelineState(
              review?.status,
              index,
            )}`}
            key={step.title}
          >
            <span>{String(index + 1).padStart(2, '0')}</span>
            <div>
              <strong>{step.title}</strong>
              <small>{step.description}</small>
            </div>
          </article>
        ))}
      </section>

      <section className="history-panel" aria-label="Review history">
        <div className="history-heading">
          <div>
            <h2>最近 Review</h2>
            <p>保存在本地 cache 目录，服务重启后仍可查看。</p>
          </div>
          <span>{reviewHistory.length}</span>
        </div>
        {reviewHistory.length > 0 ? (
          <div className="history-list">
            {reviewHistory.slice(0, 6).map((item) => (
              <button
                className={`history-item ${
                  review?.id === item.id ? 'history-active' : ''
                }`}
                key={item.id}
                type="button"
                onClick={() => {
                  setReview(item)
                  setHasCopiedComments(false)
                  setPrUrl(item.pr_url)
                  setOpenFilePath('')
                }}
              >
                <strong>
                  {item.owner}/{item.repo} #{item.pr_number}
                </strong>
                <span>{item.summary || item.pr_url}</span>
                <small>{statusText[item.status]}</small>
              </button>
            ))}
          </div>
        ) : (
          <div className="history-empty">
            提交一次 PR Review 后，这里会展示内存中的历史记录。
          </div>
        )}
      </section>

      {review && (
        <section className="report-panel">
          <div className="report-heading">
            <div>
              <p className="eyebrow">Review #{review.id}</p>
              <h2>{report?.title ?? statusText[review.status]}</h2>
            </div>
            <div className="report-actions">
              {report && (
                <button type="button" onClick={downloadReviewReport}>
                  下载报告
                </button>
              )}
              <span className={`status-pill status-${review.status}`}>
                {statusText[review.status]}
              </span>
            </div>
          </div>

          <p className="summary">
            {report?.summary ?? review.summary ?? statusDetail[review.status]}
          </p>

          <div className="metric-grid">
            <div>
              <span>仓库</span>
              <strong>
                {review.owner}/{review.repo}
              </strong>
            </div>
            <div>
              <span>PR 编号</span>
              <strong>#{review.pr_number}</strong>
            </div>
            <div>
              <span>变更文件</span>
              <strong>{report?.changed_file_count ?? 0}</strong>
            </div>
            <div>
              <span>代码变更</span>
              <strong>
                +{report?.additions ?? 0} / -{report?.deletions ?? 0}
              </strong>
            </div>
          </div>

          {review.skills?.length ? (
            <div className="skill-strip">
              {review.skills.map((skill) => (
                <span key={skill}>{skillLabel(skill)}</span>
              ))}
            </div>
          ) : null}

          {report && (
            <div className="branch-strip">
              <span>{report.head_branch}</span>
              <b>合并到</b>
              <span>{report.base_branch}</span>
              <small>作者 {report.author}</small>
            </div>
          )}

          {report ? (
            <>
              <div className="report-extra-grid">
                <section className="impact-list">
                  <h3>主要影响范围</h3>
                  {report.impact_scope.length ? (
                    <ul>
                      {report.impact_scope.map((item) => (
                        <li key={item}>{item}</li>
                      ))}
                    </ul>
                  ) : (
                    <p>没有生成明确影响范围。</p>
                  )}
                </section>

                <section className="review-comments">
                  <div className="comment-heading">
                    <h3>GitHub Review 评论</h3>
                    <button
                      type="button"
                      disabled={!reviewCommentMarkdown}
                      onClick={copyReviewComments}
                    >
                      {hasCopiedComments ? '已复制' : '复制全部'}
                    </button>
                  </div>
                  {reviewCommentMarkdown ? (
                    <pre>{reviewCommentMarkdown}</pre>
                  ) : (
                    <p>没有可复制评论。</p>
                  )}
                </section>
              </div>

              <div className="insight-grid">
                <section className="finding-list">
                  <h3>AI 风险点</h3>
                  {report.findings.length ? (
                    <ul>
                      {report.findings.map((finding) => (
                        <li
                          className={`finding-card severity-${finding.severity}`}
                          key={`${finding.file_path}-${finding.line_number}-${finding.title}`}
                        >
                          <div className="finding-header">
                            <strong>{finding.title}</strong>
                            <span>{finding.severity}</span>
                          </div>
                          <p>{finding.detail}</p>
                          <div className="finding-meta">
                            <code>
                              {finding.file_path}:{finding.line_number || '-'}
                            </code>
                            <small>{finding.category}</small>
                            <small>
                              置信度 {Math.round(finding.confidence * 100)}%
                            </small>
                          </div>
                          {finding.suggestion && <em>{finding.suggestion}</em>}
                        </li>
                      ))}
                    </ul>
                  ) : (
                    <p>AI 没有返回风险点。</p>
                  )}
                </section>

                <section className="test-list">
                  <h3>测试建议</h3>
                  {report.test_suggestions.length ? (
                    <ol>
                      {report.test_suggestions.map((suggestion) => (
                        <li key={suggestion}>{suggestion}</li>
                      ))}
                    </ol>
                  ) : (
                    <p>AI 没有返回测试建议。</p>
                  )}
                </section>
              </div>

              <div className="file-list">
                <h3>改动文件</h3>
                {report.files.length ? (
                  <ul>
                    {report.files.map((file) => (
                      <li key={file.filename}>
                        <button
                          className="file-button"
                          type="button"
                          onClick={() =>
                            setOpenFilePath((current) =>
                              current === file.filename ? '' : file.filename,
                            )
                          }
                        >
                          <div>
                            <strong>{file.filename}</strong>
                            <span>{file.status}</span>
                          </div>
                          <code>
                            +{file.additions} / -{file.deletions}
                          </code>
                        </button>
                        {openFilePath === file.filename && (
                          <pre className="diff-view">
                            {file.patch || '这个文件没有返回 patch 内容。'}
                          </pre>
                        )}
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p>没有返回改动文件。</p>
                )}
                {openFile && (
                  <p className="diff-caption">
                    当前展开：<strong>{openFile.filename}</strong>
                  </p>
                )}
              </div>
            </>
          ) : (
            <section
              className={`empty-state ${
                review.status === 'failed' ? 'empty-state-failed' : ''
              }`}
            >
              <h3>{statusText[review.status]}</h3>
              <p>
                {review.status === 'failed'
                  ? review.summary || '后台任务失败，但没有返回详细原因。'
                  : statusDetail[review.status]}
              </p>
            </section>
          )}
        </section>
      )}
    </main>
  )
}

export default App
