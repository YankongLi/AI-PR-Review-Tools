# AI PR Review 助手架构设计

## 1. 项目定位

AI PR Review 助手用于帮助开发者提升 Pull Request 的评审效率与质量。用户输入 GitHub PR 链接后，系统自动获取 PR 变更、相关上下文代码和提交信息，并通过 AI 辅助生成变更总结、风险识别和 Review 建议。

核心目标：

- 自动总结 PR 的主要改动。
- 识别潜在 Bug、性能问题、安全风险和并发问题。
- 生成可落地的 Review 建议。
- 降低 AI 误报和漏报。
- 支持后续扩展到 GitLab、Gitee、本地仓库等代码来源。

## 2. 总体架构

```text
Web UI / CLI
    |
    v
API Server
    |
    +--> Auth & User Module
    |
    +--> PR Fetcher
    |       |
    |       +--> GitHub API Adapter
    |
    +--> Context Builder
    |       |
    |       +--> Diff Parser
    |       +--> Source Context Loader
    |       +--> File Dependency Analyzer
    |
    +--> Review Engine
    |       |
    |       +--> Rule Analyzer
    |       +--> LLM Analyzer
    |       +--> Risk Classifier
    |
    +--> Report Generator
    |
    +--> Task Worker
            |
            +--> Redis / MySQL
```

## 3. 推荐技术栈

- 后端语言：Go
- Web 框架：Gin
- 数据库：MySQL
- 缓存与任务状态：Redis
- GitHub 集成：GitHub REST API / GraphQL API
- AI 模型：通过统一 `LLMClient` 接口接入，可替换具体模型供应商
- 部署：Docker Compose
- 前端：React / Vue / 简单服务端渲染均可，优先保证核心流程完整

## 4. 核心模块

### 4.1 API Server

负责接收用户请求、校验参数、创建分析任务、查询任务状态和返回 Review 报告。

建议接口：

- `POST /api/reviews`：提交 PR 链接并创建分析任务。
- `GET /api/reviews/:id`：查询分析结果。
- `GET /api/reviews/:id/status`：查询任务状态。
- `POST /api/reviews/:id/comments`：可选，将建议发布为 GitHub Review 评论。

### 4.2 PR Fetcher

负责从 GitHub 获取 PR 数据。

输入：

- GitHub PR URL
- GitHub Token

输出：

- PR 标题、描述、作者、目标分支
- commits
- changed files
- patch diff
- review comments
- 相关源文件内容

### 4.3 Context Builder

负责构造 AI 可理解的代码上下文。

处理策略：

- 解析 diff，定位新增、删除和修改行。
- 以函数、类或文件片段为单位补充上下文。
- 对大文件进行切片，避免一次性输入过长。
- 对测试文件、配置文件、业务代码采用不同分析策略。
- 缓存已拉取的文件内容，减少 GitHub API 请求。

### 4.4 Review Engine

系统的核心分析模块。

包含三类分析：

- 规则分析：检查明显问题，如敏感信息、空指针风险、未处理错误、重复代码。
- AI 分析：理解业务语义，生成变更总结和 Review 建议。
- 风险分类：根据影响范围、代码位置、置信度对问题分级。

风险等级：

- `High`：可能导致线上故障、数据错误、安全风险或明显逻辑 Bug。
- `Medium`：可能导致边界场景问题、性能下降、可维护性问题。
- `Low`：命名、风格、局部优化建议。

### 4.5 Report Generator

生成结构化 Review 报告。

报告内容：

- PR 变更摘要
- 主要影响范围
- 高风险问题列表
- 中低风险建议
- 建议补充的测试用例
- 可直接复制到 GitHub 的 Review 评论

### 4.6 Task Worker

PR 分析可能耗时较长，建议采用异步任务。

任务状态：

- `pending`
- `fetching`
- `analyzing`
- `generating`
- `completed`
- `failed`

第一版可以使用数据库任务表和 goroutine 实现，后续再升级为 Redis Stream、消息队列或分布式 worker。

## 5. 数据模型草案

### reviews

| 字段 | 说明 |
|---|---|
| id | 分析任务 ID |
| pr_url | GitHub PR 链接 |
| repo | 仓库名 |
| pr_number | PR 编号 |
| status | 当前任务状态 |
| summary | PR 总结 |
| report | Review 报告 JSON |
| created_at | 创建时间 |
| updated_at | 更新时间 |

### review_findings

| 字段 | 说明 |
|---|---|
| id | 问题 ID |
| review_id | 所属任务 |
| file_path | 文件路径 |
| line_number | 行号 |
| severity | 风险等级 |
| category | 问题类型 |
| title | 问题标题 |
| detail | 问题说明 |
| suggestion | 修改建议 |
| confidence | 置信度 |

## 6. 上下文与准确性设计

为了降低误报，AI 分析不能只依赖 diff。

建议上下文优先级：

1. PR 标题和描述。
2. 当前文件 diff。
3. diff 所在函数或结构体的完整上下文。
4. 同文件相关函数。
5. 测试文件和配置文件。
6. 目录级 README 或接口定义文件。

每条 AI 建议必须包含：

- 具体文件路径。
- 具体行号或代码片段。
- 问题原因。
- 风险等级。
- 修改建议。
- 置信度。

## 7. 扩展方向

- 支持 GitLab、Gitee、Bitbucket。
- 支持本地仓库离线分析。
- 支持 C++、Go、Java、Python 等语言的 AST 辅助分析。
- 支持自动生成测试建议。
- 支持将 Review 评论自动发布到 GitHub。
- 支持团队级 Review 规则配置。
- 支持历史 Review 数据沉淀，形成项目专属知识库。

## 8. MVP 范围

第一阶段优先实现：

1. 用户输入 GitHub PR URL。
2. 系统拉取 PR diff 和文件列表。
3. AI 生成 PR 变更摘要。
4. AI 输出风险问题和 Review 建议。
5. 前端展示结构化报告。

暂不强制实现：

- GitHub OAuth 登录。
- 自动发布 GitHub 评论。
- 多平台代码托管支持。
- 复杂 AST 分析。

