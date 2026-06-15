# AI PR Review Tools

AI PR Review Tools 是一个用于辅助 Pull Request 审查的本地化工具。用户提交 GitHub PR 链接后，系统会拉取 PR 元数据、文件变更、diff 和部分源码上下文，异步生成结构化 Review 报告，并在前端展示历史记录、风险点、测试建议和可复制的 Review 评论。

> This repository was migrated from Gitee: <https://gitee.com/liyongkui1/qiniu530>

## 演示视频

```text
https://www.bilibili.com/video/BV1ewVL6PEqf?vd_source=2914797149d9f22afaed279fd788a3a4
```

## 功能概览

- 解析 GitHub PR 链接。
- 拉取 PR 标题、描述、作者、分支、文件列表和 patch。
- 补充变更文件源码上下文、相关测试文件和仓库 README。
- 支持私人仓库 token 在前端按次填写。
- 支持 Review Skills，按本次审查目标选择关注方向。
- 支持异步任务状态流转和前端轮询。
- 生成结构化 Review 报告。
- 展示主要影响范围、风险点、测试建议和改动文件。
- 支持复制 GitHub Review 评论内容。
- 支持下载 AI 生成的 Review 报告为 Markdown 文件。
- 将 Review 历史持久化到本地 `cache/reviews.json`。

## 技术栈

- 后端：Go, Gin
- 前端：React, TypeScript, Vite
- AI：DeepSeek / 可扩展 LLM Client
- 存储：本地 JSON 文件缓存
- 配置：YAML / 环境变量
- 部署辅助：Docker Compose, MySQL, Redis

## 项目结构

```text
.
├── cmd/server              # 后端启动入口
├── internal/api            # HTTP 路由与处理器
├── internal/config         # 配置加载
├── internal/github         # PR URL 解析与 GitHub API Fetcher
├── internal/llm            # AI 调用抽象与客户端实现
├── internal/review         # Review 数据结构、存储、报告、AI Engine
├── skills                  # Review Skills 配置
├── web                     # React 前端
├── ARCHITECTURE.md         # 架构设计文档
└── cache                   # 本地 Review 历史缓存，运行时自动创建
```

## 核心流程

```text
User
  |
  v
React Web UI
  |
  v
Gin API Server
  |
  +--> GitHub Fetcher
  |       ├── PR metadata
  |       ├── changed files
  |       ├── patch diff
  |       └── source context
  |
  +--> Review Engine
  |       ├── selected review skills
  |       ├── context builder
  |       └── LLM analysis
  |
  +--> Report Generator
          ├── summary
          ├── risks
          ├── test suggestions
          └── markdown review comment
```

## 配置

复制示例配置：

```bash
cp config.example.yaml config.yaml
```

示例配置：

```yaml
server:
  port: "8080"

github:
  token: ""
  api_base_url: "https://api.github.com"

deepseek:
  api_key: ""
  base_url: "https://api.deepseek.com"
  model: "deepseek-v4-pro"
```

说明：

- `github.token` 可为空，私人仓库 token 可在前端按次填写。
- `deepseek.api_key` 用于调用 AI Review 能力。
- token 不会写入 Review 历史或报告。
- 本地 Review 历史默认写入 `cache/reviews.json`。

## Review Skills

Review Skills 定义在：

```text
skills/review-skills.yaml
```

当前内置方向：

- `code-review`
- `security-review`
- `test-suggestion`
- `performance-review`

每个 skill 包含：

- `id`
- `label`
- `description`
- `instruction`
- `default`

创建 Review 任务时，前端会把选中的 skills 传给后端，后端再把对应 instruction 纳入本次 AI 分析上下文。

## 启动后端

```bash
go run ./cmd/server -config config.yaml
```

默认监听：

```text
http://localhost:8080
```

健康检查：

```bash
curl http://localhost:8080/health
```

## 启动前端

```bash
cd web
npm install
npm run dev
```

默认访问：

```text
http://localhost:5173
```

Vite 已配置 `/api` 代理到后端服务。

## Docker Compose

仓库提供了 `docker-compose.yml`，用于启动 MySQL 和 Redis 依赖：

```bash
docker compose up -d
```

当前核心 Review 历史仍以本地 JSON 文件缓存为主，MySQL/Redis 可作为后续持久化和任务队列扩展基础。

## 使用流程

1. 启动后端和前端。
2. 打开前端页面。
3. 输入 GitHub PR 链接。
4. 如果是私人仓库，在前端填写 GitHub token。
5. 选择本次 Review Skills。
6. 提交 Review 任务。
7. 等待任务完成后查看报告。
8. 按需复制 Review 评论或下载 Markdown 报告。

## API

### 健康检查

```http
GET /health
```

响应：

```json
{
  "status": "ok"
}
```

### 获取 Review Skills

```http
GET /api/review-skills
```

### 创建 Review 任务

```http
POST /api/reviews
Content-Type: application/json
```

请求：

```json
{
  "pr_url": "https://github.com/owner/repo/pull/123",
  "github_token": "",
  "skills": ["code-review", "security-review", "test-suggestion"]
}
```

说明：

- `github_token` 可选，仅用于本次 PR 拉取。
- token 不会写入 Review 历史或报告。
- 响应为异步任务，HTTP 状态码为 `202 Accepted`。

### 获取 Review 历史

```http
GET /api/reviews
```

### 获取 Review 详情

```http
GET /api/reviews/:id
```

### 获取 Review 状态

```http
GET /api/reviews/:id/status
```

状态包括：

- `pending`
- `fetching`
- `analyzing`
- `generating`
- `completed`
- `failed`

## 报告内容

Review 完成后，报告包含：

- PR 摘要
- 主要影响范围
- 风险点列表
- 测试建议
- 改动文件列表
- 文件 patch 展示
- 可复制的 GitHub Review 评论

前端还支持将报告下载为 Markdown 文件，文件名格式类似：

```text
ai-review-owner-repo-pr-123.md
```

## 测试

后端单元测试：

```bash
go test ./...
```

前端构建：

```bash
cd web
npm install
npm run build
```

## 项目价值

这个项目主要用于实践：

- GitHub PR 数据拉取与解析
- AI Code Review 工作流
- LLM 上下文构造
- 异步任务状态管理
- Go 后端分层设计
- React 前端交互
- 结构化报告生成
- 本地化 Review 历史持久化

## 后续优化方向

- 接入 GitHub Review Comment 自动发布能力。
- 支持 GitLab、Gitee、Bitbucket 等更多代码托管平台。
- 使用 MySQL 持久化 Review 任务和报告。
- 使用 Redis 或消息队列实现更完整的任务 worker。
- 增加团队级 Review 规则配置。
- 增加语言级 AST 辅助分析。
- 支持仓库级知识库和历史 Review 经验复用。

