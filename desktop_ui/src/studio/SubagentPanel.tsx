// 右栏 · 子智能体面板：运行中的并行 worker 卡片列表
import { useEffect, useState } from "react";
import type { StudioModel } from "./contract";
import { SubagentConversation } from "./SubagentConversation";
import type { SubagentState, SubagentStatus } from "./types";

const STATUS_RANK: Record<SubagentStatus, number> = {
  running: 0,
  failed: 1,
  pending: 2,
  done: 3,
  cancelled: 4,
};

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
};

function cleanSummaryText(s: string): string {
  return s.replace(/\*\*/g, "").replace(/`/g, "").replace(/\s+/g, " ").trim();
}

function fmtDuration(ms: number): string {
  if (!ms || ms < 0) return "0ms";
  if (ms < 1000) return `${Math.round(ms)}ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`;
  return `${Math.floor(ms / 60_000)}m${Math.round((ms % 60_000) / 1000)}s`;
}

function elapsedMs(agent: SubagentState): number {
  if (agent.status === "running" && agent.started_at) {
    const started = Date.parse(agent.started_at);
    if (!Number.isNaN(started)) return Math.max(0, Date.now() - started);
  }
  return agent.duration_ms || 0;
}

export function SubagentPanel({ model }: { model: StudioModel }) {
  const agents = model.state.subagents;
  const hasRunning = agents.some((a) => a.status === "running");
  const [openId, setOpenId] = useState("");
  const [, setTick] = useState(0);

  useEffect(() => {
    if (!hasRunning) return;
    const timer = window.setInterval(() => setTick((n) => n + 1), 1000);
    return () => window.clearInterval(timer);
  }, [hasRunning]);

  if (agents.length === 0) {
    return (
      <div className="tsl-scroll tsl-console-panel">
        <div className="tsl-empty">暂无子智能体活动</div>
      </div>
    );
  }

  const ordered = [...agents].sort(
    (a, b) => (STATUS_RANK[a.status] ?? 9) - (STATUS_RANK[b.status] ?? 9),
  );
  const runningCount = agents.filter((a) => a.status === "running").length;
  const openAgent = agents.find((a) => a.id === openId) || null;

  return (
    <>
      <div className="tsl-scroll tsl-console-panel">
        <div className="tsl-agent-head">
          <span className="tsl-agent-head-title">
            子智能体 <span className="tsl-mono">{agents.length}</span>
          </span>
          <span className="tsl-agent-head-meta tsl-mono">
            运行 {runningCount} · 完成 {agents.filter((a) => a.status === "done").length}
          </span>
        </div>
        <div className="tsl-agent-list">
          {ordered.map((agent) => (
            <div key={agent.id} className={`tsl-agent-card tsl-agent-card-${agent.status}`}>
              <div className="tsl-agent-bar">
                <i />
              </div>
              <div className="tsl-agent-main">
                <div className="tsl-agent-row">
                  <i className={`tsl-dot ${STATUS_DOT[agent.status]}`} />
                  <span className="tsl-agent-name">{agent.name}</span>
                  <span className="tsl-chip">{ROLE_ZH[agent.role] || agent.role}</span>
                  <span className="tsl-agent-status">{STATUS_LABEL[agent.status]}</span>
                </div>
                {agent.current_tool && <div className="tsl-agent-tool">▸ {agent.current_tool}</div>}
                <div className="tsl-agent-meta">
                  <span className="tsl-mono">耗时 {fmtDuration(elapsedMs(agent))}</span>
                  <span className="tsl-mono">步数 {agent.step_count}</span>
                  {agent.retries > 0 && <span className="tsl-chip warn">重试 {agent.retries}</span>}
                </div>
                {agent.summary && <div className="tsl-agent-summary">{cleanSummaryText(agent.summary)}</div>}
                <button
                  type="button"
                  className="tsl-agent-open"
                  onClick={() => setOpenId(agent.id)}
                  title={`查看 ${agent.name} 与 Thesis Architect 的对话`}
                >
                  <span>查看对话</span>
                  <span aria-hidden="true">→</span>
                </button>
              </div>
            </div>
          ))}
        </div>
      </div>
      <SubagentConversation agent={openAgent} onClose={() => setOpenId("")} />
    </>
  );
}
