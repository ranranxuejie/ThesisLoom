// 中栏对话流：顶部状态细条 + 消息区（含流式气泡、待审 Diff 横幅）+ 底部 Composer。
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { ReactNode } from "react";
import { clearChatHistory, saveModelRouting } from "./api";
import { THESIS_ARCHITECT_NAME } from "./agentNames";
import { ClarificationCard } from "./ClarificationCard";
import { Composer } from "./Composer";
import type { ChatCenterProps } from "./contract";
import { MeetingModal } from "./MeetingModal";
import { isMeetingIntent } from "./meetingPool";
import { effectiveEndpoint, lookupLocalApiKey, type ModelChoice } from "./modelCache";
import { SubagentConversation, SubagentInvocationCard } from "./SubagentConversation";
import { ToolCallCard } from "./ToolCallCard";
import type { ChatMessage, InboxMode, SubagentState, ToolCallRecord } from "./types";

const EXAMPLES = [
  "分析我上传的实验数据/代码，规划论文大纲并开始撰写初稿",
  "根据我的原始实验数据撰写第 4 章实验分析",
  "把第 2 节精简 20% 并补充最新相关文献引用",
];

const TOOL_ZH: Record<string, string> = {
  write_paper: "论文写作",
  ask_user_clarification: "整理关键确认问题",
  draft_sections: "分章撰写",
  read_draft_section: "读取章节",
  read_document: "读取大纲",
  edit_document: "编辑文档",
  propose_section_patch: "修订补丁",
  run_peer_review: "多视角审稿",
  run_deep_research: "文献调研",
  audit_consistency: "一致性审计",
  update_outline: "规划大纲",
  list_attachments: "检索附件",
  read_attachment: "读取附件",
  insert_figure_placeholder: "插图占位",
  generate_python_figure: "Python科研绘图",
  build_venue_template: "构建期刊模板",
  update_paper_metadata: "更新出版元数据",
  run_model_meeting: "多模型圆桌会议",
  set_paper_title: "拟定题目",
  query_knowledge_base: "知识检索",
};

const CHAT_DRAFTS_KEY = "thesisloom:chat-drafts";

function readProjectDraft(project: string): string {
  if (!project) return "";
  try {
    const raw = JSON.parse(localStorage.getItem(CHAT_DRAFTS_KEY) || "{}") as Record<string, string>;
    return typeof raw?.[project] === "string" ? raw[project] : "";
  } catch {
    return "";
  }
}

function writeProjectDraft(project: string, value: string): void {
  if (!project) return;
  try {
    const raw = JSON.parse(localStorage.getItem(CHAT_DRAFTS_KEY) || "{}") as Record<string, string>;
    const map = raw && typeof raw === "object" ? { ...raw } : {};
    if (value) map[project] = value;
    else delete map[project];
    // 最多保留最近 40 个项目的草稿，避免占用过多存储
    const keys = Object.keys(map);
    if (keys.length > 40) {
      for (const k of keys.slice(0, keys.length - 40)) delete map[k];
    }
    localStorage.setItem(CHAT_DRAFTS_KEY, JSON.stringify(map));
  } catch {
    /* ignore */
  }
}

function ToolCallSummaryGroup({ calls }: { calls: NonNullable<ChatMessage["tool_calls"]> }) {
  const [open, setOpen] = useState(false);
  if (calls.length <= 2) {
    return (
      <>
        {calls.map((c) => (
          <ToolCallCard key={c.id} call={c} />
        ))}
      </>
    );
  }
  const counts = new Map<string, number>();
  let totalMs = 0;
  let failed = 0;
  for (const c of calls) {
    const label = TOOL_ZH[c.tool] || c.tool;
    counts.set(label, (counts.get(label) || 0) + 1);
    totalMs += c.duration_ms || 0;
    if (c.status === "failed") failed += 1;
  }
  const top = Array.from(counts.entries())
    .sort((a, b) => b[1] - a[1])
    .slice(0, 4)
    .map(([k, v]) => `${k} ${v}`)
    .join(" · ");
  const durStr =
    totalMs >= 60_000
      ? `${Math.floor(totalMs / 60_000)}m${Math.round((totalMs % 60_000) / 1000)}s`
      : totalMs >= 1000
        ? `${(totalMs / 1000).toFixed(1)}s`
        : "";
  return (
    <div className="tsl-tool-group">
      <button
        type="button"
        className="tsl-tool-group-btn"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        <span>{open ? "▾" : "▸"}</span>
        <strong>已执行 {calls.length} 项操作</strong>
        <span className="tsl-muted">（{top}）</span>
        {durStr && <span className="tsl-mono tsl-muted">{durStr}</span>}
        {failed > 0 && <span className="tsl-chip err">{failed} 失败</span>}
        <span className="tsl-muted" style={{ marginLeft: "auto" }}>
          {open ? "收起" : "展开详情"}
        </span>
      </button>
      {open && (
        <div className="tsl-tool-group-body">
          {calls.map((c) => (
            <ToolCallCard key={c.id} call={c} />
          ))}
        </div>
      )}
    </div>
  );
}

/** 插话模式的中文说明 */
const MODE_TEXT: Record<InboxMode, string> = {
  steer: "下一步生效",
  queue: "下一轮",
  interrupt: "立即打断",
};

function clip(text: string, max: number): string {
  const s = text.replace(/\s+/g, " ").trim();
  return s.length > max ? `${s.slice(0, max)}…` : s;
}

function fmtClock(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit", hour12: false });
}

/** 极简 markdown 行内渲染：**bold** 与 `code`，全部走 React 节点，不拼 HTML。 */
function renderInline(text: string, keyBase: string): ReactNode[] {
  const nodes: ReactNode[] = [];
  const re = /(\*\*[^*]+\*\*|`[^`]+`)/g;
  let last = 0;
  let idx = 0;
  let m: RegExpExecArray | null = re.exec(text);
  while (m) {
    if (m.index > last) nodes.push(text.slice(last, m.index));
    const token = m[0];
    if (token.startsWith("**")) {
      nodes.push(
        <strong key={`${keyBase}-b${idx}`} className="tsl-chat-strong">
          {token.slice(2, -2)}
        </strong>,
      );
    } else {
      nodes.push(
        <code key={`${keyBase}-c${idx}`} className="tsl-chat-code">
          {token.slice(1, -1)}
        </code>,
      );
    }
    idx += 1;
    last = m.index + token.length;
    m = re.exec(text);
  }
  if (last < text.length) nodes.push(text.slice(last));
  return nodes;
}

/** 代码块组件：无行号，超过 12 行默认折叠，支持一键复制。 */
function CodeBlock({
  lang,
  code,
  onCopy,
}: {
  lang: string;
  code: string;
  onCopy: (text: string) => void;
}) {
  const [expanded, setExpanded] = useState(false);
  const lines = code.split("\n");
  const collapsible = lines.length > 12;
  const shown = collapsible && !expanded ? lines.slice(0, 12).join("\n") : code;
  return (
    <div className="tsl-codeblock">
      <div className="tsl-codeblock-head">
        <span className="tsl-mono">{lang || "text"}</span>
        <button
          type="button"
          className="tsl-btn ghost tsl-codeblock-copy"
          onClick={() => onCopy(code)}
        >
          ⧉ 复制
        </button>
      </div>
      <pre className="tsl-codeblock-pre">
        <code>{shown}</code>
      </pre>
      {collapsible && (
        <button
          type="button"
          className="tsl-codeblock-toggle"
          onClick={() => setExpanded((v) => !v)}
        >
          {expanded ? "收起代码" : `展开全部 (${lines.length} 行)`}
        </button>
      )}
    </div>
  );
}

/** 极简 markdown 块渲染：围栏代码块、标题、引用、表格、有序/无序列表与段落。 */
function renderMarkdown(src: string, onCopy?: (text: string) => void): ReactNode {
  const out: ReactNode[] = [];
  let para: string[] = [];
  let items: string[] = [];
  let ordered = false;
  let key = 0;

  const flushPara = () => {
    if (!para.length) return;
    const text = para.join(" ");
    out.push(
      <p key={`p${key++}`} className="tsl-chat-p">
        {renderInline(text, `p${key}`)}
      </p>,
    );
    para = [];
  };
  const flushList = () => {
    if (!items.length) return;
    const lis = items.map((it, i) => (
      <li key={`li${i}`} className="tsl-chat-li">
        {renderInline(it, `l${key}-${i}`)}
      </li>
    ));
    out.push(
      ordered ? (
        <ol key={`o${key++}`} className="tsl-chat-listblock tsl-chat-ordered">
          {lis}
        </ol>
      ) : (
        <ul key={`u${key++}`} className="tsl-chat-listblock">
          {lis}
        </ul>
      ),
    );
    items = [];
  };

  const lines = src.split("\n");
  const isTableRow = (l: string) => /^\s*\|.*\|\s*$/.test(l);
  const isTableSep = (l: string) => /\|?[\s:|-]*-[\s:|-]*\|?/.test(l) && /^[\s|:-]+$/.test(l);
  const splitRow = (l: string) =>
    l
      .trim()
      .replace(/^\|/, "")
      .replace(/\|$/, "")
      .split("|")
      .map((c) => c.trim());

  for (let li = 0; li < lines.length; li += 1) {
    const line = lines[li].replace(/\s+$/, "");
    // 围栏代码块：```lang ... ```
    const fence = /^\s*```([\w.+-]*)\s*$/.exec(line);
    if (fence) {
      flushPara();
      flushList();
      const lang = fence[1] || "";
      const codeLines: string[] = [];
      let ci = li + 1;
      while (ci < lines.length && !/^\s*```\s*$/.test(lines[ci])) {
        codeLines.push(lines[ci]);
        ci += 1;
      }
      out.push(
        <CodeBlock
          key={`cb${key++}`}
          lang={lang}
          code={codeLines.join("\n")}
          onCopy={onCopy || (() => {})}
        />,
      );
      li = ci;
      continue;
    }
    if (!line.trim()) {
      flushPara();
      flushList();
      continue;
    }
    // markdown 表格：| a | b |  +  |---|---|
    if (isTableRow(line) && li + 1 < lines.length && isTableSep(lines[li + 1])) {
      flushPara();
      flushList();
      const header = splitRow(line);
      const rows: string[][] = [];
      let ri = li + 2;
      while (ri < lines.length && isTableRow(lines[ri])) {
        rows.push(splitRow(lines[ri]));
        ri += 1;
      }
      const tid = key++;
      out.push(
        <div key={`tw${tid}`} className="tsl-chat-tablewrap">
          <table className="tsl-chat-table">
            <thead>
              <tr>
                {header.map((h, hi) => (
                  <th key={hi}>{renderInline(h, `th${tid}-${hi}`)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((row, rj) => (
                <tr key={rj}>
                  {header.map((_, ci) => (
                    <td key={ci}>{renderInline(row[ci] || "", `td${tid}-${rj}-${ci}`)}</td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>,
      );
      li = ri - 1;
      continue;
    }
    const head = /^#{1,4}\s+(.*)$/.exec(line);
    if (head) {
      flushPara();
      flushList();
      out.push(
        <h4 key={`h${key++}`} className="tsl-chat-h">
          {renderInline(head[1], `h${key}`)}
        </h4>,
      );
      continue;
    }
    const quote = /^>\s?(.*)$/.exec(line);
    if (quote) {
      flushPara();
      flushList();
      out.push(
        <blockquote key={`q${key++}`} className="tsl-chat-quote">
          {renderInline(quote[1], `q${key}`)}
        </blockquote>,
      );
      continue;
    }
    const ul = /^[-*]\s+(.*)$/.exec(line);
    if (ul) {
      flushPara();
      if (!items.length) ordered = false;
      else if (ordered) flushList();
      ordered = false;
      items.push(ul[1]);
      continue;
    }
    const ol = /^\d+\.\s+(.*)$/.exec(line);
    if (ol) {
      flushPara();
      if (!items.length) ordered = true;
      else if (!ordered) flushList();
      ordered = true;
      items.push(ol[1]);
      continue;
    }
    flushList();
    para.push(line);
  }
  flushPara();
  flushList();
  return <>{out}</>;
}

/** 运行中实时过程概览：展示耗时、最近输出心跳、思考状态、工具调用与子智能体摘要，默认折叠细节以便判断是否卡住。 */
function LiveProcessCard({
  activity,
  thinking,
  tools,
  subagents,
  startedAt,
  lastEventAt,
}: {
  activity: string;
  thinking: string;
  tools: ToolCallRecord[];
  subagents: SubagentState[];
  startedAt?: number;
  lastEventAt?: number;
}) {
  const [now, setNow] = useState(() => Date.now());
  const [showTools, setShowTools] = useState(false);

  useEffect(() => {
    const t = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(t);
  }, []);

  const elapsedSec = startedAt ? Math.max(0, Math.floor((now - startedAt) / 1000)) : 0;
  const idleSec = lastEventAt ? Math.max(0, Math.floor((now - lastEventAt) / 1000)) : elapsedSec;
  const runningTools = tools.filter((t) => t.status === "running");
  const doneTools = tools.filter((t) => t.status !== "running");
  const runningAgents = subagents.filter((a) => a.status === "running");

  const heartbeat =
    idleSec <= 2
      ? "正在输出"
      : idleSec < 15
        ? `${idleSec}s 前有响应`
        : `已等待 ${idleSec}s（模型思考或调用中）`;

  return (
    <div className="tsl-live-proc">
      <div className="tsl-live-proc-head">
        <i className="tsl-spinner sm" />
        <span className="tsl-live-proc-title">
          {activity ||
            (runningTools[0]
              ? `调用工具：${runningTools[0].tool}`
              : thinking
                ? "模型正在思考…"
                : "正在生成回复…")}
        </span>
        <span className="tsl-live-proc-meta">
          已运行 {elapsedSec}s · {heartbeat}
        </span>
      </div>

      {(tools.length > 0 || runningAgents.length > 0 || thinking.length > 0) && (
        <div className="tsl-live-proc-pills">
          {thinking.length > 0 && (
            <span className="tsl-chip mono">思考 {thinking.length} 字</span>
          )}
          {tools.length > 0 && (
            <button
              type="button"
              className="tsl-chip mono"
              style={{ cursor: "pointer" }}
              onClick={() => setShowTools((v) => !v)}
              title="点击展开或收起本轮工具调用明细"
            >
              {runningTools.length > 0 ? `工具 ${runningTools.length} 运行中 / ` : ""}
              工具 {doneTools.length} 完成 {showTools ? "▾" : "▸"}
            </button>
          )}
          {runningAgents.length > 0 && (
            <span className="tsl-chip">
              <i className="tsl-dot run" /> 子智能体 {runningAgents.length} 运行中（{runningAgents.map((a) => a.name).join("、")}）
            </span>
          )}
        </div>
      )}

      {showTools && tools.length > 0 && (
        <div className="tsl-live-proc-tools">
          {tools.map((c) => (
            <ToolCallCard key={c.id} call={c} />
          ))}
        </div>
      )}
    </div>
  );
}

/** 思考过程折叠块，默认收起。 */
function ThinkingBlock({ text }: { text: string }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="tsl-chat-think">
      <button
        className="tsl-chat-think-toggle"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        title={open ? "收起思考过程" : "展开思考过程"}
      >
        <span className={["tsl-chat-think-caret", open ? "tsl-chat-think-caret-open" : ""].filter(Boolean).join(" ")}>▸</span>
        思考过程 · {text.length} 字
      </button>
      {open && <div className="tsl-chat-think-body">{text}</div>}
    </div>
  );
}

export function ChatCenter({ model, onOpenView }: ChatCenterProps) {
  const { state, actions, runtime } = model;
  const bb = state.ws?.blackboard;
  const current = state.project || bb?.project_slug || "";
  const readonly = Boolean(model.readiness.project.readonly);
  const messages: ChatMessage[] = bb?.chat_history || [];
  const pendingPatches = (bb?.patches || []).filter((p) => p.status === "pending");
  const streaming = state.streaming;
  const streamingActive = Boolean(streaming.text || streaming.thinking || streaming.activity);
  const busy = state.running || streamingActive;
  /** 运行中即视为「可插话」状态（与 Composer 的语义保持一致） */
  const composerRunning = state.running || Boolean(streaming.text);

  // v3.2 插话收件箱：queued 待处理 / claimed 已注入当前步
  const queuedInbox = useMemo(() => state.inbox.filter((m) => m.status === "queued"), [state.inbox]);
  const claimedInbox = useMemo(() => {
    const list = state.inbox.filter((m) => m.status === "claimed");
    return list.length ? list[list.length - 1] : null;
  }, [state.inbox]);
  const claimedExtra = useMemo(() => state.inbox.filter((m) => m.status === "claimed").length - 1, [state.inbox]);
  const steerCount = queuedInbox.filter((m) => m.mode === "steer").length;
  const queueCount = queuedInbox.filter((m) => m.mode === "queue").length;
  const interruptCount = queuedInbox.filter((m) => m.mode === "interrupt").length;

  const [draft, setDraftState] = useState<string>(() => readProjectDraft(current));
  const prevProjectRef = useRef<string>(current);
  const [inboxOpen, setInboxOpen] = useState(false);
  const [showScrollBottom, setShowScrollBottom] = useState(false);
  const [openSubagentId, setOpenSubagentId] = useState("");
  const [meetingPrompt, setMeetingPrompt] = useState<{ topic: string; fromNatural: boolean } | null>(null);
  const taRef = useRef<HTMLTextAreaElement>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const stickRef = useRef(true);
  const inboxRef = useRef<HTMLDivElement>(null);

  const setDraft = useCallback(
    (val: string) => {
      setDraftState(val);
      if (current) writeProjectDraft(current, val);
    },
    [current],
  );

  // 切换项目时自动恢复该项目上次未发送的输入草稿
  useEffect(() => {
    const prev = prevProjectRef.current;
    if (prev === current) return;
    prevProjectRef.current = current;
    if (!current) return;
    setDraftState(readProjectDraft(current));
  }, [current]);

  // 点击收件箱外部关闭 popover；队列清空时也自动收起
  useEffect(() => {
    if (!inboxOpen) return;
    const onDown = (e: MouseEvent) => {
      if (inboxRef.current && !inboxRef.current.contains(e.target as Node)) setInboxOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [inboxOpen]);

  useEffect(() => {
    if (queuedInbox.length === 0) setInboxOpen(false);
  }, [queuedInbox.length]);

  const lastAssistantId = useMemo(() => {
    for (let i = messages.length - 1; i >= 0; i -= 1) {
      if (messages[i].role === "assistant") return messages[i].id;
    }
    return "";
  }, [messages]);
  const openSubagent = state.subagents.find((a) => a.id === openSubagentId) || null;

  // 贴底时自动跟随新内容；用户上滚后不抢滚动。
  useEffect(() => {
    const el = scrollRef.current;
    if (!el || !stickRef.current) return;
    el.scrollTop = el.scrollHeight;
  }, [messages.length, streaming.text, streaming.thinking, streaming.activity, streaming.pendingUser, state.subagents.length]);

  const sendDirectly = useCallback(
    (text: string, mode?: InboxMode, attachmentIds?: string[]) => {
      if (!model.readiness.send.ready) {
        actions.toast(model.readiness.send.reason || "当前无法发送");
        return;
      }
      setDraft("");
      stickRef.current = true;
      void actions.sendChat(text, mode, attachmentIds);
    },
    [actions, model.readiness],
  );

  const handleSubmit = useCallback(
    (text: string, mode?: InboxMode, attachmentIds?: string[]) => {
      if (!busy && isMeetingIntent(text)) {
        const isSlash = /^\/meeting(\s|$)/i.test(text.trim());
        setDraft("");
        setMeetingPrompt({ topic: text.trim(), fromNatural: !isSlash });
        return;
      }
      sendDirectly(text, mode, attachmentIds);
    },
    [busy, sendDirectly],
  );

  const handleClear = useCallback(async () => {
    if (!current) return;
    if (!window.confirm("清空当前项目的对话历史？章节、证据与补丁不受影响。")) return;
    try {
      await clearChatHistory(current);
      actions.toast("对话历史已清空");
      await actions.refresh();
    } catch (e) {
      actions.toast(`清空失败：${String(e)}`);
    }
  }, [current, actions]);

  const handleCopy = useCallback(
    (text: string) => {
      if (!navigator.clipboard) {
        actions.toast("当前环境不支持剪贴板");
        return;
      }
      navigator.clipboard.writeText(text).then(
        () => actions.toast("已复制到剪贴板"),
        () => actions.toast("复制失败"),
      );
    },
    [actions],
  );

  const useExample = useCallback((text: string) => {
    setDraft(text);
    window.requestAnimationFrame(() => {
      const el = taRef.current;
      if (!el) return;
      el.focus();
      el.setSelectionRange(text.length, text.length);
    });
  }, []);

  const handleSelectModel = useCallback(
    (choice: ModelChoice) => {
      const prevEp = effectiveEndpoint(runtime.model_provider, runtime.base_url);
      const nextEp = effectiveEndpoint(choice.provider, choice.base_url);
      const sameEp = Boolean(prevEp && nextEp && prevEp.toLowerCase() === nextEp.toLowerCase());
      const syncWorker = !runtime.worker_model || runtime.worker_model === runtime.model;
      const nextWorker = sameEp
        ? syncWorker
          ? choice.model
          : runtime.worker_model || choice.model
        : choice.worker_model || choice.model;
      const localKey = sameEp
        ? runtime.model_api_key || lookupLocalApiKey(choice.profileId, nextEp)
        : lookupLocalApiKey(choice.profileId, nextEp);

      model.onUpdateRuntime?.({
        model_provider: choice.provider,
        ...(nextEp ? { base_url: nextEp } : {}),
        ...(localKey ? { model_api_key: localKey } : {}),
        model: choice.model,
        worker_model: nextWorker,
        ...(choice.reviewer_model ? { reviewer_model: choice.reviewer_model } : {}),
        ...(choice.fast_model ? { fast_model: choice.fast_model } : {}),
      });

      if (!model.publicMode && current) {
        void saveModelRouting(current, {
          model_provider: choice.provider,
          base_url: nextEp || runtime.base_url,
          lead_model: choice.model,
          worker_model: nextWorker,
          reviewer_model: choice.reviewer_model || runtime.reviewer_model,
          fast_model: choice.fast_model || runtime.fast_model,
        }).catch(() => undefined);
      }
      actions.toast(`已切换模型：${choice.model}`);
    },
    [actions, current, model, runtime],
  );

  const userDisplayName = model.authUser || "我";
  const userAvatarChar = userDisplayName.slice(0, 1).toUpperCase();
  const lastMsg = messages[messages.length - 1];
  const showPendingUser = Boolean(
    streaming.pendingUser &&
      !(lastMsg && lastMsg.role === "user" && lastMsg.content.trim() === streaming.pendingUser.trim()),
  );
  const pendingClarification =
    bb?.pending_clarification?.status === "pending" && !streamingActive ? bb.pending_clarification : null;

  return (
    <section className="tsl-chat">
      <div className="tsl-chat-head">
        <div className="tsl-chat-head-main">
          <span className="tsl-chat-avatar">TA</span>
          <strong className="tsl-chat-name">{THESIS_ARCHITECT_NAME}</strong>
          {busy && (
            <span className="tsl-chip run">
              <i className="tsl-spinner" />
              运行中
            </span>
          )}
        </div>
        <div className="tsl-chat-head-actions">
          {queuedInbox.length > 0 && (
            <div className="tsl-chat-inbox" ref={inboxRef}>
              <button
                className={["tsl-chip tsl-chat-inbox-chip", inboxOpen ? "tsl-chat-inbox-chip-open" : ""]
                  .filter(Boolean)
                  .join(" ")}
                aria-expanded={inboxOpen}
                title="运行中插话收件箱（点击查看）"
                onClick={() => setInboxOpen((v) => !v)}
              >
                <i className={`tsl-dot ${busy ? "run" : "warn"}`} />
                {queuedInbox.length} 条排队
                <span className="tsl-chat-inbox-split">
                  steer {steerCount} / queue {queueCount}
                  {interruptCount > 0 ? ` / interrupt ${interruptCount}` : ""}
                </span>
              </button>

              {inboxOpen && (
                <div className="tsl-chat-inbox-pop">
                  <div className="tsl-chat-inbox-pop-head">插话收件箱 · {queuedInbox.length} 条待处理</div>
                  <div className="tsl-chat-inbox-list">
                    {queuedInbox.map((m) => (
                      <div key={m.id} className="tsl-chat-inbox-item">
                        <span className="tsl-chat-inbox-id">#{m.id.slice(-6)}</span>
                        <span className={["tsl-chat-inbox-mode", `tsl-chat-inbox-mode-${m.mode}`].join(" ")}>
                          {m.mode}
                        </span>
                        <span className="tsl-chat-inbox-text">{clip(m.text, 40)}</span>
                        <span className="tsl-chat-inbox-time">{fmtClock(m.created_at)}</span>
                      </div>
                    ))}
                  </div>
                  <div className="tsl-chat-inbox-pop-foot">
                    运行中 Enter=下一步生效 · Ctrl+Enter=下一轮 · Ctrl+Shift+Enter=打断
                  </div>
                </div>
              )}
            </div>
          )}
          <button
            className="tsl-btn ghost"
            title="召集多个可用模型开会讨论并投票表决（也可在输入框键入 /meeting）"
            disabled={busy || !current || readonly}
            onClick={() => setMeetingPrompt({ topic: draft.trim(), fromNatural: false })}
          >
            多模型开会
          </button>
          <button
            className="tsl-btn ghost"
            title="清空当前项目的对话历史"
            disabled={busy || !current}
            onClick={() => void handleClear()}
          >
            ＋ 新对话
          </button>
        </div>
      </div>

      <div
        className="tsl-scroll tsl-chat-scroll"
        ref={scrollRef}
        onScroll={() => {
          const el = scrollRef.current;
          if (!el) return;
          const atBottom = el.scrollHeight - el.scrollTop - el.clientHeight < 50;
          stickRef.current = atBottom;
          setShowScrollBottom(!atBottom && el.scrollHeight > el.clientHeight + 120);
        }}
      >
        {pendingPatches.length > 0 && (
          <div className="tsl-chat-banner">
            <i className="tsl-dot warn" aria-hidden="true" />
            <span className="tsl-chat-banner-text">{pendingPatches.length} 个修订补丁待确认</span>
            <button className="tsl-btn tsl-chat-banner-btn" onClick={() => onOpenView("canvas")}>
              去画布审阅
            </button>
          </div>
        )}

        <div className="tsl-chat-list">
          {messages.length === 0 && !streamingActive && !streaming.pendingUser && (
            <div className="tsl-chat-welcome">
              <div className="tsl-chat-welcome-title">多阶段科研论文 Copilot</div>
              <p className="tsl-chat-welcome-sub">
                上传实验数据、文献或代码，与 AI 协作完成大纲规划、分章撰写、图表生成与同行审稿。
              </p>
              <div className="tsl-chat-examples">
                {EXAMPLES.map((t) => (
                  <button key={t} className="tsl-chat-example" onClick={() => useExample(t)}>
                    <span className="tsl-chat-example-glyph">▸</span>
                    {t}
                  </button>
                ))}
              </div>
              <div style={{ display: "flex", gap: 8, marginTop: 12, flexWrap: "wrap", alignItems: "center" }}>
                <button className="tsl-btn primary" onClick={() => onOpenView("attachments")}>
                  {readonly
                    ? "查看示例材料"
                    : model.publicMode
                      ? "上传实验材料"
                      : "上传实验材料 / 导入代码目录"}
                </button>
                <button className="tsl-btn ghost" onClick={() => onOpenView("canvas")}>
                  查看论文画布
                </button>
              </div>
            </div>
          )}

          {messages.map((m) => {
            if (m.role === "user") {
              return (
                <div key={m.id} className="tsl-chat-msg tsl-chat-msg-user user" style={{ alignItems: "flex-start", gap: 8 }}>
                  <div className="tsl-chat-bubble tsl-chat-bubble-user">
                    <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 10, marginBottom: 4 }}>
                      <strong style={{ fontSize: 12, fontWeight: 600 }}>{userDisplayName}</strong>
                      <span className="tsl-chat-msg-time" style={{ marginBottom: 0 }}>{fmtClock(m.timestamp)}</span>
                    </div>
                    <div className="tsl-chat-text">{renderMarkdown(m.content, handleCopy)}</div>
                  </div>
                  <div
                    className="tsl-chat-avatar"
                    title={userDisplayName}
                    style={{ background: "var(--text-1)", color: "var(--ink-inverse)", fontWeight: 700, flexShrink: 0 }}
                  >
                    {userAvatarChar}
                  </div>
                </div>
              );
            }
            if (m.role === "system") {
              return (
                <div key={m.id} className="tsl-chat-msg tsl-chat-msg-system">
                  <div className="tsl-chat-sysline">{m.content}</div>
                </div>
              );
            }
            return (
              <div key={m.id} className="tsl-chat-msg tsl-chat-msg-assistant assistant">
                <div className="tsl-chat-avatar">TA</div>
                <div className="tsl-chat-body">
                  {m.thinking && <ThinkingBlock text={m.thinking} />}
                  {m.tool_calls && m.tool_calls.length > 0 && <ToolCallSummaryGroup calls={m.tool_calls} />}
                  <div className="tsl-chat-text">{renderMarkdown(m.content, handleCopy)}</div>
                  <div className={`tsl-chat-foot${m.id === lastAssistantId ? " is-last" : ""}`}>
                    <span className="tsl-chat-foot-time">{fmtClock(m.timestamp)}</span>
                    <button
                      className="tsl-btn ghost tsl-chat-foot-btn"
                      title="复制回复正文"
                      onClick={() => handleCopy(m.content)}
                    >
                      ⧉ 复制
                    </button>
                    {m.id === lastAssistantId && (
                      <button
                        className="tsl-btn ghost tsl-chat-foot-btn"
                        title="重新生成这一轮"
                        disabled={busy}
                        onClick={() => void actions.retryLast()}
                      >
                        ↻ 重新生成
                      </button>
                    )}
                  </div>
                </div>
              </div>
            );
          })}

          {showPendingUser && (
            <div className="tsl-chat-msg tsl-chat-msg-user user" style={{ alignItems: "flex-start", gap: 8 }}>
              <div className="tsl-chat-bubble tsl-chat-bubble-user tsl-chat-bubble-pending">
                <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 10, marginBottom: 4 }}>
                  <strong style={{ fontSize: 12, fontWeight: 600 }}>{userDisplayName}</strong>
                  <span className="tsl-chat-msg-time" style={{ marginBottom: 0 }}>刚刚</span>
                </div>
                <div className="tsl-chat-text">{renderMarkdown(streaming.pendingUser || "", handleCopy)}</div>
              </div>
              <div
                className="tsl-chat-avatar"
                title={userDisplayName}
                style={{ background: "var(--text-1)", color: "var(--ink-inverse)", fontWeight: 700, flexShrink: 0 }}
              >
                {userAvatarChar}
              </div>
            </div>
          )}

          {claimedInbox && (
            <div className="tsl-chat-inbox-injected">
              <span className="tsl-chat-inbox-injected-tag">
                已注入插话 · {MODE_TEXT[claimedInbox.mode]}
              </span>
              <span className="tsl-chat-inbox-injected-text">{clip(claimedInbox.text, 30)}</span>
              {claimedExtra > 0 && <span className="tsl-chat-inbox-injected-more">+{claimedExtra}</span>}
            </div>
          )}

          {state.subagents.length > 0 && (
            <SubagentInvocationCard agents={state.subagents} onOpen={setOpenSubagentId} />
          )}

          {(busy || streamingActive) && (
            <div className="tsl-chat-msg tsl-chat-msg-assistant assistant">
              <div className="tsl-chat-avatar">TA</div>
              <div className="tsl-chat-body">
                <LiveProcessCard
                  activity={streaming.activity}
                  thinking={streaming.thinking}
                  tools={state.liveToolCalls}
                  subagents={state.subagents}
                  startedAt={streaming.startedAt}
                  lastEventAt={streaming.lastEventAt}
                />
                {streaming.thinking && <ThinkingBlock text={streaming.thinking} />}
                {streaming.text && <div className="tsl-chat-text">{renderMarkdown(streaming.text, handleCopy)}</div>}
                <span className="tsl-chat-cursor" />
              </div>
            </div>
          )}
        </div>
      </div>

      {showScrollBottom && (
        <div className="tsl-chat-tobottom-wrap">
          <button
            type="button"
            className="tsl-chat-tobottom"
            onClick={() => {
              const el = scrollRef.current;
              if (!el) return;
              el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
              stickRef.current = true;
              setShowScrollBottom(false);
            }}
          >
            回到底部 ↓
          </button>
        </div>
      )}

      {pendingClarification && (
        <div className="tsl-chat-clarify-wrap">
          <ClarificationCard
            project={current}
            request={pendingClarification}
            runtime={runtime}
            onSubmitted={() => void actions.refresh(current)}
            onToast={actions.toast}
          />
        </div>
      )}

      <Composer
        draft={draft}
        onDraftChange={setDraft}
        onSubmit={handleSubmit}
        onCancel={actions.cancel}
        running={composerRunning}
        disabled={!current || readonly}
        disabledNote={readonly ? "示例项目为只读；请先点击上方「复制为我的项目」后编辑" : undefined}
        project={current}
        runtime={runtime}
        publicMode={model.publicMode}
        modelName={runtime.model}
        thinkingDepth={runtime.thinking_depth || model.settings.thinking_depth || "medium"}
        onThinkingDepthChange={(depth) => model.onUpdateRuntime?.({ thinking_depth: depth })}
        onSelectModel={handleSelectModel}
        onOpenSettings={() => onOpenView("settings")}
        onToast={actions.toast}
        textareaRef={taRef}
        attachments={state.attachments}
        activeIds={state.activeAttachments}
        uploading={state.uploading}
        uploadProgress={state.uploadProgress}
        onUpload={(files) => void actions.uploadFiles(files)}
        onToggleActive={(id) => void actions.toggleActiveAttachment(id)}
        onDescribe={(id) => void actions.describeAttachment(id)}
        onDelete={(id) => void actions.deleteAttachment(id)}
        onOpenAttachments={() => actions.setView("attachments")}
      />

      <SubagentConversation agent={openSubagent} onClose={() => setOpenSubagentId("")} />

      {meetingPrompt && (
        <MeetingModal
          model={model}
          initialTopic={meetingPrompt.topic}
          allowSingleFallback={meetingPrompt.fromNatural}
          onSendSingle={(t) => sendDirectly(t)}
          onOpenView={onOpenView}
          onClose={() => setMeetingPrompt(null)}
        />
      )}
    </section>
  );
}
