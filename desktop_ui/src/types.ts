export type LogMode = "key" | "detail";

export interface WorkflowStateSnapshot {
  ok: boolean;
  has_checkpoint?: boolean;
  message?: string;
  server_time?: string;
  project_name?: string;
  project_root?: string;
  topic?: string;
  model?: string;
  language?: string;
  workflow_phase?: string;
  passed?: boolean;
  runtime_status?: string;
  runtime_message?: string;
  runtime_time?: string;
  runtime_interaction_mode?: string;
  current_node?: string;
  current_major_chapter_id?: string;
  current_sub_chapter_id?: string;
  pending_action?: string;
  pending_action_message?: string;
  next_steps_plan?: Array<{
    phase?: string;
    order?: number;
    major_chapter_id?: string;
    major_title?: string;
    sub_chapter_id?: string;
    sub_title?: string;
    status?: string;
    updated_at?: string;
  }>;
  next_steps_updated_at?: string;
  review_round?: number;
  max_review_rounds?: number;
  completed_section_count?: number;
  pending_rewrite_count?: number;
  total_words?: number;
  checkpoint_path?: string;
  checkpoint_mtime?: string;
  output_path?: string;
  last_checkpoint_reason?: string;
  related_works_path?: string;
  research_gap_output_path?: string;
  manual_revision_path?: string;
  inputs_path?: string;
  inputs_topic?: string;
  inputs_model?: string;
  inputs_language?: string;
  search_query_count?: number;
  search_queries?: string[];
  paper_outputs?: Array<{
    sub_chapter_id?: string;
    title?: string;
    major_title?: string;
    actual_order_index?: number;
    content?: string;
  }>;
  architect_outline?: Array<Record<string, unknown>>;
  planner_outputs?: Array<Record<string, unknown>>;
  user_image_descriptions?: Array<Record<string, unknown>>;
  planned_image_descriptions?: Array<Record<string, unknown>>;
  image_planning_done?: boolean;
  image_planning_summary?: string;
  overall_review_summary?: string;
  overall_review_plans?: Array<Record<string, unknown>>;
  major_review_items?: Array<Record<string, unknown>>;
  rewrite_done_sub_ids?: string[];
  version_snapshots?: Array<{
    tag?: string;
    label?: string;
    saved_at?: string;
    markdown_path?: string;
    state_path?: string;
    is_key_node?: boolean;
    key_label?: string;
  }>;
  key_milestones?: Array<{
    tag?: string;
    label?: string;
    time?: string;
    state_path?: string;
  }>;
  token_usage?: {
    total_input_tokens?: number;
    total_output_tokens?: number;
    total_input_cost_usd?: number;
    total_output_cost_usd?: number;
    total_cost_usd?: number;
    pricing_source?: string;
    pricing_currency?: string;
    [key: string]: unknown;
  };
  workflow_metrics?: {
    steps?: Record<
      string,
      {
        count?: number;
        total_seconds?: number;
        avg_seconds?: number;
        last_seconds?: number;
        [key: string]: unknown;
      }
    >;
    totals?: {
      step_calls?: number;
      total_step_seconds?: number;
      [key: string]: unknown;
    };
    [key: string]: unknown;
  };
  action_preferences?: Record<string, unknown>;
  action_history?: Array<Record<string, unknown>>;
  trace_id?: string;
  rag_doc_count?: number;
  stale_sub_ids?: string[];
  citation_summary?: CitationsPayload;
  agent_run_reports?: Array<Record<string, unknown>>;
}

export interface TraceSpanItem {
  trace_id: string;
  span_id: string;
  parent_span_id: string;
  name: string;
  kind: string;
  start_time: string;
  end_time: string;
  start_ms: number;
  end_ms: number;
  latency_ms: number;
  ttft_ms: number;
  input_tokens: number;
  output_tokens: number;
  cost_usd: number;
  cache_hit: boolean;
  retry_count: number;
  circuit_breaker_tripped: boolean;
  status: string;
  error: string;
  attributes?: Record<string, unknown>;
}

export interface TraceCostBucket {
  key: string;
  count: number;
  errors: number;
  latency_ms: number;
  input_tokens: number;
  output_tokens: number;
  cost_usd: number;
}

export interface TracesPayload {
  ok: boolean;
  trace_ids: string[];
  active_trace_id: string;
  span_count: number;
  total_input_tokens: number;
  total_output_tokens: number;
  total_cost_usd: number;
  total_latency_ms: number;
  error_count: number;
  retry_total: number;
  circuit_breaker_trips: number;
  by_kind: Record<string, TraceCostBucket>;
  top_by_cost: TraceCostBucket[];
  top_by_latency: TraceCostBucket[];
  spans: TraceSpanItem[];
}

export interface SectionCitationAudit {
  section_id: string;
  total_citations: number;
  valid_citations: number;
  ghost_citations: string[];
  unfaithful_count: number;
  grounding_rate: number;
  hallucination_rate: number;
  passed: boolean;
  repair_instructions: string;
}

export interface CitationsPayload {
  ok: boolean;
  section_count: number;
  passed_sections: number;
  total_citations: number;
  valid_citations: number;
  ghost_count: number;
  unfaithful_count: number;
  grounding_rate: number;
  hallucination_rate: number;
  sections: SectionCitationAudit[];
}

export interface ContextPayload {
  ok: boolean;
  trace_id: string;
  agent_mode: boolean;
  rag_doc_count: number;
  constraint_ledger: Record<string, unknown>;
  offloaded_sections: Array<Record<string, unknown>>;
  stale_sub_ids: string[];
  reconciliation_history: Array<Record<string, unknown>>;
  agent_run_reports: Array<Record<string, unknown>>;
  long_term_memory: Array<Record<string, unknown>>;
}

export interface RagQueryPayload {
  ok: boolean;
  query?: string;
  doc_count?: number;
  chunk_count?: number;
  message?: string;
  results: Array<{
    doc_id: string;
    title: string;
    source_type: string;
    page_or_section: string;
    year?: number | null;
    score: number;
    bm25_rank?: number | null;
    dense_rank?: number | null;
    matched_child_text: string;
    parent_text: string;
  }>;
}

export interface RemoteModelsPayload {
  ok: boolean;
  models: string[];
  count: number;
  url?: string;
  message?: string;
}

export interface ModelTestPayload {
  ok: boolean;
  model?: string;
  provider?: string;
  latency_ms?: number;
  reply?: string;
  usage?: Record<string, unknown>;
  message?: string;
}

export interface InputsPayload {
  ok: boolean;
  path?: string;
  raw?: string;
  data?: Record<string, unknown>;
  message?: string;
}

export interface ActionResult {
  ok: boolean;
  message?: string;
}

export interface FilePayload {
  ok: boolean;
  path?: string;
  content?: string;
  message?: string;
}

export interface LogsPayload {
  ok: boolean;
  mode: LogMode;
  items: Array<{
    time?: string;
    level?: string;
    message?: string;
    detail_line?: string;
    [key: string]: unknown;
  }>;
}

export interface EditableFilesPayload {
  ok: boolean;
  items: string[];
}

export interface BackendStatus {
  running: boolean;
  pid: number | null;
  message: string;
  workspace_root: string;
  python_path: string;
}

export interface ProjectsPayload {
  ok: boolean;
  items: string[];
  current: string;
  message?: string;
}

export interface ProjectOpenResult {
  ok: boolean;
  project_name?: string;
  project_root?: string;
  message?: string;
}

export interface ProjectTrashResult {
  ok: boolean;
  project_name?: string;
  active_project?: string;
  message?: string;
}

export interface ProjectFolderOpenResult {
  ok: boolean;
  project_name?: string;
  project_root?: string;
  message?: string;
}
