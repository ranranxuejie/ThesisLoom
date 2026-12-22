// 右栏 · 计划面板：本轮 Agent 的执行计划时间线
import { useState } from "react";
import type { StudioModel } from "./contract";
import { displayAgentName } from "./agentNames";
import type { PlanStepStatus } from "./types";

const NODE_GLYPH: Record<PlanStepStatus, string> = {
  done: "✓",
  running: "",
  pending: "○",
  failed: "✕",
  skipped: "—",
};

function fmtRelative(iso?: string): string {
  if (!iso) return "—";
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return iso;
  const diff = Date.now() - t;
  if (diff <= 0) return "刚刚";
  const s = Math.floor(diff / 1000);
  if (s < 60) return `${Math.max(1, s)} 秒前`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} 分钟前`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} 小时前`;
  const d = Math.floor(h / 24);
  if (d < 30) return `${d} 天前`;
  return iso.slice(0, 16).replace("T", " ");
}

export function PlanPanel({ model }: { model: StudioModel }) {
  const [expandedId, setExpandedId] = useState<string>("");
  const steps = [...model.state.plan].sort((a, b) => a.index - b.index);
  const total = steps.length;
  const done = steps.filter((s) => s.status === "done").length;
  const pct = total > 0 ? Math.round((done / total) * 100) : 0;
  const running = steps.find((s) => s.status === "running");
  const lastUpdated = steps.reduce<string | undefined>((acc, s) => {
    if (!s.updated_at) return acc;
    if (!acc) return s.updated_at;
    return Date.parse(s.updated_at) > Date.parse(acc) ? s.updated_at : acc;
  }, undefined);

  if (total === 0) {
    return (
      <div className="tsl-scroll tsl-console-panel">
        <div className="tsl-empty">尚未生成计划，发送任务后自动展开</div>
      </div>
    );
  }

  return (
    <div className="tsl-scroll tsl-console-panel">
      <div className="tsl-plan-head">
        <div className="tsl-plan-head-row">
          <span className="tsl-plan-head-title">
            计划 <span className="tsl-mono">{done}/{total}</span>
          </span>
          <span className="tsl-plan-pct tsl-mono">{pct}%</span>
        </div>
        <div className="tsl-bar">
          <i className={running ? "run" : ""} style={{ width: `${Math.max(2, pct)}%` }} />
        </div>
        <div className="tsl-plan-current" aria-live="polite">
          {running ? (
            <>
              <span>进行中</span>
              <span className="tsl-plan-current-title">{running.title}</span>
            </>
          ) : (
            <span>当前无执行步骤</span>
          )}
        </div>
      </div>

      <div className="tsl-plan-list">
        {steps.map((step) => {
          const hasDetail = Boolean(step.detail);
          const isOpen = hasDetail && (expandedId ? expandedId === step.id : step.status === "running");
          return (
            <div
              key={step.id}
              className={`tsl-plan-step tsl-plan-step-${step.status}`}
              style={hasDetail ? { cursor: "pointer" } : undefined}
              onClick={
                hasDetail
                  ? () => setExpandedId((cur) => (cur === step.id ? "__none__" : step.id))
                  : undefined
              }
            >
              <span className="tsl-plan-node">
                {step.status === "running" ? <i className="tsl-dot run" /> : NODE_GLYPH[step.status]}
              </span>
              <div className="tsl-plan-body">
                <div className="tsl-plan-title-row">
                  <span className="tsl-plan-title">{step.title}</span>
                  {step.owner && <span className="tsl-chip">{displayAgentName(step.owner)}</span>}
                </div>
                {isOpen && <div className="tsl-plan-detail">{step.detail}</div>}
              </div>
            </div>
          );
        })}
      </div>

      <div className="tsl-plan-foot">最近更新 · {fmtRelative(lastUpdated)}</div>
    </div>
  );
}
