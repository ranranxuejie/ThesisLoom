import {
  STUDIO_EVENT_TYPES,
  type AppSettings,
  type Attachment,
  type Blackboard,
  type ContextPayload,
  type DocumentPayload,
  type FigureAsset,
  type LibraryPaper,
  type ManuscriptAnnotation,
  type MemoryPayload,
  type ModelRouting,
  type ModelRoutingPayload,
  type PaperMetadata,
  type PaperMode,
  type ProjectPreset,
  type RuntimeModelSettings,
  type Standard,
  type StandardMeta,
  type StudioEvent,
  type StudioWorkspacePayload,
  type TracesPayload,
  type TranslationMirror,
  type VenueTemplate,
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
  reviewer_model?: string;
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

export function openStudioProject(projectName: string, preset?: ProjectPreset) {
  return postJSON<{ ok: boolean; project_name: string }>(`/api/project/open`, {
    project_name: projectName,
    ...(preset ? { preset } : {}),
  });
}

export function trashStudioProject(projectName: string) {
  return postJSON<{ ok: boolean; message?: string }>(`/api/project/trash`, { project_name: projectName });
}

export function copyDemoProject(sourceProject: string, newName: string) {
  return postJSON<{ ok: boolean; project_name?: string; message?: string }>(`/api/project/copy`, {
    source_project: sourceProject,
    new_name: newName,
  });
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
  meetingParticipants: MeetingParticipantPayload[] = [],
) {
  return postJSON<{ ok: boolean; started?: boolean; queued?: boolean; mode?: string }>(`/api/v3/chat`, {
    project,
    message,
    runtime,
    mode,
    attachment_ids: attachmentIds,
    ...(meetingParticipants.length > 0 ? { meeting_participants: meetingParticipants } : {}),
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

export function decidePatch(
  project: string,
  patch_id: string,
  decision: "accept" | "reject",
): Promise<{ ok: boolean; blackboard?: Blackboard; message?: string }> {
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
  paper: { title: string; authors: string; year: number; abstract: string; url: string; cite_key?: string },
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
    reviewer_model?: string;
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
  opts?: { baseUrl?: string; apiKey?: string; refresh?: boolean },
): Promise<{ ok: boolean; models: string[]; cached?: boolean; message?: string }> {
  try {
    const res = await postJSON<{ ok?: boolean; models?: string[]; cached?: boolean; message?: string }>(
      `/api/v3/models`,
      {
        project,
        ...(opts?.baseUrl ? { base_url: opts.baseUrl } : {}),
        ...(opts?.apiKey ? { api_key: opts.apiKey } : {}),
        ...(opts?.refresh ? { refresh: true } : {}),
      },
    );
    return { ok: res.ok !== false, models: res.models || [], cached: res.cached, message: res.message };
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
  reviewer_model?: string;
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
  onProgress?: (pct: number) => void,
): Promise<{ ok: boolean; attachment: Attachment; message?: string }> {
  if (!onProgress || typeof XMLHttpRequest === "undefined") {
    return postJSON(`/api/v4/attachments/upload`, { project, name, data_base64: dataBase64 });
  }
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `${API_BASE_URL}/api/v4/attachments/upload`, true);
    xhr.setRequestHeader("Content-Type", "application/json");
    xhr.upload.onprogress = (ev) => {
      if (ev.lengthComputable && ev.total > 0) {
        onProgress(Math.min(99, Math.max(1, Math.round((ev.loaded / ev.total) * 100))));
      }
    };
    xhr.onload = () => {
      try {
        const parsed = JSON.parse(xhr.responseText) as { ok?: boolean; attachment: Attachment; message?: string };
        if (xhr.status >= 200 && xhr.status < 300 && parsed.ok !== false) {
          onProgress(100);
          resolve(parsed as { ok: boolean; attachment: Attachment; message?: string });
        } else {
          reject(new Error(String(parsed?.message || `HTTP ${xhr.status}`)));
        }
      } catch {
        reject(new Error(`HTTP ${xhr.status}`));
      }
    };
    xhr.onerror = () => reject(new Error("网络异常，上传中断"));
    xhr.send(JSON.stringify({ project, name, data_base64: dataBase64 }));
  });
}

export function importAttachmentDir(
  project: string,
  path: string,
): Promise<{ ok: boolean; root?: string; imported?: number; skipped?: number; message?: string }> {
  return postJSON(`/api/v4/attachments/import-dir`, { project, path });
}

export function renameProject(
  oldName: string,
  newName: string,
): Promise<{ ok: boolean; old_name?: string; new_name?: string; message?: string }> {
  return postJSON(`/api/project/rename`, { old_name: oldName, new_name: newName });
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

// ---------- v4.5：元数据 / 动态期刊模板 / Python 科研制图 / 跨项目文献库 ----------

export function fetchPaperMetadata(project: string): Promise<{ ok: boolean; metadata: PaperMetadata }> {
  return getJSON(`/api/v4/metadata?${q(project)}`);
}

export function savePaperMetadata(project: string, metadata: PaperMetadata): Promise<{ ok: boolean; metadata: PaperMetadata }> {
  return postJSON(`/api/v4/metadata`, { project, metadata });
}

export function fetchVenueTemplates(
  project: string,
): Promise<{ ok: boolean; templates: VenueTemplate[]; selected_template_id: string }> {
  return getJSON(`/api/v4/templates?${q(project)}`);
}

export function buildVenueTemplate(
  project: string,
  venue_name: string,
  requirements: string,
  runtime?: RuntimeModelSettings,
  select_as_default = true,
): Promise<{ ok: boolean; template?: VenueTemplate; message?: string }> {
  return postJSON(`/api/v4/templates/build`, { project, venue_name, requirements, runtime, select_as_default });
}

export function venueTemplateRenderUrl(project: string, templateId: string, format: "html" | "tex" = "html"): string {
  return `${API_BASE_URL}/api/v4/templates/render?project=${encodeURIComponent(project)}&template_id=${encodeURIComponent(
    templateId,
  )}&format=${format}`;
}

export function generatePythonFigure(
  project: string,
  body: {
    figure_id?: string;
    title: string;
    caption?: string;
    section_id?: string;
    chart_type?: string;
    instruction?: string;
    code?: string;
    auto_embed?: boolean;
    runtime?: RuntimeModelSettings;
  },
): Promise<{ ok: boolean; figure?: FigureAsset; duration_ms?: number; message?: string; stderr?: string }> {
  return postJSON(`/api/v4/figures/generate`, { project, ...body });
}

export function fetchGlobalLibrary(query = ""): Promise<{ ok: boolean; papers: LibraryPaper[]; count: number }> {
  return getJSON(`/api/v4/library/papers${query ? `?q=${encodeURIComponent(query)}` : ""}`);
}

export function syncProjectToGlobalLibrary(project: string): Promise<{ ok: boolean; added: number; total: number }> {
  return postJSON(`/api/v4/library/sync`, { project });
}

export function importFromGlobalLibrary(project: string, cite_keys?: string[]): Promise<{ ok: boolean; imported: number }> {
  return postJSON(`/api/v4/library/import`, { project, cite_keys });
}

export function deleteGlobalLibraryPaper(cite_key: string): Promise<{ ok: boolean }> {
  return postJSON(`/api/v4/library/delete`, { cite_key });
}

export function extractPersonalStyle(
  project: string,
  sample_text: string,
  author_label: string,
  runtime?: RuntimeModelSettings,
  save_as_standard = true,
): Promise<{ ok: boolean; style_markdown?: string; standard?: Standard; message?: string }> {
  return postJSON(`/api/v4/library/extract-style`, { project, sample_text, author_label, runtime, save_as_standard });
}

// ---------- v4.6：全篇上下文感知英中对照翻译 & 交互式划词/光标批注 ----------

export function fetchTranslations(
  project: string,
): Promise<{ ok: boolean; translations?: Record<string, TranslationMirror>; stale_sections?: string[] }> {
  return getJSON(`/api/v4/translations?${q(project)}`);
}

export function translateManuscript(
  project: string,
  opts: { target_lang?: string; section_ids?: string[]; force?: boolean } = {},
  runtime?: RuntimeModelSettings,
): Promise<{ ok: boolean; started?: boolean; message?: string }> {
  return postJSON(`/api/v4/translate`, { project, target_lang: opts.target_lang || "zh", ...opts, runtime });
}

export function addManuscriptAnnotation(
  project: string,
  input: {
    section_id: string;
    section_title?: string;
    block_id?: string;
    anchor_kind: "selection" | "cursor";
    view_lang: "original" | "zh";
    selected_text?: string;
    context_before?: string;
    context_after?: string;
    comment: string;
  },
): Promise<{ ok: boolean; annotation?: ManuscriptAnnotation; message?: string }> {
  return postJSON(`/api/v4/annotations/add`, { project, ...input });
}

export function updateManuscriptAnnotation(
  project: string,
  annotation_id: string,
  patch: { comment?: string; status?: string },
): Promise<{ ok: boolean; annotation?: ManuscriptAnnotation }> {
  return postJSON(`/api/v4/annotations/update`, { project, annotation_id, ...patch });
}

export function deleteManuscriptAnnotation(project: string, annotation_id: string): Promise<{ ok: boolean }> {
  return postJSON(`/api/v4/annotations/delete`, { project, annotation_id });
}

export function processManuscriptAnnotations(
  project: string,
  annotation_ids: string[] = [],
  runtime?: RuntimeModelSettings,
): Promise<{ ok: boolean; started?: boolean; message?: string }> {
  return postJSON(`/api/v4/annotations/process`, { project, annotation_ids, runtime });
}

export function fetchManuscriptAnnotations(
  project: string,
): Promise<{ ok: boolean; project: string; annotations: ManuscriptAnnotation[] }> {
  return getJSON(`/api/v4/annotations?${q(project)}`);
}

// ---------- v4.7：公网多用户隔离与自带 API Key (BYOK) ----------

export function fetchAuthStatus(): Promise<{
  ok: boolean;
  public_mode: boolean;
  authenticated: boolean;
  username: string;
  is_admin?: boolean;
}> {
  return getJSON(`/api/auth/me`);
}

export function authLogin(username: string, password: string): Promise<{ ok: boolean; username: string; is_admin?: boolean }> {
  return postJSON(`/api/auth/login`, { username, password });
}

export function authRegister(username: string, password: string): Promise<{ ok: boolean; username: string; is_admin?: boolean }> {
  return postJSON(`/api/auth/register`, { username, password });
}

export interface AdminProjectRow {
  name: string;
  owner?: string;
  title?: string;
  word_count: number;
  section_count: number;
  updated_at?: string;
  origin?: string;
  readonly?: boolean;
  running?: boolean;
}

export interface AdminUserRow {
  username: string;
  created_at?: string;
  is_admin: boolean;
  projects: AdminProjectRow[];
}

export interface AdminOverview {
  ok: boolean;
  generated_at: string;
  viewer: string;
  users: AdminUserRow[];
  totals: { users: number; projects: number };
}

export function fetchAdminOverview(): Promise<AdminOverview> {
  return getJSON(`/api/admin/overview`);
}

export interface AdminFeedbackImage {
  name: string;
  file: string;
  mime: string;
  size: number;
  url?: string;
}

export interface AdminFeedbackItem {
  id: string;
  created_at: string;
  username?: string;
  is_admin?: boolean;
  text: string;
  project?: string;
  page?: string;
  images: AdminFeedbackImage[];
  status?: "pending" | "adopted" | string;
  adopted_at?: string;
  admin_note?: string;
}

export function submitFeedback(payload: {
  text: string;
  project?: string;
  page?: string;
  images: Array<{ name: string; data_base64: string }>;
}): Promise<{ ok: boolean; id: string; created_at: string }> {
  return postJSON(`/api/feedback`, payload);
}

export function fetchAdminFeedback(): Promise<{ ok: boolean; items: AdminFeedbackItem[] }> {
  return getJSON(`/api/admin/feedback`);
}

export function updateAdminFeedbackStatus(
  id: string,
  status: "adopted" | "pending",
  adminNote = "",
): Promise<{ ok: boolean; item: AdminFeedbackItem }> {
  return postJSON(`/api/admin/feedback/status`, { id, status, admin_note: adminNote });
}

export interface MeetingParticipantPayload {
  id: string;
  label: string;
  provider: string;
  base_url: string;
  api_key: string;
  model: string;
}

export function startModelMeeting(payload: {
  project: string;
  topic: string;
  participants: MeetingParticipantPayload[];
  rounds?: number;
  vote?: boolean;
  include_context?: boolean;
  runtime?: RuntimeModelSettings;
}): Promise<{ ok: boolean; started?: boolean; participants?: number; message?: string }> {
  return postJSON(`/api/v4/meeting/run`, payload);
}

export function authLogout(): Promise<{ ok: boolean }> {
  return postJSON(`/api/auth/logout`, {});
}

export function submitClarification(
  project: string,
  answers: Record<string, { selected: string[]; custom: string }>,
  runtime?: RuntimeModelSettings,
): Promise<{ ok: boolean; venue?: string; template_status?: string; message?: string }> {
  return postJSON(`/api/v4/clarification/submit`, { project, answers, runtime });
}

export function skipClarification(
  project: string,
  runtime?: RuntimeModelSettings,
): Promise<{ ok: boolean; skipped?: boolean; message?: string }> {
  return postJSON(`/api/v4/clarification/skip`, { project, runtime });
}


export type { AppSettings, Attachment, DocumentPayload, LibraryPaper, ManuscriptAnnotation, PaperMetadata, Standard, StandardMeta, TranslationMirror, VenueTemplate };
