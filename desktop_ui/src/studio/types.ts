// ThesisLoom v3.1 Agent Studio —— 前后端共享数据契约
// 与 internal/swarm/types.go 一一对应，改动需两边同步。

export type PaperMode = "drafting" | "revision" | "polish";
export type ProjectPreset = "zh_thesis" | "zh_journal" | "en_ieee" | "blank";
export type ThemeMode = "mono-light" | "mono-dark";
export type StudioView =
  | "chat"
  | "canvas"
  | "evidence"
  | "review"
  | "publish"
  | "standards"
  | "attachments"
  | "settings"
  | "admin"
  | "about";
export type ConsoleTab = "plan" | "agents" | "board" | "context" | "memory" | "trace" | "attachments";

export interface ModelRouting {
  lead_model: string;
  /** 执行模型（便宜、按指令干活）；旧版 profile 数据可能缺失该字段 */
  worker_model?: string;
  /** 独立审稿模型（策略 5：异构盲审防同源盲区，留空自动回退 lead_model） */
  reviewer_model?: string;
  fast_model: string;
  embed_model: string;
  rerank_model: string;
}

export interface ModelUsage {
  model: string;
  role: "planner" | "executor" | string;
  calls: number;
  input_tokens: number;
  output_tokens: number;
  cost_usd: number;
}

export interface ModelRoutingPayload {
  ok: boolean;
  routing: ModelRouting;
  provider: {
    model_provider: string;
    base_url: string;
    has_key: boolean;
    api_key_masked: string;
  };
  usage: ModelUsage[];
}

export interface WritingProfile {
  language: string;
  target_venue: string;
  citation_style: string;
  tone: string;
  structure_preference: string;
  terminology_glossary: Record<string, string>;
  forbidden_phrases: string[];
  custom_rules: string[];
  model_routing: ModelRouting;
  updated_at?: string;
}

export interface SectionDoc {
  id: string;
  title: string;
  order: number;
  content: string;
  status: string;
  word_count: number;
  updated_at: string;
}

export interface SectionPatch {
  id: string;
  section_id: string;
  section_title: string;
  rationale: string;
  before: string;
  after: string;
  rebuttal_reply?: string;
  review_comment_id?: string;
  annotation_id?: string;
  status: "pending" | "accepted" | "rejected";
  created_at: string;
}

export interface PaperCard {
  cite_key: string;
  title: string;
  authors: string;
  year: number;
  venue: string;
  url: string;
  abstract: string;
  problem: string;
  method: string;
  key_findings: string;
  limitations: string;
  bibtex: string;
  source: string;
}

export interface ClaimNode {
  id: string;
  section_id: string;
  statement: string;
  claim_type: string;
  status: "verified" | "weak" | "unverified";
  evidence_level?: "citation_resolved" | "material_overlap" | "unresolved" | "unchecked" | string;
  citations?: string[];
  evidence_ids?: string[];
}

export interface EvidenceNode {
  id: string;
  cite_key: string;
  paper_title: string;
  excerpt: string;
  relation: string;
}

export interface ReviewComment {
  id: string;
  reviewer: string;
  severity: string;
  section_id: string;
  quote: string;
  issue: string;
  actionable_fix: string;
}

export interface ReviewerReport {
  persona: string;
  score: number;
  summary: string;
  strengths: string[];
  comments: ReviewComment[];
}

export interface ReviewRound {
  round: number;
  timestamp: string;
  reports: ReviewerReport[];
  meta_summary: string;
  optional_experiment_advice: string[];
  rebuttal_letter: string;
}

export interface FigureAsset {
  id: string;
  title: string;
  caption: string;
  format: "svg" | "mermaid" | "python" | string;
  chart_type?: string;
  code: string;
  section_id: string;
  image_path?: string;
  output_files?: string[];
  created_at: string;
}

export interface AuthorInfo {
  name: string;
  email?: string;
  orcid?: string;
  affiliation_id?: string;
  corresponding?: boolean;
  equal_contrib?: boolean;
}

export interface AffiliationInfo {
  id: string;
  institution: string;
  department?: string;
  city?: string;
  country?: string;
}

export interface PaperMetadata {
  target_venue?: string;
  short_title?: string;
  authors?: AuthorInfo[];
  affiliations?: AffiliationInfo[];
  keywords?: string[];
  funding?: string;
  acknowledgements?: string;
  author_contributions?: string;
  competing_interests?: string;
  data_availability?: string;
  ethics_statement?: string;
  selected_template_id?: string;
}

export interface VenueTemplate {
  id: string;
  name: string;
  venue: string;
  description: string;
  source_note?: string;
  html_template?: string;
  latex_template?: string;
  builtin?: boolean;
  updated_at?: string;
}

export interface TranslatedSection {
  section_id: string;
  title: string;
  content: string;
  source_hash: string;
  updated_at: string;
}

export interface TranslationMirror {
  target_lang: string;
  title?: string;
  glossary?: Record<string, string>;
  sections: Record<string, TranslatedSection>;
  model?: string;
  context_notes?: string;
  updated_at: string;
}

export interface ManuscriptAnnotation {
  id: string;
  section_id: string;
  section_title: string;
  block_id?: string;
  anchor_kind: "selection" | "cursor";
  view_lang: "original" | "zh";
  selected_text?: string;
  context_before?: string;
  context_after?: string;
  comment: string;
  status: "open" | "processing" | "addressed" | "resolved" | "dismissed";
  ai_reply?: string;
  patch_ids?: string[];
  context_depth?: "local" | "neighbors" | "cross_section" | "full_manuscript" | string;
  inspected_scopes?: string[];
  created_at: string;
  updated_at: string;
}

export interface LibraryPaper extends PaperCard {
  source_projects?: string[];
  tags?: string[];
  saved_at?: string;
}

export interface ConsistencyIssue {
  metric_hint: string;
  occurrences: string[];
  description: string;
  severity: string;
}

export interface TaskNode {
  id: string;
  title: string;
  kind: string;
  worker: string;
  status: "pending" | "running" | "done" | "failed" | "cancelled";
  summary?: string;
  started_at?: string;
  ended_at?: string;
}

// ---------- v3.1 过程数据 ----------

export type ToolCallStatus = "running" | "done" | "failed" | "retried" | "intercepted" | "cancelled";

export interface ToolCallRecord {
  id: string;
  tool: string;
  args_preview: string;
  status: ToolCallStatus;
  duration_ms: number;
  retries: number;
  output_preview: string;
  artifact_ref?: string;
  error?: string;
  started_at?: string;
  ended_at?: string;
}

export type PlanStepStatus = "pending" | "running" | "done" | "failed" | "skipped";

export interface PlanStep {
  id: string;
  title: string;
  stage?: string;
  kind?: string;
  status: PlanStepStatus;
  owner?: string;
  detail?: string;
  index: number;
  updated_at?: string;
}

export type SubagentStatus = "pending" | "running" | "done" | "failed" | "cancelled";

export interface SubagentState {
  id: string;
  name: string;
  role: string;
  status: SubagentStatus;
  current_tool?: string;
  retries: number;
  duration_ms: number;
  step_count: number;
  summary?: string;
  started_at?: string;
  ended_at?: string;
}

export interface ContextMetrics {
  estimated_tokens: number;
  budget_tokens: number;
  utilization_pct: number;
  compaction_count: number;
  saved_tokens: number;
  pinned_tokens: number;
  last_compacted_at?: string;
  compacted_summary?: string;
  offloaded_artifacts: number;
  indexed_chunks: number;
  memory_rules: number;
  retrieved_chunks: number;
  // v3.2 压力式上下文
  window_tokens?: number;
  output_reserve?: number;
  headroom_tokens?: number;
  threshold_tokens?: number;
  retain_tokens?: number;
  pressure_pct?: number;
  pruned_tool_results?: number;
  prompt_rebuilds?: number;
  prompt_delta_sections?: number;
  handoff_count?: number;
}

export interface BoardTask {
  id: string;
  subject: string;
  kind: string;
  section_id?: string;
  status: "pending" | "running" | "done" | "failed" | "blocked" | "cancelled";
  owner?: string;
  blocked_by?: string[];
  write_scope?: string[];
  revision: number;
  attempts: number;
  result?: string;
  created_at: string;
  updated_at: string;
}

export type InboxMode = "steer" | "queue" | "interrupt";

export interface InboxMessage {
  id: string;
  text: string;
  mode: InboxMode;
  status: "queued" | "claimed" | "done" | "discarded";
  created_at: string;
  claimed_at?: string;
}

export interface SectionHandoff {
  section_id: string;
  title: string;
  summary_200: string;
  citations: string[];
  claims: string[];
  open_questions: string[];
  char_count: number;
  artifact_ref?: string;
  updated_at: string;
}

export interface PromptSectionState {
  digest: string;
  order: number;
  pin: boolean;
}

export interface PromptCommit {
  digest: string;
  sections: Record<string, PromptSectionState>;
  epoch: number;
  committed_at: string;
  last_delta_names?: string[];
}

export interface HarnessStats {
  total_retries: number;
  loop_interceptions: number;
  circuit_trips: number;
  total_tool_calls: number;
  steps_taken: number;
  tokens_used: number;
  cost_usd: number;
  last_llm_tok_per_sec?: number;
  last_llm_output_tokens?: number;
}

export interface EpisodicEntry {
  id: string;
  kind: "patch_accepted" | "patch_rejected" | "review_round" | "milestone" | string;
  summary: string;
  feedback?: string;
  section_id?: string;
  score?: number;
  timestamp: string;
}

export interface CitationReport {
  section_id: string;
  total_citations: number;
  valid_citations: number;
  ghost_citations: string[];
  unfaithful_claims: string[];
  grounding_rate: number;
  hallucination_rate: number;
  passed: boolean;
  checked_at: string;
}

export interface MemoryRule {
  rule_id: string;
  category: string;
  topic_key: string;
  rule_text: string;
  confirmed_by: string;
  updated_at: string;
  source_project: string;
}

export interface ChatMessage {
  id: string;
  role: "user" | "assistant" | "system";
  content: string;
  thinking?: string;
  tool_calls?: ToolCallRecord[];
  tool_events?: Array<{ tool: string; result: string }>;
  patch_ids?: string[];
  timestamp: string;
}

export interface Blackboard {
  project_slug: string;
  title: string;
  mode: PaperMode;
  raw_materials: string;
  profile_override: WritingProfile;
  sections: SectionDoc[];
  patches: SectionPatch[];
  paper_cards: PaperCard[];
  claim_graph: {
    claims: ClaimNode[];
    evidences: EvidenceNode[];
    updated_at: string;
  };
  review_rounds: ReviewRound[];
  figures: FigureAsset[];
  consistency_issues: ConsistencyIssue[];
  tasks: TaskNode[];
  plan?: PlanStep[];
  subagents?: SubagentState[];
  context_state?: ContextMetrics;
  harness_stats?: HarnessStats;
  episodic_memory?: EpisodicEntry[];
  citation_reports?: CitationReport[];
  board?: BoardTask[];
  inbox?: InboxMessage[];
  handoffs?: Record<string, SectionHandoff>;
  prompt_commit?: PromptCommit;
  trace_id?: string;
  chat_history: ChatMessage[];
  /** v4：附件库与「本轮要带进任务的附件」 */
  attachments?: Attachment[];
  active_attachments?: string[];
  document_revision?: number;
  metadata?: PaperMetadata;
  translations?: Record<string, TranslationMirror>;
  annotations?: ManuscriptAnnotation[];
  pending_clarification?: ClarificationRequest | null;
  quizzes?: QuizRequest[];
  updated_at: string;
}

export interface ClarificationOption {
  value: string;
  label: string;
  desc?: string;
}

export interface ClarificationQuestion {
  id: string;
  title: string;
  type: "single" | "multi";
  options: ClarificationOption[];
  default_values?: string[];
  allow_custom?: boolean;
  custom_placeholder?: string;
}

export interface ClarificationRequest {
  id: string;
  intro: string;
  questions: ClarificationQuestion[];
  status: "pending" | "answered" | "skipped";
  answers?: Record<string, unknown>;
  created_at: string;
  updated_at?: string;
}

export interface QuizOption {
  value: string;
  label: string;
  desc?: string;
}

export interface QuizQuestion {
  id: string;
  title: string;
  options: QuizOption[];
  answer: string;
  explanation?: string;
}

export interface QuizRequest {
  id: string;
  title?: string;
  intro?: string;
  questions: QuizQuestion[];
  status: "pending" | "answered" | "skipped";
  answers?: Record<string, string>;
  score?: number;
  total?: number;
  message_id?: string;
  created_at: string;
  updated_at?: string;
  answered_at?: string;
}

export interface RuntimeModelSettings {
  model_provider: string;
  base_url: string;
  model_api_key: string;
  model: string;
  worker_model?: string;
  reviewer_model?: string;
  fast_model?: string;
  embed_model?: string;
  rerank_model?: string;
}

export interface ProjectSummary {
  name: string;
  updated_at?: string;
  title?: string;
  mode?: PaperMode;
  section_count?: number;
  word_count?: number;
  running?: boolean;
  origin?: string;
  readonly?: boolean;
}

export interface StudioWorkspacePayload {
  ok: boolean;
  project: string;
  projects: ProjectSummary[];
  running: boolean;
  blackboard: Blackboard;
  global_profile: WritingProfile;
  effective_profile: WritingProfile;
  inputs_config: Record<string, unknown>;
  long_term_memory?: MemoryRule[];
  trace_id?: string;
  model_routing?: ModelRouting;
  model_usage?: ModelUsage[];
  project_origin?: string;
  readonly?: boolean;
  /** v4：附件库、文档树、全局设置、写作规范元信息 */
  attachments?: Attachment[];
  document?: DocumentPayload;
  settings?: AppSettings;
  standards_meta?: StandardMeta[];
}

export interface MemoryPayload {
  ok: boolean;
  project: string;
  rules: MemoryRule[];
  episodic: EpisodicEntry[];
  categories: string[];
}

export interface ContextPayload {
  ok: boolean;
  project: string;
  context: ContextMetrics;
  harness: HarnessStats;
  ledger: {
    core_thesis?: string;
    terminology_glossary?: Record<string, string>;
    negative_constraints?: string[];
    outline_anchors?: string[];
    completed_section_summaries?: Record<string, string>;
    locked_citation_ids?: string[];
  };
  handles: Array<{
    section_id: string;
    title: string;
    summary_200: string;
    key_symbols: string[];
    line_count: number;
    char_count: number;
    artifact_path: string;
  }>;
}

export interface TraceSpan {
  trace_id: string;
  span_id: string;
  parent_span_id?: string;
  name: string;
  kind: string;
  status?: string;
  start_ms?: number;
  duration_ms: number;
  input_tokens?: number;
  output_tokens?: number;
  cost_usd?: number;
  ttft_ms?: number;
  attributes?: Record<string, unknown>;
}

export interface TracesPayload {
  ok: boolean;
  trace_id?: string;
  span_count?: number;
  total_tokens?: number;
  total_cost_usd?: number;
  total_duration_ms?: number;
  spans: TraceSpan[];
}

export interface StudioEvent {
  id: number;
  project: string;
  type: string;
  agent?: string;
  task_id?: string;
  message?: string;
  data?: Record<string, unknown>;
  timestamp: string;
}

// SSE 事件类型全集（connectStudioStream 需逐个注册）
export const STUDIO_EVENT_TYPES = [
  "chat_started",
  "chat_delta",
  "chat_done",
  "chat_error",
  "thinking",
  "turn_started",
  "turn_done",
  "tool_call",
  "tool_call_started",
  "tool_call_finished",
  "retry",
  "compaction",
  "retrieval",
  "context_update",
  "inbox_update",
  "board_update",
  "handoff_update",
  "memory_updated",
  "plan_update",
  "subagent_update",
  "task_update",
  "worker_status",
  "patch_proposed",
  "patch_decided",
  "review_done",
  "figure_created",
  "audit_done",
  "profile_updated",
  "mode_changed",
  "run_cancelled",
  "document_updated",
  "document_block",
  "writer_progress",
  "outline_proposed",
  "attachments_updated",
  "attachment_described",
  "translation_progress",
  "translation_done",
  "annotations_updated",
  "standards_updated",
] as const;

// ---------- v4：附件 / 文档树 / 设置 / 写作规范 ----------

export interface AttachmentLocator {
  kind: string;
  label: string;
  range?: string;
  quote?: string;
}

export interface AttachmentPositioning {
  summary: string;
  kind: string;
  key_facts: string[];
  use_for: string[];
  locators: AttachmentLocator[];
  confidence: number;
  generated_at: string;
  model?: string;
  /** v3.3：人工维护的标签（后端待接入时仅前端可编辑） */
  tags?: string[];
}

export interface Attachment {
  id: string;
  name: string;
  ext: string;
  kind: string;
  status: "ready" | "partial" | "failed";
  error?: string;
  size: number;
  chars: number;
  tokens: number;
  pages?: number;
  sha256: string;
  added_at: string;
  extraction: string;
  summary: string;
  positioning?: AttachmentPositioning;
  /** v3.3：2–5 个短标签，用于任务挑附件（模型生成或人工编辑） */
  tags?: string[];
  /** v3.3：哪些任务 / 章节用过这份附件 */
  used_by?: string[];
  updated_at?: string;
  /** 列表接口若直接带正文 / 预览片段，附件库详情直接展示 */
  text?: string;
  preview?: string;
}

export interface DocumentBlock {
  id: string;
  section_id: string;
  /** 1=章节标题，2..6=识别出的子标题，0=普通段落 */
  level: number;
  title: string;
  content: string;
  order: number;
  parent_id?: string;
  status: string;
  word_count: number;
}

export interface DocumentStats {
  words: number;
  blocks: number;
  sections: number;
  drafted: number;
}

export interface DocumentPayload {
  title: string;
  blocks: DocumentBlock[];
  stats: DocumentStats;
  markdown?: string;
}

export interface StandardMeta {
  id: string;
  name: string;
  category: string;
  enabled: boolean;
  builtin: boolean;
  chars: number;
  summary: string;
  source: string;
  updated_at: string;
}

export interface Standard extends StandardMeta {
  content: string;
}

/** 全局运行参数（超参数 / 上下文 / 外观），与模型接入分开。 */
export interface AppSettings {
  context_window_tokens: number;
  max_output_tokens: number;
  compaction_ratio: number;
  retain_turns: number;
  attachment_tokens: number;
  standards_tokens: number;
  max_agent_steps: number;
  max_tool_retries: number;
  max_llm_retries: number;
  max_wall_time_sec: number;
  max_run_cost_usd: number;
  max_run_tokens: number;
  concurrency: number;
  temperature: number;
  request_timeout: number;
  font_scale: number;
  theme: ThemeMode;
  auto_remember: boolean;
  memory_inject_limit: number;
  episodic_inject_top_n: number;
  /**
   * v3.3 待接入：单次工具执行超时（秒）。
   * 后端 internal/appcfg.Settings 目前没有该字段，保存时会被 Go 的 json.Unmarshal 忽略，
   * 因此前端先存在 localStorage，并在界面上标注「后端待接入」。
   */
  tool_timeout_seconds?: number;
  updated_at?: string;
}
