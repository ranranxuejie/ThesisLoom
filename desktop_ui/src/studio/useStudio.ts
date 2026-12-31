import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  addDocumentSection,
  cancelStudioRun,
  clearChatHistory,
  connectStudioStream,
  copyDemoProject as apiCopyDemoProject,
  deleteAttachment as apiDeleteAttachment,
  deleteDocumentBlock,
  deleteStandard as apiDeleteStandard,
  describeAttachment as apiDescribeAttachment,
  decidePatch as apiDecidePatch,
  deleteMemoryRule,
  detectDocumentStructure,
  fetchAttachments,
  fetchDocument,
  fetchManuscriptAnnotations,
  fetchMemory,
  fetchSettings,
  fetchStandards,
  fetchTraces,
  fetchWorkspace,
  importStandard as apiImportStandard,
  insertDocumentHeading,
  openStudioProject,
  retryLastTurn,
  saveDocumentBlock,
  saveDocumentSection,
  saveMemoryRule,
  saveSettings as apiSaveSettings,
  saveStandard as apiSaveStandard,
  sendChatTurn,
  setActiveAttachments as apiSetActiveAttachments,
  setPaperMode,
  toggleStandard as apiToggleStandard,
  trashStudioProject,
  triggerStudioAction,
  uploadAttachment,
  writeDocument as apiWriteDocument,
} from "./api";
import { collectMeetingCandidates, resolveParticipantPayload } from "./meetingPool";
import { computeReadiness } from "./readiness";
import type {
  AppSettings,
  Attachment,
  BoardTask,
  ConsoleTab,
  ContextMetrics,
  DocumentPayload,
  EpisodicEntry,
  HarnessStats,
  InboxMessage,
  InboxMode,
  MemoryRule,
  PaperMode,
  PlanStep,
  ProjectPreset,
  ProjectSummary,
  RuntimeModelSettings,
  SectionHandoff,
  Standard,
  StudioEvent,
  StudioView,
  StudioWorkspacePayload,
  SubagentState,
  ToolCallRecord,
  TracesPayload,
} from "./types";
import { readLastProject, readProjectFromUrl, readViewFromUrl, writeUrlState } from "./urlState";
import type { StudioActions, StudioDerived, StreamingState } from "./contract";

const EMPTY_CONTEXT: ContextMetrics = {
  estimated_tokens: 0,
  budget_tokens: 24000,
  utilization_pct: 0,
  compaction_count: 0,
  saved_tokens: 0,
  pinned_tokens: 0,
  offloaded_artifacts: 0,
  indexed_chunks: 0,
  memory_rules: 0,
  retrieved_chunks: 0,
};

const EMPTY_HARNESS: HarnessStats = {
  total_retries: 0,
  loop_interceptions: 0,
  circuit_trips: 0,
  total_tool_calls: 0,
  steps_taken: 0,
  tokens_used: 0,
  cost_usd: 0,
};

const EMPTY_STREAM: StreamingState = { text: "", thinking: "", activity: "" };

const DEFAULT_SETTINGS: AppSettings = {
  context_window_tokens: 1_000_000,
  max_output_tokens: 65_536,
  compaction_ratio: 0.78,
  retain_turns: 12,
  attachment_tokens: 120_000,
  standards_tokens: 32_000,
  max_agent_steps: 64,
  max_tool_retries: 3,
  max_llm_retries: 3,
  max_wall_time_sec: 3600,
  max_run_cost_usd: 50,
  max_run_tokens: 4_000_000,
  concurrency: 4,
  temperature: 0.3,
  thinking_depth: "medium",
  request_timeout: 300,
  font_scale: 1.05,
  theme: "mono-dark",
  auto_remember: true,
  memory_inject_limit: 24,
  episodic_inject_top_n: 6,
};

function upsertById<T extends { id: string }>(list: T[], item: T): T[] {
  const idx = list.findIndex((x) => x.id === item.id);
  if (idx < 0) return [...list, item];
  const next = list.slice();
  next[idx] = { ...next[idx], ...item };
  return next;
}

function previewMode(): boolean {
  if (typeof window === "undefined") return false;
  return new URLSearchParams(window.location.search).get("preview") === "1";
}

export function useStudio(runtime: RuntimeModelSettings, onToast: (msg: string) => void) {
  const isPreview = useMemo(previewMode, []);
  const [ws, setWs] = useState<StudioWorkspacePayload | null>(null);
  const [project, setProject] = useState("");
  const [running, setRunning] = useState(false);
  const [streaming, setStreaming] = useState<StreamingState>(EMPTY_STREAM);
  const [liveToolCalls, setLiveToolCalls] = useState<ToolCallRecord[]>([]);
  const [plan, setPlan] = useState<PlanStep[]>([]);
  const [subagents, setSubagents] = useState<SubagentState[]>([]);
  const [context, setContext] = useState<ContextMetrics>(EMPTY_CONTEXT);
  const [harness, setHarness] = useState<HarnessStats>(EMPTY_HARNESS);
  const [memory, setMemory] = useState<MemoryRule[]>([]);
  const [episodic, setEpisodic] = useState<EpisodicEntry[]>([]);
  const [board, setBoard] = useState<BoardTask[]>([]);
  const [inbox, setInbox] = useState<InboxMessage[]>([]);
  const [handoffs, setHandoffs] = useState<Record<string, SectionHandoff>>({});
  const [traces, setTraces] = useState<TracesPayload | null>(null);
  const [events, setEvents] = useState<StudioEvent[]>([]);
  const [activeView, setView] = useState<StudioView>(() => readViewFromUrl());
  const [consoleTab, setConsoleTab] = useState<ConsoleTab>("plan");
  const [error, setError] = useState("");
  // v4：全局设置 / 附件库 / 文档树 / 写作规范
  const [settings, setSettings] = useState<AppSettings>(DEFAULT_SETTINGS);
  const [attachments, setAttachments] = useState<Attachment[]>([]);
  const [activeAttachments, setActiveAttachments] = useState<string[]>([]);
  const [document, setDocument] = useState<DocumentPayload | null>(null);
  const [standards, setStandards] = useState<Standard[]>([]);
  const [uploading, setUploading] = useState<string[]>([]);
  const [uploadProgress, setUploadProgress] = useState<Record<string, number>>({});
  const [busyProject, setBusyProject] = useState<{ action: "open" | "create" | "copy" | "delete"; name: string } | null>(null);
  const [loadingWorkspace, setLoadingWorkspace] = useState(false);
  const runtimeRef = useRef(runtime);
  runtimeRef.current = runtime;
  const projectRef = useRef(project);
  projectRef.current = project;
  const wsRef = useRef<StudioWorkspacePayload | null>(ws);
  wsRef.current = ws;
  const runningRef = useRef(running);
  runningRef.current = running;

  const applyWorkspace = useCallback((data: StudioWorkspacePayload) => {
    // 兼容后端历史返回的 string[] 项目列表
    const projects = ((data.projects || []) as unknown[]).map((p) =>
      typeof p === "string" ? { name: p } : (p as ProjectSummary),
    );
    setWs({ ...data, projects });
    setProject(data.project);
    const bb = data.blackboard;
    setPlan(bb.plan || []);
    setSubagents(bb.subagents || []);
    setContext(bb.context_state || EMPTY_CONTEXT);
    setHarness(bb.harness_stats || EMPTY_HARNESS);
    setMemory(data.long_term_memory || []);
    setEpisodic(bb.episodic_memory || []);
    setBoard(bb.board || []);
    setInbox(bb.inbox || []);
    setHandoffs(bb.handoffs || {});
    if (data.settings) setSettings({ ...DEFAULT_SETTINGS, ...data.settings });
    if (data.attachments) setAttachments(data.attachments);
    setActiveAttachments(bb.active_attachments || []);
    if (data.document) setDocument(data.document);
  }, []);

  const refreshDocument = useCallback(async () => {
    if (isPreview) return;
    try {
      const doc = await fetchDocument(projectRef.current);
      setDocument({ title: doc.title, blocks: doc.blocks || [], stats: doc.stats });
    } catch {
      /* 文档树刷新失败不打断主流程 */
    }
  }, [isPreview]);

  const refreshAttachments = useCallback(async () => {
    if (isPreview) return;
    try {
      const res = await fetchAttachments(projectRef.current);
      setAttachments(res.attachments || []);
    } catch {
      /* ignore */
    }
  }, [isPreview]);

  const loadStandards = useCallback(async () => {
    if (isPreview) return;
    try {
      const res = await fetchStandards();
      setStandards(res.standards || []);
    } catch {
      /* ignore */
    }
  }, [isPreview]);

  const refresh = useCallback(
    async (targetProject?: string) => {
      if (isPreview) return;
      try {
        let target = targetProject ?? projectRef.current;
        if (!target && targetProject === undefined) {
          target = readProjectFromUrl() || readLastProject();
        }
        const data = await fetchWorkspace(target);
        applyWorkspace(data);
        setError("");
      } catch (e) {
        setError(String(e));
        onToast("加载工作区失败: " + String(e));
      }
    },
    [applyWorkspace, isPreview, onToast],
  );

  const refreshAnnotations = useCallback(async () => {
    if (isPreview) return;
    try {
      const res = await fetchManuscriptAnnotations(projectRef.current);
      setWs((prev) =>
        prev
          ? {
              ...prev,
              blackboard: {
                ...prev.blackboard,
                annotations: res.annotations || [],
              },
            }
          : prev,
      );
    } catch {
      /* 批注轻量刷新失败不打断主流程；SSE 后续事件会再次触发 */
    }
  }, [isPreview]);

  // 首次加载 / 预览 fixture
  useEffect(() => {
    let alive = true;
    if (isPreview) {
      import("./devFixture").then((m) => {
        if (!alive) return;
        applyWorkspace(m.previewWorkspace);
        setPlan(m.previewWorkspace.blackboard.plan || []);
        setSubagents(m.previewWorkspace.blackboard.subagents || []);
        setMemory(m.previewWorkspace.long_term_memory || []);
        setEpisodic(m.previewWorkspace.blackboard.episodic_memory || []);
        setTraces(m.previewTraces);
        const fx = m as unknown as {
          previewAttachments?: Attachment[];
          previewDocument?: DocumentPayload;
          previewStandards?: Standard[];
        };
        if (fx.previewAttachments) setAttachments(fx.previewAttachments);
        if (fx.previewDocument) setDocument(fx.previewDocument);
        if (fx.previewStandards) setStandards(fx.previewStandards);
      });
      return () => {
        alive = false;
      };
    }
    void refresh();
    void loadStandards();
    void fetchSettings()
      .then((res) => {
        if (alive && res.settings) setSettings({ ...DEFAULT_SETTINGS, ...res.settings });
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // 当前项目与视图是同一个可分享状态：写入 URL，同时记住最近项目用于空 URL 回退。
  useEffect(() => {
    if (isPreview || !project) return;
    writeUrlState(project, activeView);
  }, [project, activeView, isPreview]);

  // SSE
  useEffect(() => {
    if (isPreview || !ws?.project) return;
    const stop = connectStudioStream(ws.project, (ev) => {
      setEvents((prev) => [...prev.slice(-299), ev]);
      const d = (ev.data || {}) as Record<string, any>;
      switch (ev.type) {
        case "turn_started":
          setRunning(true);
          setStreaming((s) => ({
            ...s,
            text: "",
            thinking: "",
            activity: String(d.activity || "正在理解需求并规划…"),
            pendingUser: s.pendingUser || String(ev.message || ""),
            startedAt: s.startedAt || Date.now(),
            lastEventAt: Date.now(),
          }));
          setLiveToolCalls([]);
          break;
        case "chat_started":
          setRunning(true);
          setStreaming((s) => ({
            ...s,
            text: "",
            thinking: "",
            activity: "正在规划与检索…",
            startedAt: s.startedAt || Date.now(),
            lastEventAt: Date.now(),
          }));
          setLiveToolCalls([]);
          break;
        case "chat_delta":
        case "text_delta":
          setStreaming((s) => ({ ...s, text: s.text + String(d.delta || ""), activity: "", lastEventAt: Date.now() }));
          break;
        case "thinking":
        case "thinking_delta":
          setStreaming((s) => ({
            ...s,
            thinking: s.thinking + String(d.delta || ""),
            activity: s.activity || "模型正在思考…",
            lastEventAt: Date.now(),
          }));
          break;
        case "tool_call_started": {
          const rec: ToolCallRecord = {
            id: String(d.call_id || ev.id),
            tool: String(d.tool || ev.message || "tool"),
            args_preview: String(d.args_preview || ""),
            status: "running",
            duration_ms: 0,
            retries: 0,
            output_preview: "",
            started_at: ev.timestamp,
          };
          setLiveToolCalls((prev) => upsertById(prev, rec));
          setStreaming((s) => ({ ...s, activity: `调用 ${rec.tool}`, lastEventAt: Date.now() }));
          break;
        }
        case "tool_call_finished": {
          const id = String(d.call_id || "");
          setLiveToolCalls((prev) =>
            prev.map((c) =>
              c.id === id
                ? {
                    ...c,
                    status: (d.status as ToolCallRecord["status"]) || "done",
                    duration_ms: Number(d.duration_ms || 0),
                    retries: Number(d.retries || 0),
                    output_preview: String(d.output_preview || ""),
                    artifact_ref: d.artifact_ref ? String(d.artifact_ref) : undefined,
                    error: d.error ? String(d.error) : undefined,
                  }
                : c,
            ),
          );
          setStreaming((s) => ({ ...s, activity: "", lastEventAt: Date.now() }));
          break;
        }
        case "tool_call":
          setStreaming((s) => ({ ...s, activity: String(ev.message || "执行中…"), lastEventAt: Date.now() }));
          break;
        case "retry":
          setHarness((h) => ({ ...h, total_retries: h.total_retries + 1 }));
          setStreaming((s) => ({
            ...s,
            activity: `重试 ${String(d.scope || "llm")} (第 ${String(d.attempt || 1)} 次)`,
            lastEventAt: Date.now(),
          }));
          break;
        case "plan_update":
          if (Array.isArray(d.plan)) setPlan(d.plan as PlanStep[]);
          setStreaming((s) => (s.startedAt ? { ...s, lastEventAt: Date.now() } : s));
          break;
        case "subagent_update":
          if (d.subagent) setSubagents((prev) => upsertById(prev, d.subagent as SubagentState));
          setStreaming((s) => (s.startedAt ? { ...s, lastEventAt: Date.now() } : s));
          break;
        case "context_update":
          if (d.context) setContext(d.context as ContextMetrics);
          if (d.harness) setHarness(d.harness as HarnessStats);
          break;
        case "compaction":
          setContext((c) => ({
            ...c,
            compaction_count: c.compaction_count + 1,
            saved_tokens: c.saved_tokens + Number(d.saved_tokens || 0),
            compacted_summary: String(d.summary || c.compacted_summary || ""),
          }));
          break;
        case "retrieval":
          setContext((c) => ({ ...c, retrieved_chunks: Number(d.count || c.retrieved_chunks) }));
          break;
        case "memory_updated":
          if (Array.isArray(d.episodic)) setEpisodic(d.episodic as EpisodicEntry[]);
          if (Array.isArray(d.rules)) setMemory(d.rules as MemoryRule[]);
          break;
        case "clarification_required":
          void refresh(projectRef.current);
          break;
        case "board_update":
          if (Array.isArray(d.board)) setBoard(d.board as BoardTask[]);
          break;
        case "inbox_update":
          if (Array.isArray(d.inbox)) setInbox(d.inbox as InboxMessage[]);
          break;
        case "handoff_update":
          if (d.handoffs && typeof d.handoffs === "object") {
            setHandoffs(d.handoffs as Record<string, SectionHandoff>);
          }
          break;
        case "worker_status":
        case "task_update":
          setStreaming((s) => ({
            ...s,
            activity: String(ev.message || s.activity || "执行中…"),
            lastEventAt: Date.now(),
          }));
          break;
        case "chat_done":
        case "chat_error":
        case "turn_done":
        case "run_cancelled":
          setRunning(false);
          setStreaming(EMPTY_STREAM);
          setStreaming({ ...EMPTY_STREAM });
          void refresh(projectRef.current);
          break;
        case "patch_proposed":
        case "review_done":
        case "figure_created":
        case "audit_done":
        case "profile_updated":
        case "mode_changed":
        case "translation_done":
          void refresh(projectRef.current);
          break;
        case "patch_decided":
          // decidePatch 已用接口返回的 blackboard 即时更新；这里只补轻量数据，避免整工作区重载。
          void refreshAnnotations();
          void refreshDocument();
          break;
        case "annotations_updated":
          void refreshAnnotations();
          break;
        case "translation_progress":
          if (ev.message) setStreaming((s) => ({ ...s, activity: ev.message || s.activity }));
          break;
        case "document_updated":
        case "document_block":
        case "outline_proposed":
          void refreshDocument();
          break;
        case "attachments_updated":
        case "attachment_described":
          void refreshAttachments();
          break;
        case "standards_updated":
          void loadStandards();
          break;
        case "writer_progress":
          setStreaming((s) => ({ ...s, activity: String(ev.message || "正在写作…") }));
          break;
        default:
          break;
      }
    });
    return stop;
  }, [ws?.project, isPreview, refresh, refreshDocument, refreshAttachments, loadStandards]);

  const actions: StudioActions = useMemo(
    () => ({
      refresh,
      refreshAnnotations,
      async sendChat(text: string, mode: InboxMode = "queue", attachmentIds: string[] = []) {
        const msg = text.trim();
        if (!msg) return;
        if (isPreview) {
          onToast("预览模式：已模拟发送");
          return;
        }
        const ready = computeReadiness(wsRef.current, runtimeRef.current);
        if (!ready.send.ready) {
          onToast(ready.send.reason || "当前无法发送");
          return;
        }
        // 附件选择先落到项目，保证本轮上下文与 UI 一致
        try {
          if (attachmentIds.length > 0) {
            const res = await apiSetActiveAttachments(projectRef.current, attachmentIds);
            setActiveAttachments(res.active || attachmentIds);
          }
        } catch {
          /* 附件写入失败不阻塞发送 */
        }
        const meetingParticipants = collectMeetingCandidates(runtimeRef.current)
          .map((c) => resolveParticipantPayload(c, runtimeRef.current))
          .filter((p) => Boolean(p.model && (p.base_url || p.provider)));
        // 运行中：入队而不是抢跑（steer 下一步生效 / queue 下一轮 / interrupt 打断）
        if (runningRef.current) {
          try {
            const res = await sendChatTurn(
              projectRef.current,
              msg,
              runtimeRef.current,
              mode,
              attachmentIds,
              meetingParticipants,
            );
            onToast(
              res.queued
                ? mode === "steer"
                  ? "插话已排队：将在下一步生效"
                  : mode === "interrupt"
                    ? "已打断当前运行，插话作为下一轮输入"
                    : "已排队：将在本轮结束后作为下一轮输入"
                : "已发送",
            );
          } catch (e) {
            onToast(String(e));
          }
          return;
        }
        setRunning(true);
        setStreaming({ text: "", thinking: "", activity: "正在提交…", pendingUser: msg, startedAt: Date.now() });
        setLiveToolCalls([]);
        try {
          await sendChatTurn(
            projectRef.current,
            msg,
            runtimeRef.current,
            mode,
            attachmentIds,
            meetingParticipants,
          );
        } catch (e) {
          setRunning(false);
          setStreaming(EMPTY_STREAM);
          onToast(String(e));
        }
      },
      async retryLast() {
        if (isPreview) return onToast("预览模式：已模拟重试");
        try {
          const res = await retryLastTurn(projectRef.current, runtimeRef.current);
          if (!res.retried) onToast("没有可重试的轮次");
          else {
            setRunning(true);
            setLiveToolCalls([]);
          }
        } catch (e) {
          onToast(String(e));
        }
      },
      cancel() {
        if (isPreview) return;
        void cancelStudioRun(projectRef.current).then(() => {
          setRunning(false);
          setStreaming(EMPTY_STREAM);
          onToast("已请求中断");
        });
      },
      async switchProject(name: string) {
        if (name === projectRef.current && ws) {
          return;
        }
        if (isPreview) {
          setProject(name);
          return;
        }
        setBusyProject({ action: "open", name });
        setLoadingWorkspace(true);
        try {
          await openStudioProject(name);
          setProject(name);
          projectRef.current = name;
          setUploading([]);
          setView("chat");
          setStreaming(EMPTY_STREAM);
          await refresh(name);
        } catch (e) {
          onToast(String(e));
        } finally {
          setBusyProject(null);
          setLoadingWorkspace(false);
        }
      },
      async createProject(name: string, preset?: ProjectPreset) {
        const n = name.trim();
        if (!n) return;
        setBusyProject({ action: "copy", name: n });
        setLoadingWorkspace(true);
        try {
          await openStudioProject(n, preset);
          setProject(n);
          projectRef.current = n;
          setUploading([]);
          await refresh(n);
          onToast(`已创建并切换到项目 ${n}`);
        } catch (e) {
          onToast(String(e));
        } finally {
          setBusyProject(null);
          setLoadingWorkspace(false);
        }
      },
      async copyDemoProject(name: string) {
        const n = name.trim();
        if (!n) return false;
        setBusyProject({ action: "create", name: n });
        setLoadingWorkspace(true);
        try {
          const res = await apiCopyDemoProject(projectRef.current, n);
          if (!res.ok || !res.project_name) {
            onToast(res.message || "复制示例项目失败");
            return false;
          }
          await openStudioProject(res.project_name);
          setProject(res.project_name);
          projectRef.current = res.project_name;
          setUploading([]);
          setStreaming(EMPTY_STREAM);
          setView("chat");
          await refresh(res.project_name);
          onToast(`已复制为我的项目「${res.project_name}」`);
          return true;
        } catch (e) {
          onToast(`复制示例项目失败：${String(e)}`);
          return false;
        } finally {
          setBusyProject(null);
          setLoadingWorkspace(false);
        }
      },
      async deleteProject(name: string) {
        setBusyProject({ action: "delete", name });
        try {
          await trashStudioProject(name);
          onToast(`已删除项目: ${name}`);
          // 删除当前激活项目时，必须先切换目标项目再 refresh，防止后端重新自动创建该 slug
          if (name === projectRef.current) {
            setLoadingWorkspace(true);
            const others = (ws?.projects || []).map((p) => p.name).filter((p) => p !== name);
            const nextProj = others[0] || "";
            projectRef.current = nextProj;
            setProject(nextProj);
            if (nextProj) {
              await openStudioProject(nextProj);
              await refresh(nextProj);
            } else {
              await refresh("");
            }
          } else {
            await refresh();
          }
        } catch (e) {
          onToast(String(e));
        } finally {
          setBusyProject(null);
          setLoadingWorkspace(false);
        }
      },
      async setMode(mode: PaperMode) {
        if (isPreview) return;
        try {
          await setPaperMode(projectRef.current, mode);
          await refresh();
        } catch (e) {
          onToast(String(e));
        }
      },
      async decidePatch(patchId: string, decision: "accept" | "reject") {
        try {
          const res = await apiDecidePatch(projectRef.current, patchId, decision);
          if (res?.blackboard) {
            setWs((prev) => (prev ? { ...prev, blackboard: res.blackboard! } : prev));
            if (decision === "accept") void refreshDocument();
          } else {
            await refresh();
          }
          onToast(decision === "accept" ? "已应用补丁" : "已拒绝补丁");
        } catch (e) {
          onToast(String(e));
        }
      },
      async runAction(action, params = {}) {
        try {
          await triggerStudioAction(projectRef.current, action, params, runtimeRef.current);
          onToast(`已启动任务: ${action}`);
        } catch (e) {
          onToast(String(e));
        }
      },
      async saveRule(ruleText, category, topicKey) {
        if (isPreview) {
          onToast("预览模式：规则未写入（需连接后端）");
          return;
        }
        try {
          const res = await saveMemoryRule(projectRef.current, ruleText, category, topicKey, true, "project");
          onToast(res.ok ? "已写入长期记忆" : String(res.message || "写入失败"));
          await refresh();
        } catch (e) {
          onToast(String(e));
        }
      },
      async removeRule(ruleId: string) {
        if (isPreview) {
          setMemory((prev) => prev.filter((r) => r.rule_id !== ruleId));
          return;
        }
        try {
          await deleteMemoryRule(projectRef.current, ruleId);
          setMemory((prev) => prev.filter((r) => r.rule_id !== ruleId));
        } catch (e) {
          onToast(String(e));
        }
      },
      async loadTraces(traceId?: string) {
        if (isPreview) return;
        try {
          setTraces(await fetchTraces(projectRef.current, traceId || ""));
        } catch (e) {
          onToast(String(e));
        }
      },
      async saveSettings(patch) {
        setSettings((prev) => ({ ...prev, ...patch }));
        if (isPreview) return;
        try {
          const res = await apiSaveSettings(patch);
          if (res.settings) setSettings({ ...DEFAULT_SETTINGS, ...res.settings });
          // 设置改动会立即影响上下文预算 / 超参数，刷新工作区让状态栏与面板同步
          await refresh(projectRef.current);
          onToast("设置已保存并立即生效");
        } catch (e) {
          onToast(String(e));
        }
      },
      async uploadFiles(files) {
        if (!files.length) return;
        if (isPreview) {
          onToast("预览模式：附件不会真正上传");
          return;
        }
        const newIDs: string[] = [];
        for (const f of files) {
          setUploading((prev) => [...prev, f.name]);
          setUploadProgress((prev) => ({ ...prev, [f.name]: 5 }));
          try {
            const b64 = await fileToBase64(f);
            const res = await uploadAttachment(projectRef.current, f.name, b64, (pct) => {
              setUploadProgress((prev) => ({ ...prev, [f.name]: pct }));
            });
            if (!res.ok) {
              onToast(`${f.name}：${res.message || "上传失败"}`);
            } else {
              newIDs.push(res.attachment.id);
              onToast(
                `已添加 ${f.name}${res.attachment.positioning ? " · 已生成定位描述" : " · 已解析，等待定位描述"}`,
              );
            }
          } catch (e) {
            onToast(`${f.name}：${String(e)}`);
          } finally {
            setUploading((prev) => prev.filter((n) => n !== f.name));
            setUploadProgress((prev) => {
              const next = { ...prev };
              delete next[f.name];
              return next;
            });
          }
        }
        // 新上传的附件默认进入本轮上下文，用户可一键取消
        if (newIDs.length > 0) {
          const next = Array.from(new Set([...activeAttachments, ...newIDs]));
          setActiveAttachments(next);
          try {
            const res = await apiSetActiveAttachments(projectRef.current, next);
            setActiveAttachments(res.active || next);
          } catch {
            /* 忽略 */
          }
        }
        await refreshAttachments();
        await refresh(projectRef.current);
      },
      async describeAttachment(id) {
        if (isPreview) return;
        try {
          const res = await apiDescribeAttachment(projectRef.current, id);
          onToast(res.ok ? "定位描述已更新" : res.message || "生成失败");
          await refreshAttachments();
        } catch (e) {
          onToast(String(e));
        }
      },
      async deleteAttachment(id) {
        if (isPreview) {
          setAttachments((prev) => prev.filter((a) => a.id !== id));
          return;
        }
        try {
          await apiDeleteAttachment(projectRef.current, id);
          setAttachments((prev) => prev.filter((a) => a.id !== id));
          setActiveAttachments((prev) => prev.filter((x) => x !== id));
          onToast("附件已移除");
        } catch (e) {
          onToast(String(e));
        }
      },
      async toggleActiveAttachment(id) {
        const next = activeAttachments.includes(id)
          ? activeAttachments.filter((x) => x !== id)
          : [...activeAttachments, id];
        setActiveAttachments(next);
        if (isPreview) return;
        try {
          const res = await apiSetActiveAttachments(projectRef.current, next);
          setActiveAttachments(res.active || next);
        } catch (e) {
          onToast(String(e));
        }
      },
      async loadStandards() {
        await loadStandards();
      },
      async saveStandard(input) {
        if (isPreview) {
          onToast("预览模式：规范未写入");
          return;
        }
        try {
          const res = await apiSaveStandard(input);
          setStandards(res.standards || []);
          onToast("写作规范已保存");
        } catch (e) {
          onToast(String(e));
        }
      },
      async toggleStandard(id, enabled) {
        if (isPreview) {
          setStandards((prev) => prev.map((s) => (s.id === id ? { ...s, enabled } : s)));
          return;
        }
        try {
          const res = await apiToggleStandard(id, enabled);
          setStandards(res.standards || []);
        } catch (e) {
          onToast(String(e));
        }
      },
      async deleteStandard(id) {
        if (isPreview) return;
        try {
          const res = await apiDeleteStandard(id);
          setStandards(res.standards || []);
          onToast(res.ok ? "规范已删除" : res.message || "删除失败");
        } catch (e) {
          onToast(String(e));
        }
      },
      async importStandard(name, category, content) {
        if (isPreview) return;
        try {
          const res = await apiImportStandard({ name, category, content });
          setStandards(res.standards || []);
          onToast(`已导入「${name}」并永久生效`);
        } catch (e) {
          onToast(String(e));
        }
      },
      async saveBlock(blockId, content) {
        if (isPreview) {
          setDocument((prev) =>
            prev
              ? {
                  ...prev,
                  blocks: prev.blocks.map((b) => (b.id === blockId ? { ...b, content } : b)),
                }
              : prev,
          );
          return;
        }
        try {
          const res = await saveDocumentBlock(projectRef.current, blockId, content);
          setDocument((prev) => (prev ? { ...prev, blocks: res.blocks, stats: res.stats } : prev));
        } catch (e) {
          onToast(String(e));
        }
      },
      async saveSectionContent(sectionId, title, content) {
        if (isPreview) return;
        try {
          await saveDocumentSection(projectRef.current, sectionId, content, title);
          await refreshDocument();
          onToast("章节已保存（标题已重新识别）");
        } catch (e) {
          onToast(String(e));
        }
      },
      async insertHeading(afterBlockId, title, level = 2) {
        if (isPreview) return;
        try {
          await insertDocumentHeading(projectRef.current, afterBlockId, title, level);
          await refreshDocument();
        } catch (e) {
          onToast(String(e));
        }
      },
      async addSection(title) {
        if (isPreview) return;
        try {
          await addDocumentSection(projectRef.current, title);
          await refreshDocument();
        } catch (e) {
          onToast(String(e));
        }
      },
      async deleteBlock(blockId) {
        if (isPreview) return;
        try {
          await deleteDocumentBlock(projectRef.current, blockId);
          await refreshDocument();
        } catch (e) {
          onToast(String(e));
        }
      },
      async detectStructure(apply) {
        if (isPreview) return { ok: false, sections: [], message: "预览模式不可用" };
        try {
          const res = await detectDocumentStructure(projectRef.current, apply);
          if (res.ok && apply) {
            await refreshDocument();
            onToast(`已按识别结果重建 ${res.sections.length} 个章节`);
          } else if (res.ok) {
            onToast(`识别出 ${res.sections.length} 个章节（未应用）`);
          } else {
            onToast(res.message || "结构识别失败");
          }
          return res;
        } catch (e) {
          onToast(String(e));
          return { ok: false, sections: [], message: String(e) };
        }
      },
      async writeDocument(goal, targets = []) {
        if (isPreview) return;
        try {
          await apiWriteDocument(projectRef.current, goal, targets, activeAttachments, runtimeRef.current);
          onToast("已交给写作 agent：画布会边写边更新");
        } catch (e) {
          onToast(String(e));
        }
      },
      setView,
      setConsoleTab,
      toast: onToast,
    }),
    [refresh, refreshAnnotations, isPreview, onToast, activeAttachments, refreshAttachments, refreshDocument, loadStandards],
  );

  const state: StudioDerived = {
    ws,
    project,
    running,
    streaming,
    liveToolCalls,
    plan,
    subagents,
    context,
    harness,
    memory,
    episodic,
    board,
    inbox,
    handoffs,
    traces,
    events,
    activeView,
    consoleTab,
    error,
    settings,
    attachments,
    activeAttachments,
    document,
    standards,
    uploading,
    uploadProgress,
    busyProject,
    loadingWorkspace,
  };

  return { state, actions, isPreview, loadMemory: useCallback(async () => {
    if (isPreview) return;
    try {
      const m = await fetchMemory(projectRef.current);
      setMemory(m.rules || []);
      setEpisodic(m.episodic || []);
    } catch {
      /* 记忆面板为增强信息，失败不打断主流程 */
    }
  }, [isPreview]), clearChat: useCallback(async () => {
    try {
      await clearChatHistory(projectRef.current);
      await refresh();
    } catch (e) {
      onToast(String(e));
    }
  }, [refresh, onToast]) };
}

/** 读取文件为 base64（去掉 data URL 前缀）。 */
function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const raw = String(reader.result || "");
      const idx = raw.indexOf(",");
      resolve(idx >= 0 ? raw.slice(idx + 1) : raw);
    };
    reader.onerror = () => reject(new Error("读取文件失败"));
    reader.readAsDataURL(file);
  });
}
