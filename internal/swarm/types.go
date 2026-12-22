package swarm

import (
	"thesisloom/internal/attach"
	"thesisloom/internal/ctxeng"
	"thesisloom/internal/graph"
	"thesisloom/internal/profile"
	"thesisloom/internal/publish"
	"thesisloom/internal/research"
	"thesisloom/internal/review"
)

type PaperMode string

const (
	ModeDrafting PaperMode = "drafting"
	ModeRevision PaperMode = "revision"
	ModePolish   PaperMode = "polish"
)

func NormalizePaperMode(s string) PaperMode {
	switch PaperMode(s) {
	case ModeRevision, ModePolish, ModeDrafting:
		return PaperMode(s)
	default:
		return ModeDrafting
	}
}

type SectionDoc struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Order     int    `json:"order"`
	Content   string `json:"content"`
	Status    string `json:"status"` // empty | drafting | drafted | revised
	WordCount int    `json:"word_count"`
	UpdatedAt string `json:"updated_at"`
}

type SectionPatch struct {
	ID              string `json:"id"`
	SectionID       string `json:"section_id"`
	SectionTitle    string `json:"section_title"`
	Rationale       string `json:"rationale"`
	Before          string `json:"before"`
	After           string `json:"after"`
	RebuttalReply   string `json:"rebuttal_reply,omitempty"`
	ReviewCommentID string `json:"review_comment_id,omitempty"`
	AnnotationID    string `json:"annotation_id,omitempty"`
	Status          string `json:"status"` // pending | accepted | rejected
	CreatedAt       string `json:"created_at"`
}

type TaskNode struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Kind      string   `json:"kind"` // research | outline | draft | review | patch | figure | audit
	Worker    string   `json:"worker"`
	Deps      []string `json:"deps,omitempty"`
	Status    string   `json:"status"` // pending | running | done | failed | cancelled
	Summary   string   `json:"summary,omitempty"`
	StartedAt string   `json:"started_at,omitempty"`
	EndedAt   string   `json:"ended_at,omitempty"`
}

// PlanStep 是「整体规划流程」的一个步骤，驱动右栏计划面板。
type PlanStep struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Stage     string `json:"stage,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Status    string `json:"status"` // pending | running | done | failed | skipped
	Owner     string `json:"owner,omitempty"`
	Detail    string `json:"detail,omitempty"`
	Index     int    `json:"index"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// SubagentState 是子智能体的运行态快照，驱动右栏智能体面板。
type SubagentState struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	Status      string `json:"status"` // pending | running | done | failed | cancelled
	CurrentTool string `json:"current_tool,omitempty"`
	Retries     int    `json:"retries"`
	DurationMS  int64  `json:"duration_ms"`
	StepCount   int    `json:"step_count"`
	Summary     string `json:"summary,omitempty"`
	StartedAt   string `json:"started_at,omitempty"`
	EndedAt     string `json:"ended_at,omitempty"`
}

// ToolCallRecord 是单次工具调用的过程记录，内联渲染在对话流里。
type ToolCallRecord struct {
	ID            string `json:"id"`
	Tool          string `json:"tool"`
	ArgsPreview   string `json:"args_preview"`
	Status        string `json:"status"` // running | done | failed | retried | intercepted | cancelled
	DurationMS    int64  `json:"duration_ms"`
	Retries       int    `json:"retries"`
	OutputPreview string `json:"output_preview"`
	ArtifactRef   string `json:"artifact_ref,omitempty"`
	Error         string `json:"error,omitempty"`
	StartedAt     string `json:"started_at,omitempty"`
	EndedAt       string `json:"ended_at,omitempty"`
}

// ContextMetrics 是上下文工程的实时指标，驱动右栏上下文面板与底部状态栏。
type ContextMetrics struct {
	EstimatedTokens    int     `json:"estimated_tokens"`
	BudgetTokens       int     `json:"budget_tokens"`
	UtilizationPct     float64 `json:"utilization_pct"`
	CompactionCount    int     `json:"compaction_count"`
	SavedTokens        int     `json:"saved_tokens"`
	PinnedTokens       int     `json:"pinned_tokens"`
	LastCompactedAt    string  `json:"last_compacted_at,omitempty"`
	OffloadedArtifacts int     `json:"offloaded_artifacts"`
	IndexedChunks      int     `json:"indexed_chunks"`
	MemoryRules        int     `json:"memory_rules"`
	RetrievedChunks    int     `json:"retrieved_chunks"`
	CompactedSummary   string  `json:"compacted_summary,omitempty"`
	// v3.2 压力式上下文指标
	WindowTokens        int     `json:"window_tokens"`
	OutputReserve       int     `json:"output_reserve"`
	HeadroomTokens      int     `json:"headroom_tokens"`
	ThresholdTokens     int     `json:"threshold_tokens"`
	RetainTokens        int     `json:"retain_tokens"`
	PressurePct         float64 `json:"pressure_pct"`
	PrunedToolResults   int     `json:"pruned_tool_results"`
	PromptRebuilds      int     `json:"prompt_rebuilds"`
	PromptDeltaSections int     `json:"prompt_delta_sections"`
	HandoffCount        int     `json:"handoff_count"`
}

// HarnessStats 是防失控护栏的累计计数与最近一次纯大模型推理吞吐统计。
type HarnessStats struct {
	TotalRetries      int     `json:"total_retries"`
	LoopInterceptions int     `json:"loop_interceptions"`
	CircuitTrips      int     `json:"circuit_trips"`
	TotalToolCalls    int     `json:"total_tool_calls"`
	StepsTaken        int     `json:"steps_taken"`
	TokensUsed        int     `json:"tokens_used"`
	CostUSD           float64 `json:"cost_usd"`
	LastLLMThroughput float64 `json:"last_llm_tok_per_sec,omitempty"`
	LastLLMOutputToks int     `json:"last_llm_output_tokens,omitempty"`
}

// EpisodicEntry 是情景记忆：过去决策 + 用户反馈，用于后续轮次召回。
type EpisodicEntry struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"` // patch_accepted | patch_rejected | review_round | milestone
	Summary   string  `json:"summary"`
	Feedback  string  `json:"feedback,omitempty"`
	SectionID string  `json:"section_id,omitempty"`
	Score     float64 `json:"score,omitempty"`
	Timestamp string  `json:"timestamp"`
}

// CitationReport 是确定性引用核验结果。
type CitationReport struct {
	SectionID         string   `json:"section_id"`
	TotalCitations    int      `json:"total_citations"`
	ValidCitations    int      `json:"valid_citations"`
	GhostCitations    []string `json:"ghost_citations"`
	UnfaithfulClaims  []string `json:"unfaithful_claims"`
	GroundingRate     float64  `json:"grounding_rate"`
	HallucinationRate float64  `json:"hallucination_rate"`
	Passed            bool     `json:"passed"`
	CheckedAt         string   `json:"checked_at"`
}

type ChatMessage struct {
	ID         string           `json:"id"`
	Role       string           `json:"role"` // user | assistant | system
	Content    string           `json:"content"`
	Thinking   string           `json:"thinking,omitempty"`
	ToolCalls  []ToolCallRecord `json:"tool_calls,omitempty"`
	ToolEvents []map[string]any `json:"tool_events,omitempty"`
	PatchIDs   []string         `json:"patch_ids,omitempty"`
	TraceID    string           `json:"trace_id,omitempty"`
	Timestamp  string           `json:"timestamp"`
}

// ---------- v3.2 PaperHarness ----------

// PromptSectionState 是单个提示段的提交指纹（用于增量提交）。
type PromptSectionState struct {
	Digest string `json:"digest"`
	Order  int    `json:"order"`
	Pin    bool   `json:"pin"`
}

// PromptCommit 记录"上次已提交给模型的提示段"，未变化的部分不再重复发送。
type PromptCommit struct {
	Digest         string                        `json:"digest"`
	Sections       map[string]PromptSectionState `json:"sections"`
	Epoch          int                           `json:"epoch"`
	CommittedAt    string                        `json:"committed_at"`
	LastDeltaNames []string                      `json:"last_delta_names,omitempty"`
}

// InboxMessage 是插话消息：steer 在下一步生效，queue 在下一轮生效，interrupt 立即打断。
type InboxMessage struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Mode      string `json:"mode"`   // steer | queue | interrupt
	Status    string `json:"status"` // queued | claimed | done | discarded
	CreatedAt string `json:"created_at"`
	ClaimedAt string `json:"claimed_at,omitempty"`
}

// BoardTask 是任务板条目（CAS 认领 + 依赖 + 写作用域）。
type BoardTask struct {
	ID         string   `json:"id"`
	Subject    string   `json:"subject"`
	Kind       string   `json:"kind"` // draft | review | verify | research | patch | audit | figure
	SectionID  string   `json:"section_id,omitempty"`
	Status     string   `json:"status"` // pending | running | done | failed | blocked | cancelled
	Owner      string   `json:"owner,omitempty"`
	BlockedBy  []string `json:"blocked_by,omitempty"`
	WriteScope []string `json:"write_scope,omitempty"`
	// AttachmentIDs 是本任务要带进上下文的参考附件（v3.3）。
	AttachmentIDs []string `json:"attachment_ids,omitempty"`
	Revision      int      `json:"revision"`
	Attempts      int      `json:"attempts"`
	Result        string   `json:"result,omitempty"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
}

// SectionHandoff 是 worker → Lead 的结构化交接：只回摘要与关键事实，不回全文。
type SectionHandoff struct {
	SectionID     string   `json:"section_id"`
	Title         string   `json:"title"`
	Summary200    string   `json:"summary_200"`
	Citations     []string `json:"citations"`
	Claims        []string `json:"claims"`
	OpenQuestions []string `json:"open_questions"`
	CharCount     int      `json:"char_count"`
	ArtifactRef   string   `json:"artifact_ref,omitempty"`
	UpdatedAt     string   `json:"updated_at"`
}

// MailMessage 是 agent 之间的信箱消息。
type MailMessage struct {
	ID        string `json:"id"`
	From      string `json:"from"`
	To        string `json:"to"`
	Text      string `json:"text"`
	Status    string `json:"status"` // unread | read
	CreatedAt string `json:"created_at"`
}

// ModelUsage 是「按模型 + 角色」聚合的 LLM 用量账本（双模型指挥机制的计费视图）。
type ModelUsage struct {
	Model        string  `json:"model"`
	Role         string  `json:"role"` // planner | executor
	Calls        int     `json:"calls"`
	InputTokens  int     `json:"input_tokens"`
	OutputTokens int     `json:"output_tokens"`
	CostUSD      float64 `json:"cost_usd"`
}

// TranslatedSection 是某一章节的上下文感知对照译文（带原文哈希以检测过时）。
type TranslatedSection struct {
	SectionID  string `json:"section_id"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	SourceHash string `json:"source_hash"`
	UpdatedAt  string `json:"updated_at"`
}

// TranslationMirror 是整篇论文的对照译本（含全局锁定的专业术语表）。
type TranslationMirror struct {
	TargetLang   string                       `json:"target_lang"` // "zh"
	Title        string                       `json:"title,omitempty"`
	Glossary     map[string]string            `json:"glossary,omitempty"`
	Sections     map[string]TranslatedSection `json:"sections"`
	Model        string                       `json:"model,omitempty"`
	ContextNotes string                       `json:"context_notes,omitempty"`
	UpdatedAt    string                       `json:"updated_at"`
}

// ManuscriptAnnotation 是人类审阅者在画布上通过划词或光标位置留下的交互式批注。
type ManuscriptAnnotation struct {
	ID              string   `json:"id"`
	SectionID       string   `json:"section_id"`
	SectionTitle    string   `json:"section_title"`
	BlockID         string   `json:"block_id,omitempty"`
	AnchorKind      string   `json:"anchor_kind"` // "selection" | "cursor"
	ViewLang        string   `json:"view_lang"`   // "original" | "zh"
	SelectedText    string   `json:"selected_text,omitempty"`
	ContextBefore   string   `json:"context_before,omitempty"`
	ContextAfter    string   `json:"context_after,omitempty"`
	Comment         string   `json:"comment"`
	Status          string   `json:"status"` // "open" | "processing" | "addressed" | "resolved" | "dismissed"
	AIReply         string   `json:"ai_reply,omitempty"`
	PatchIDs        []string `json:"patch_ids,omitempty"`
	ContextDepth    string   `json:"context_depth,omitempty"`    // "local" | "neighbors" | "cross_section" | "full_manuscript"
	InspectedScopes []string `json:"inspected_scopes,omitempty"` // LLM 主动回看的远距上下文范围
	CreatedAt       string   `json:"created_at"`
	UpdatedAt       string   `json:"updated_at"`
}

type Blackboard struct {
	ProjectSlug       string                     `json:"project_slug"`
	Title             string                     `json:"title"`
	Mode              PaperMode                  `json:"mode"`
	RawMaterials      string                     `json:"raw_materials"`
	ProfileOverride   profile.WritingProfile     `json:"profile_override"`
	Sections          []SectionDoc               `json:"sections"`
	Patches           []SectionPatch             `json:"patches"`
	PaperCards        []research.PaperCard       `json:"paper_cards"`
	ClaimGraph        graph.ClaimGraph           `json:"claim_graph"`
	ReviewRounds      []review.ReviewRound       `json:"review_rounds"`
	Figures           []publish.FigureAsset      `json:"figures"`
	ConsistencyIssues []publish.ConsistencyIssue `json:"consistency_issues"`
	Tasks             []TaskNode                 `json:"tasks"`
	Plan              []PlanStep                 `json:"plan"`
	Subagents         []SubagentState            `json:"subagents"`
	ConstraintLedger  *ctxeng.ConstraintLedger   `json:"constraint_ledger,omitempty"`
	SectionHandles    []map[string]any           `json:"section_handles,omitempty"`
	ContextState      ContextMetrics             `json:"context_state"`
	EpisodicMemory    []EpisodicEntry            `json:"episodic_memory"`
	CitationReports   []CitationReport           `json:"citation_reports"`
	HarnessStats      HarnessStats               `json:"harness_stats"`
	ModelUsage        map[string]ModelUsage      `json:"model_usage,omitempty"` // key = model + "|" + role
	TraceID           string                     `json:"trace_id,omitempty"`
	ChatHistory       []ChatMessage              `json:"chat_history"`
	PromptCommit      *PromptCommit              `json:"prompt_commit,omitempty"`
	PromptLog         []ChatMessage              `json:"prompt_log,omitempty"`
	Inbox             []InboxMessage             `json:"inbox,omitempty"`
	Board             []BoardTask                `json:"board,omitempty"`
	Handoffs          map[string]SectionHandoff  `json:"handoffs,omitempty"`
	Mailbox           []MailMessage              `json:"mailbox,omitempty"`
	// v4：参考附件库与「本轮要带进任务的附件」
	Attachments       []attach.Attachment `json:"attachments,omitempty"`
	ActiveAttachments []string            `json:"active_attachments,omitempty"`
	MutedAttachments  []string            `json:"muted_attachments,omitempty"`
	// v4：本轮识别出的文档结构版本（用于画布增量刷新）
	DocumentRevision int `json:"document_revision,omitempty"`
	// v4.5：论文出版元数据与声明（作者、单位、通讯、基金、CRediT、利益冲突、伦理、模板选择）
	Metadata publish.PaperMetadata `json:"metadata,omitempty"`
	// v4.6：上下文感知全文对照译本 & 人类交互式划词/光标批注
	Translations map[string]TranslationMirror `json:"translations,omitempty"`
	Annotations  []ManuscriptAnnotation       `json:"annotations,omitempty"`
	// v4.7：动笔前交互式需求澄清问卷（单选/多选+手写补充，确认后自动触发动态期刊模板匹配/构建）
	PendingClarification *ClarificationRequest `json:"pending_clarification,omitempty"`
	// v4.8：对话内交互式随堂自测（可点击选项、服务端判分、逐题解析）
	Quizzes   []QuizRequest `json:"quizzes,omitempty"`
	UpdatedAt string        `json:"updated_at"`
}

// ClarificationOption 是澄清问卷中的单个预设选项。
type ClarificationOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Desc  string `json:"desc,omitempty"`
}

// ClarificationQuestion 描述模型动态生成的单个确认问题（单选或多选 + 末尾手写栏）。
type ClarificationQuestion struct {
	ID                string                `json:"id"`
	Title             string                `json:"title"`
	Type              string                `json:"type"` // "single" | "multi"
	Options           []ClarificationOption `json:"options"`
	DefaultValues     []string              `json:"default_values,omitempty"`
	AllowCustom       bool                  `json:"allow_custom"`
	CustomPlaceholder string                `json:"custom_placeholder,omitempty"`
}

// ClarificationRequest 保存待用户确认或已确认的需求澄清问卷。
type ClarificationRequest struct {
	ID        string                  `json:"id"`
	Intro     string                  `json:"intro"`
	Questions []ClarificationQuestion `json:"questions"`
	Status    string                  `json:"status"` // "pending" | "answered" | "skipped"
	Answers   map[string]any          `json:"answers,omitempty"`
	CreatedAt string                  `json:"created_at"`
	UpdatedAt string                  `json:"updated_at,omitempty"`
}

// QuizOption 是随堂自测中的一个可点击选项。
type QuizOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Desc  string `json:"desc,omitempty"`
}

// QuizQuestion 是随堂自测中的一道单选题；Answer 保存正确选项的 Value。
type QuizQuestion struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Options     []QuizOption `json:"options"`
	Answer      string       `json:"answer"`
	Explanation string       `json:"explanation,omitempty"`
}

// QuizRequest 保存一轮随堂自测及其判分结果。
type QuizRequest struct {
	ID         string            `json:"id"`
	Title      string            `json:"title"`
	Intro      string            `json:"intro,omitempty"`
	Questions  []QuizQuestion    `json:"questions"`
	Status     string            `json:"status"` // "pending" | "answered" | "skipped"
	Answers    map[string]string `json:"answers,omitempty"`
	Score      int               `json:"score,omitempty"`
	Total      int               `json:"total,omitempty"`
	MessageID  string            `json:"message_id,omitempty"`
	CreatedAt  string            `json:"created_at"`
	UpdatedAt  string            `json:"updated_at,omitempty"`
	AnsweredAt string            `json:"answered_at,omitempty"`
}
