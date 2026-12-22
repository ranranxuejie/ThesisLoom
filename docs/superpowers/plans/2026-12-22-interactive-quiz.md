# 交互式选择题 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [x]`) syntax for tracking.

**Goal:** 让 ThesisLoom 在用户要求出选择题时，于对话流内渲染可点击、可判分、可查看解析的随堂自测卡片。

**Architecture:** 新增 `ask_user_quiz` 工具，把模型生成的题目规范化后存入黑板 `quizzes`，并关联到发起该测验的助手消息；前端 `QuizCard` 负责作答交互，`POST /api/v4/quiz/submit` 负责服务端判分和持久化。现有 `ask_user_clarification` 与 `ClarificationCard` 保持不动。

**Tech Stack:** Go（零第三方依赖）、React 18 + TypeScript + Vite、现有色彩令牌系统。

## Global Constraints

- 只允许 `desktop_ui/src/tokens.css` 出现原始颜色值；组件使用语义 token。
- 不引入新的前端或后端依赖。
- 不破坏现有 `ask_user_clarification` 需求确认流程。
- 对外文案使用中文，界面不使用 emoji。

---

### Task 1: 测验数据模型、解析与判分

**Files:**
- Modify: `internal/swarm/types.go`
- Create: `internal/swarm/quiz.go`
- Test: `internal/swarm/quiz_test.go`

**Interfaces:**
- Produces: `type QuizOption`, `QuizQuestion`, `QuizRequest`; `parseQuizQuestions(raw any) ([]QuizQuestion, error)`; `GradeQuiz(q QuizRequest, raw map[string]any) (map[string]string, int, error)`.

- [x] 在 `Blackboard` 增加 `Quizzes []QuizRequest \`json:"quizzes,omitempty"\``。
- [x] `parseQuizQuestions` 接受对象选项或字符串选项，自动补齐 ID、字母 value，校验题数、选项数、答案和解析，并返回规范化题目。
- [x] `GradeQuiz` 校验每题都有答案、答案能匹配 value/label/字母，返回规范化作答和得分。
- [x] 单测覆盖合法输入、缺题、选项过少、答案不匹配、重复 ID 和全对/部分正确。
- [x] 运行 `go test ./internal/swarm -run TestQuiz -count=1`。

### Task 2: 注册 `ask_user_quiz` 工具并暂停当前回合

**Files:**
- Modify: `internal/swarm/lead_tools_v45.go`
- Modify: `internal/swarm/lead_tools.go`
- Modify: `internal/swarm/prompt.go`
- Modify: `internal/swarm/lead.go`

**Interfaces:**
- Consumes: `parseQuizQuestions` from Task 1.
- Produces: tool definition `ask_user_quiz`, blackboard records, `quiz_required` event.

- [x] 注册工具参数：`title`、`intro`、`questions[{id,title,options[{value,label,desc}],answer,explanation}]`。
- [x] 工具执行时校验题目、标记旧 pending 测验为 skipped、追加新测验并发布 `quiz_required`。
- [x] `leadToolNames` 和 `toolGuidance` 加入 `ask_user_quiz`；`toolTitles` 加入中文标题。
- [x] 主循环在工具成功后设置暂停、把 intro 作为本轮回复，并在收尾前把 pending 测验关联到 `msgID`。
- [x] 新一轮开始时把旧的 pending 测验标记为 skipped；清空对话时清空测验。
- [x] 系统提示加入最近两轮测验摘要。
- [x] 运行 `go test ./internal/swarm -count=1`。

### Task 3: 提交与判分接口

**Files:**
- Create: `internal/api/v45_quiz_handlers.go`
- Modify: `internal/api/v45_handlers.go`
- Test: `internal/api/quiz_api_test.go`

**Interfaces:**
- Consumes: `swarm.GradeQuiz` and `swarm.QuizRequest`.
- Produces: `POST /api/v4/quiz/submit` returning `{ok, quiz, score, total}`.

- [x] 校验项目、`quiz_id`、状态和作答，404/409/400 分别处理不存在、重复提交、非法答案。
- [x] 写入规范化作答、`score`、`total`、`answered_at`，发布 `quiz_answered`。
- [x] API 测试覆盖成功判分、部分正确、缺答、非法选项和重复提交。
- [x] 运行 `go test ./internal/api -run TestQuiz -count=1`。

### Task 4: 前端 QuizCard 与对话流集成

**Files:**
- Modify: `desktop_ui/src/studio/types.ts`
- Modify: `desktop_ui/src/studio/api.ts`
- Create: `desktop_ui/src/studio/QuizCard.tsx`
- Create: `desktop_ui/src/studio/quiz.css`
- Modify: `desktop_ui/src/studio/ChatCenter.tsx`
- Modify: `desktop_ui/src/studio/useStudio.ts`
- Modify: `desktop_ui/src/main.tsx`

**Interfaces:**
- Consumes: `QuizRequest` from workspace payload and `submitQuiz(project, quizId, answers)`.
- Produces: inline interactive quiz card attached to assistant messages.

- [x] 增加 TS 类型、`submitQuiz` API 函数和 `quizzes` 黑板字段。
- [x] 实现逐题作答、选项点击、进度点、上一题/下一题、提交、分数环、逐题正误、正确答案和解析。
- [x] 支持 `A–D`/`1–4` 选择与 `←/→` 切题；已提交、已跳过、只读或运行中禁用。
- [x] `ChatCenter` 按 `message_id` 在助手消息内渲染卡片；`useStudio` 响应 `quiz_required`/`quiz_answered` 刷新。
- [x] 增加 `quiz.css` 并在 `main.tsx` 引入；只用色彩 token。
- [x] 运行 `npm.cmd run build`。

### Task 5: 文档与真实页面验收

**Files:**
- Modify: `README.md`
- Modify: `docs/ui_page_guide.md`

- [x] 补充功能说明和快捷键。
- [x] 启动本地后端与 Vite，用种子项目验证点击、键盘、判分、刷新持久化、暗/亮主题与窄屏。
- [x] 检查控制台无报错，截图确认无重叠或错位。
