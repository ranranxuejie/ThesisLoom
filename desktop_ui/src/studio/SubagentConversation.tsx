import { useEffect, useMemo, useRef } from "react";
import { THESIS_ARCHITECT_NAME } from "./agentNames";
import type { SubagentState, SubagentStatus, SubagentTurn } from "./types";
import "./subagent-chat.css";

const STATUS_LABEL: Record<SubagentStatus, string> = {
  running: "运行中",
  failed: "失败",
  pending: "待启动",
  done: "已完成",
  cancelled: "已取消",
};

const STATUS_DOT: Record<SubagentStatus, string> = {
  running: "run",
  failed: "err",
  pending: "",
  done: "ok",
  cancelled: "warn",
};

const ROLE_ZH: Record<string, string> = {
  Surgeon: "修订助手",
  Verifier: "核验员",
  Writer: "写作助手",
  Reviewer: "审稿专家",
  Researcher: "调研员",
  Lead: "规划主控",
  CustomSpecialist: "动态专家",
  SectionWriter: "章节写作",
};

function initials(name: string): string {
  const parts = name.split(/[\s:_-]+/).filter(Boolean);
  if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase();
  const cleaned = name.replace(/[^A-Za-z0-9\u4e00-\u9fff]/g, "");
  return (cleaned.slice(0, 2) || "AI").toUpperCase();
}

function fmtTime(iso?: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit" });
}

function fmtDuration(ms?: number): string {
  if (!ms || ms < 0) return "0s";
  if (ms < 1000) return `${Math.round(ms)}ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`;
  return `${Math.floor(ms / 60_000)}m${Math.round((ms % 60_000) / 1000)}s`;
}

function fallbackTurns(agent: SubagentState): SubagentTurn[] {
  const question = agent.summary || "请协助完成本次任务。";
  const answer =
    agent.status === "failed"
      ? "处理失败。"
      : agent.status === "running" || agent.status === "pending"
        ? "正在处理中…"
        : "任务已完成。";
  return [
    { role: "architect", content: question, at: agent.started_at },
    { role: "subagent", content: answer, at: agent.ended_at },
  ];
}

export function SubagentInvocationCard({
  agents,
  onOpen,
}: {
  agents: SubagentState[];
  onOpen: (id: string) => void;
}) {
  if (agents.length === 0) return null;
  const recent = [...agents]
    .sort((a, b) => (b.started_at || "").localeCompare(a.started_at || ""))
    .slice(0, 4);
  const running = agents.filter((a) => a.status === "running").length;
  return (
    <div className="tsl-subagent-event" role="group" aria-label="子智能体调用记录">
      <div className="tsl-subagent-event-head">
        <span className="tsl-subagent-event-icon" aria-hidden="true">↳</span>
        <span>
          <strong>{THESIS_ARCHITECT_NAME}</strong> 已派发子智能体
        </span>
        {running > 0 && (
          <span className="tsl-chip run">
            <i className="tsl-spinner sm" aria-hidden="true" />
            运行中 {running}
          </span>
        )}
        <span className="tsl-subagent-event-count">共 {agents.length} 个</span>
      </div>
      <div className="tsl-subagent-event-list">
        {recent.map((agent) => (
          <button
            key={agent.id}
            type="button"
            className="tsl-subagent-event-item"
            title={`查看 ${agent.name} 的对话`}
            onClick={() => onOpen(agent.id)}
          >
            <i className={`tsl-dot ${STATUS_DOT[agent.status]}`} aria-hidden="true" />
            <span className="tsl-subagent-event-name">{agent.name}</span>
            <span className="tsl-subagent-event-role">{ROLE_ZH[agent.role] || agent.role}</span>
            <span className="tsl-subagent-event-state">{STATUS_LABEL[agent.status]}</span>
            <span className="tsl-subagent-event-arrow">查看对话 →</span>
          </button>
        ))}
      </div>
      {agents.length > recent.length && (
        <div className="tsl-subagent-event-more">
          还有 {agents.length - recent.length} 个子智能体，可在右侧「智能体」栏查看全部。
        </div>
      )}
    </div>
  );
}

export function SubagentConversation({
  agent,
  onClose,
}: {
  agent: SubagentState | null;
  onClose: () => void;
}) {
  const bodyRef = useRef<HTMLDivElement | null>(null);
  const turns = useMemo(() => (agent ? (agent.turns?.length ? agent.turns : fallbackTurns(agent)) : []), [agent]);
  const typing = Boolean(
    agent &&
      (agent.status === "running" || agent.status === "pending") &&
      turns.length > 0 &&
      turns[turns.length - 1]?.role !== "subagent",
  );

  useEffect(() => {
    if (!agent) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [agent, onClose]);

  useEffect(() => {
    const el = bodyRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [agent?.id, turns.length, typing]);

  if (!agent) return null;
  const avatar = initials(agent.name);
  const isActive = agent.status === "running" || agent.status === "pending";

  return (
    <div
      className="tsl-subchat-backdrop"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className="tsl-subchat"
        role="dialog"
        aria-modal="true"
        aria-label={`子智能体对话：${agent.name}`}
        onMouseDown={(e) => e.stopPropagation()}
      >
        <div className="tsl-subchat-head">
          <div className="tsl-subchat-head-main">
            <span className={`tsl-subchat-avatar${agent.role === "Lead" ? " is-architect" : ""}`}>{avatar}</span>
            <div className="tsl-subchat-head-copy">
              <strong>{agent.name}</strong>
              <span className="tsl-subchat-sub">
                {ROLE_ZH[agent.role] || agent.role} · 子智能体对话
              </span>
            </div>
          </div>
          <div className="tsl-subchat-head-actions">
            <span className="tsl-chip">
              <i className={`tsl-dot ${STATUS_DOT[agent.status]}`} aria-hidden="true" />
              {STATUS_LABEL[agent.status]}
            </span>
            <button type="button" className="tsl-btn ghost" onClick={onClose}>
              关闭
            </button>
          </div>
        </div>

        <div className="tsl-subchat-body" ref={bodyRef}>
          <div className="tsl-subchat-context">
            <span className="tsl-chip">发起：{THESIS_ARCHITECT_NAME}</span>
            <span className="tsl-chip">回答：{agent.name}</span>
            {isActive && (
              <span className="tsl-chip run">
                <i className="tsl-spinner sm" aria-hidden="true" />
                实时更新中
              </span>
            )}
          </div>

          {turns.map((turn, idx) => {
            const isArchitect = turn.role === "architect";
            return (
              <div
                key={`${turn.at || idx}-${idx}`}
                className={`tsl-subchat-msg ${isArchitect ? "is-architect" : "is-subagent"}`}
              >
                <span className={`tsl-subchat-avatar sm${isArchitect ? " is-architect" : ""}`} aria-hidden="true">
                  {isArchitect ? "TA" : avatar}
                </span>
                <div className="tsl-subchat-bubble-wrap">
                  <div className="tsl-subchat-sender">
                    {isArchitect ? THESIS_ARCHITECT_NAME : agent.name}
                  </div>
                  <div className="tsl-subchat-bubble">
                    <div className="tsl-subchat-text">{turn.content}</div>
                  </div>
                  {turn.at && <span className="tsl-subchat-time">{fmtTime(turn.at)}</span>}
                </div>
              </div>
            );
          })}

          {typing && (
            <div className="tsl-subchat-msg is-subagent">
              <span className="tsl-subchat-avatar sm" aria-hidden="true">{avatar}</span>
              <div className="tsl-subchat-bubble-wrap">
                <div className="tsl-subchat-sender">{agent.name}</div>
                <div className="tsl-subchat-bubble tsl-subchat-typing">
                  <span className="tsl-spinner sm" aria-hidden="true" />
                  {agent.current_tool ? `正在调用 ${agent.current_tool}…` : "正在思考并处理任务…"}
                </div>
              </div>
            </div>
          )}
        </div>

        <div className="tsl-subchat-foot">
          <span>由 {THESIS_ARCHITECT_NAME} 发起 · {agent.name} 回答</span>
          <span className="tsl-mono">
            {agent.status === "running" ? "实时更新中" : `耗时 ${fmtDuration(agent.duration_ms)}`}
            {agent.step_count > 0 ? ` · 步数 ${agent.step_count}` : ""}
          </span>
        </div>
      </div>
    </div>
  );
}
