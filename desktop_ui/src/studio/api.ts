import {
  STUDIO_EVENT_TYPES,
  type AppSettings,
  type Attachment,
  type ContextPayload,
  type DocumentPayload,
  type MemoryPayload,
  type ModelRouting,
  type ModelRoutingPayload,
  type PaperMode,
  type RuntimeModelSettings,
  type Standard,
  type StandardMeta,
  type StudioEvent,
  type StudioWorkspacePayload,
  type TracesPayload,
  type WritingProfile,
} from "./types";

/** 可保存 / 切换的多套 API 配置。provider 只允许 DeepSeek 官方与 OpenAI 兼容两类。 */
export interface ModelProfile {
  id: string;
  name: string;
  provider: "deepseek" | "openai_compat";
  base_url: string;
  api_key_masked: string;
  lead_model: string;
  worker_model: string;
  fast_model?: string;
  updated_at: string;
}

function isTauriRuntime(): boolean {
  if (typeof window === "undefined") return false;
  const w = window as typeof window & { __TAURI_INTERNALS__?: unknown };
  return Boolean(w.__TAURI_INTERNALS__);
}

export const API_BASE_URL =
  typeof window !== "undefined" &&
  !isTauriRuntime() &&
  window.location.protocol.startsWith("http") &&
  window.location.port !== "1510" &&
  window.location.port !== "5173"
    ? window.location.origin
    : "http://127.0.0.1:18765";

async function reqJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers: { "Content-Type": "application/json", ...(init?.headers || {}) },
  });
  let data: unknown = null;
  try {
    data = await res.json();
  } catch {
    throw new Error(`HTTP ${res.status}`);
  }
  const payload = data as { ok?: boolean; message?: string };
  if (!res.ok || payload?.ok === false) {
    throw new Error(String(payload?.message || `HTTP ${res.status}`));
  }
  return data as T;
}

function postJSON<T>(path: string, body: unknown): Promise<T> {
  return reqJSON<T>(path, { method: "POST", body: JSON.stringify(body) });
}

function getJSON<T>(path: string): Promise<T> {
  return reqJSON<T>(path);
}

const q = (project: string) => `project=${encodeURIComponent(project)}`;

// ---------- workspace ----------

export function fetchWorkspace(project?: string): Promise<StudioWorkspacePayload> {
  return getJSON(`/api/v3/workspace${project ? `?${q(project)}` : ""}`);
}

export function openStudioProject(projectName: string) {
  return postJSON<{ ok: boolean; project_name: string }>(`/api/project/open`, { project_name: projectName });
}

export function trashStudioProject(projectName: string) {
  return postJSON<{ ok: boolean; message?: string }>(`/api/project/trash`, { project_name: projectName });
}

export function openProjectFolder(projectName: string) {
  return postJSON<{ ok: boolean; message?: string }>(`/api/project/open-folder`, { project_name: projectName });
}

// ---------- chat / run ----------

export function sendChatTurn(
  project: string,
  message: string,
  runtime: RuntimeModelSettings,
  mode: "steer" | "queue" | "interrupt" = "queue",
  attachmentIds: string[] = [],
) {
  return postJSON<{ ok: boolean; started?: boolean; queued?: boolean; mode?: string }>(`/api/v3/chat`, {
    project,
    message,
    runtime,
    mode,
    attachment_ids: attachmentIds,
  });
}

/** 轮级重试：丢弃最后一条 assistant 回复，用同一条 user 输入重跑。 */
export function retryLastTurn(project: string, runtime: RuntimeModelSettings) {
  return postJSON<{ ok: boolean; retried: boolean; message?: string }>(`/api/v3/chat/retry`, { project, runtime });
}

export function clearChatHistory(project: string) {
  return postJSON(`/api/v3/chat/clear`, { project });
}

export function cancelStudioRun(project: string) {
  return postJSON(`/api/v3/run/cancel`, { project });
}

export function setPaperMode(project: string, mode: PaperMode) {
  return postJSON(`/api/v3/mode`, { project, mode });
}

// ---------- profile / materials / sections ----------

export function saveWritingProfile(project: string, scope: "global" | "project", profile: WritingProfile) {
  return postJSON(`/api/v3/profile`, { project, scope, profile });
}

export function saveMaterials(project: string, title: string, raw_materials: string) {
  return postJSON(`/api/v3/materials`, { project, title, raw_materials });
}

export function saveSectionEdit(project: string, section_id: string, title: string, content: string) {
  return postJSON(`/api/v3/section/save`, { project, section_id, title, content });
}

export function runSectionCopilot(
  project: string,
  section_id: string,
  selected_quote: string,
  instruction: string,
  runtime: RuntimeModelSettings,
  review_comment_id = "",
  rebuttal_reply = "",
) {
  return postJSON(`/api/v3/section/copilot`, {
    project,
    section_id,
    selected_quote,
    instruction,
    review_comment_id,
    rebuttal_reply,
    runtime,
  });
}

export function decidePatch(project: string, patch_id: string, decision: "accept" | "reject") {
  return postJSON(`/api/v3/patch/decide`, { project, patch_id, decision });
}

export function triggerStudioAction(
  project: string,
  action: "deep_research" | "draft_all" | "peer_review" | "audit" | "figure",
  params: Record<string, unknown>,
  runtime: RuntimeModelSettings,
) {
  return postJSON(`/api/v3/action`, { project, action, params, runtime });
}

export function addManualPaper(
  project: string,
  paper: { title: string; authors: string; year: number; abstract: string; url: string },
) {
  return postJSON(`/api/v3/paper/add`, { project, ...paper });
}

// ---------- memory / context / traces ----------

export function fetchMemory(project: string): Promise<MemoryPayload> {
  return getJSON(`/api/v3/memory?${q(project)}`);
}

export function saveMemoryRule(
  project: string,
  rule_text: string,
  category: string,
  topic_key: string,
  confirmed = true,
  scope: "global" | "project" = "project",
) {
  return postJSON<{ ok: boolean; rule?: unknown; message?: string }>(`/api/v3/memory/rule`, {
    project,
    rule_text,
    category,
    topic_key,
    confirmed,
    scope,
  });
}

export function deleteMemoryRule(project: string, rule_id: string) {
  return postJSON<{ ok: boolean; message?: string }>(`/api/v3/memory/delete`, { project, rule_id });
}

export function fetchContext(project: string): Promise<ContextPayload> {
  return getJSON(`/api/v3/context?${q(project)}`);
}

export function fetchTraces(project: string, traceId = "", limit = 200): Promise<TracesPayload> {
  const parts = [q(project), `limit=${limit}`];
  if (traceId) parts.push(`trace_id=${encodeURIComponent(traceId)}`);
  return getJSON(`/api/v3/traces?${parts.join("&")}`);
}

export function verifyCitations(project: string) {
  return postJSON<{ ok: boolean; reports: unknown[] }>(`/api/v3/citations/verify`, { project });
}

// ---------- models / export ----------

export function listRemoteModels(runtime: RuntimeModelSettings) {
  return postJSON<{ ok: boolean; models: string[]; message?: string }>(`/api/models/list`, runtime);
}

export function testModelConn(runtime: RuntimeModelSettings) {
  return postJSON<{ ok: boolean; message?: string }>(`/api/models/test`, runtime);
}

// ---------- 模型路由（规划 / 执行双模型分工） ----------

/** 读取当前项目的双模型路由、Provider 配置与用量统计。 */
export function fetchModelRouting(project: string): Promise<ModelRoutingPayload> {
  return getJSON(`/api/v3/model-routing?${q(project)}`);
}

/** 保存双模型路由；model_api_key 留空表示沿用已保存的 Key。 */
export function saveModelRouting(
  project: string,
  body: {
    model_provider: string;
    base_url: string;
    model_api_key?: string;
    lead_model: string;
    worker_model: string;
    fast_model?: string;
  },
): Promise<{ ok: boolean }> {
  return postJSON<{ ok: boolean }>(`/api/v3/model-routing`, { project, ...body });
}

/**
 * 拉取远端可用模型列表。
 * 后端约定失败时也返回 HTTP 200 + `{ok:false,message}`，这里统一收敛为返回值而不是抛错，
 * 方便弹层内直接展示红色错误文案。
 */
export async function fetchRemoteModels(
  project: string,
): Promise<{ ok: boolean; models: string[]; message?: string }> {
  try {
    const res = await getJSON<{ ok?: boolean; models?: string[]; message?: string }>(
      `/api/v3/models?${q(project)}`,
    );
    return { ok: res.ok !== false, models: res.models || [], message: res.message };
  } catch (e) {
    return { ok: false, models: [], message: e instanceof Error ? e.message : String(e) };
  }
}

// ---------- 多套 API 配置（model profiles） ----------

/** 读取全部已保存配置与当前激活项。 */
export function fetchModelProfiles(): Promise<{ ok: boolean; active_id?: string; profiles: ModelProfile[] }> {
  return getJSON(`/api/v3/model-profiles`);
}

/** 新建或更新一套配置；api_key 留空表示沿用已保存的密钥。 */
export function saveModelProfile(body: {
  id?: string;
  name: string;
  provider: string;
  base_url: string;
  api_key?: string;
  lead_model: string;
  worker_model: string;
  fast_model?: string;
}): Promise<{ ok: boolean; profiles: ModelProfile[]; message?: string }> {
  return postJSON(`/api/v3/model-profiles`, body);
}

export function deleteModelProfile(id: string): Promise<{ ok: boolean; profiles: ModelProfile[] }> {
  return postJSON(`/api/v3/model-profiles/delete`, { id });
}

/** 把某套配置应用到项目：后端写入项目 inputs.json 并返回新的生效路由。 */
export function activateModelProfile(
  id: string,
  project: string,
): Promise<{ ok: boolean; active_id?: string; routing?: ModelRouting; message?: string }> {
  return postJSON(`/api/v3/model-profiles/activate`, { id, project });
}

export function exportDownloadUrl(project: string, format: string, template = "ieee"): string {
  return `${API_BASE_URL}/api/v3/export/download?project=${encodeURIComponent(project)}&format=${encodeURIComponent(
    format,
  )}&template=${encodeURIComponent(template)}`;
}

// ---------- SSE ----------

export function connectStudioStream(project: string, onEvent: (ev: StudioEvent) => void): () => void {
  const es = new EventSource(`${API_BASE_URL}/api/v3/stream?${q(project)}`);
  const handler = (e: Event) => {
    try {
      onEvent(JSON.parse((e as MessageEvent).data) as StudioEvent);
    } catch {
      /* ignore malformed frames */
    }
  };
  for (const name of STUDIO_EVENT_TYPES) es.addEventListener(name, handler);
  return () => es.close();
}

// ---------- v4：附件 / 文档树 / 设置 / 写作规范 ----------

export function fetchSettings(): Promise<{ ok: boolean; settings: AppSettings }> {
  return getJSON(`/api/v4/settings`);
}

export function saveSettings(patch: Partial<AppSettings>): Promise<{ ok: boolean; settings: AppSettings }> {
  return postJSON(`/api/v4/settings`, { settings: patch });
}

export function fetchAttachments(project: string): Promise<{ ok: boolean; attachments: Attachment[] }> {
  return getJSON(`/api/v4/attachments?${q(project)}`);
}

export function uploadAttachment(
  project: string,
  name: string,
  dataBase64: string,
): Promise<{ ok: boolean; attachment: Attachment; message?: string }> {
  return postJSON(`/api/v4/attachments/upload`, { project, name, data_base64: dataBase64 });
}

export function describeAttachment(
  project: string,
  attachmentId: string,
): Promise<{ ok: boolean; attachment: Attachment; message?: string }> {
  return postJSON(`/api/v4/attachments/describe`, { project, attachment_id: attachmentId });
}

export function deleteAttachment(project: string, attachmentId: string): Promise<{ ok: boolean }> {
  return postJSON(`/api/v4/attachments/delete`, { project, attachment_id: attachmentId });
}

export function setActiveAttachments(project: string, ids: string[]): Promise<{ ok: boolean; active: string[] }> {
  return postJSON(`/api/v4/attachments/active`, { project, attachment_ids: ids });
}

/**
 * v3.3：手动编辑附件的「定位描述 / 摘要 / 标签」。
 * 后端 /api/v4/attachments/update 支持 summary / tags / locator_summary / use_for / locators。
 */
export function updateAttachmentMeta(
  project: string,
  id: string,
  patch: { summary?: string; locatorSummary?: string; tags?: string[]; useFor?: string[] },
): Promise<{ ok: boolean; attachment?: Attachment; message?: string }> {
  const body: Record<string, unknown> = { project, attachment_id: id };
  if (patch.summary !== undefined) body.summary = patch.summary;
  if (patch.locatorSummary !== undefined) body.locator_summary = patch.locatorSummary;
  if (patch.tags !== undefined) body.tags = patch.tags;
  if (patch.useFor !== undefined) body.use_for = patch.useFor;
  return postJSON(`/api/v4/attachments/update`, body);
}

/**
 * v3.3：读取附件正文（用于详情里的「正文预览」）。
 * 后端 /api/v4/attachments/text 返回 content（默认 6000 字，可传 max_chars）。
 */
export async function fetchAttachmentText(
  project: string,
  id: string,
  maxChars = 800,
): Promise<{ ok: boolean; text: string; chars?: number; truncated?: boolean; message?: string }> {
  try {
    const res = await getJSON<{
      ok?: boolean;
      content?: string;
      chars?: number;
      truncated?: boolean;
      message?: string;
    }>(
      `/api/v4/attachments/text?${q(project)}&attachment_id=${encodeURIComponent(id)}&max_chars=${maxChars}`,
    );
    return {
      ok: res.ok !== false,
      text: res.content || "",
      chars: res.chars,
      truncated: res.truncated,
      message: res.message,
    };
  } catch (e) {
    return { ok: false, text: "", message: e instanceof Error ? e.message : String(e) };
  }
}

export function fetchDocument(project: string): Promise<{ ok: boolean } & DocumentPayload> {
  return getJSON(`/api/v4/document?${q(project)}`);
}

export function saveDocumentBlock(
  project: string,
  blockId: string,
  content: string,
): Promise<{ ok: boolean; blocks: DocumentPayload["blocks"]; stats: DocumentPayload["stats"] }> {
  return postJSON(`/api/v4/document/block`, { project, block_id: blockId, content });
}

export function insertDocumentHeading(
  project: string,
  afterBlockId: string,
  title: string,
  level = 2,
): Promise<{ ok: boolean; block_id: string }> {
  return postJSON(`/api/v4/document/insert`, { project, after_block_id: afterBlockId, title, level });
}

export function saveDocumentSection(
  project: string,
  sectionId: string,
  content: string,
  title = "",
): Promise<{ ok: boolean }> {
  return postJSON(`/api/v4/document/section`, { project, section_id: sectionId, content, title });
}

export function addDocumentSection(project: string, title: string): Promise<{ ok: boolean; section_id: string }> {
  return postJSON(`/api/v4/document/section/add`, { project, title });
}

export function deleteDocumentBlock(project: string, blockId: string): Promise<{ ok: boolean }> {
  return postJSON(`/api/v4/document/delete`, { project, block_id: blockId });
}

export function detectDocumentStructure(
  project: string,
  apply: boolean,
): Promise<{ ok: boolean; sections: Array<{ title: string; intent: string }>; applied?: boolean; message?: string }> {
  return postJSON(`/api/v4/document/structure`, { project, apply });
}

export function writeDocument(
  project: string,
  goal: string,
  targets: string[] = [],
  attachmentIds: string[] = [],
  runtime?: RuntimeModelSettings,
): Promise<{ ok: boolean; started?: boolean }> {
  return postJSON(`/api/v4/document/write`, { project, goal, targets, attachment_ids: attachmentIds, runtime });
}

export function fetchStandards(): Promise<{ ok: boolean; standards: Standard[]; count: number }> {
  return getJSON(`/api/v4/standards`);
}

export function saveStandard(body: {
  id?: string;
  name: string;
  category: string;
  content: string;
  enabled?: boolean;
}): Promise<{ ok: boolean; standard: Standard; standards: Standard[] }> {
  return postJSON(`/api/v4/standards/save`, body);
}

export function toggleStandard(id: string, enabled: boolean): Promise<{ ok: boolean; standards: Standard[] }> {
  return postJSON(`/api/v4/standards/toggle`, { id, enabled });
}

export function deleteStandard(id: string): Promise<{ ok: boolean; message?: string; standards: Standard[] }> {
  return postJSON(`/api/v4/standards/delete`, { id });
}

export function importStandard(body: {
  name: string;
  category: string;
  content: string;
}): Promise<{ ok: boolean; standard: Standard; standards: Standard[] }> {
  return postJSON(`/api/v4/standards/import`, body);
}

export type { AppSettings, Attachment, DocumentPayload, Standard, StandardMeta };
