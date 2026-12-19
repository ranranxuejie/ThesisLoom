// 右栏 Run Console：默认只展示科研作者关心的 3 个标签（计划 / 附件 / 记忆），工程诊断标签按需展开
import { useState } from "react";
import type { RunConsoleProps } from "./contract";
import { AttachmentLibrary } from "./AttachmentTray";
import { BoardPanel } from "./BoardPanel";
import { ContextPanel } from "./ContextPanel";
import { MemoryPanel } from "./MemoryPanel";
import { PlanPanel } from "./PlanPanel";
import { SubagentPanel } from "./SubagentPanel";
import { TracePanel } from "./TracePanel";
import type { ConsoleTab } from "./types";

const CORE_TABS: ReadonlyArray<{ id: ConsoleTab; label: string }> = [
  { id: "plan", label: "进度" },
  { id: "attachments", label: "附件" },
  { id: "memory", label: "记忆" },
];

const DEV_TABS: ReadonlyArray<{ id: ConsoleTab; label: string }> = [
  { id: "agents", label: "智能体" },
  { id: "board", label: "任务" },
  { id: "context", label: "上下文" },
  { id: "trace", label: "轨迹" },
];

const DEV_IDS = new Set<ConsoleTab>(["agents", "board", "context", "trace"]);

export function RunConsole({ model, collapsed, onToggleCollapse }: RunConsoleProps) {
  const { state, actions } = model;
  const [devOpen, setDevOpen] = useState(false);
  const showDev = devOpen || DEV_IDS.has(state.consoleTab);
  const tabs = showDev ? [...CORE_TABS, ...DEV_TABS] : CORE_TABS;

  const totalSteps = state.plan.length;
  const doneSteps = state.plan.filter((s) => s.status === "done").length;
  const runningAgents = state.subagents.filter((s) => s.status === "running").length;
  const runningTasks = state.board.filter((t) => t.status === "running").length;
  const spanCount = state.traces?.span_count ?? state.traces?.spans.length ?? 0;

  const badgeOf = (tab: ConsoleTab): string => {
    if (tab === "plan") return totalSteps > 0 ? `${doneSteps}/${totalSteps}` : "";
    if (tab === "agents") return runningAgents > 0 ? String(runningAgents) : "";
    if (tab === "board") return runningTasks > 0 ? String(runningTasks) : "";
    if (tab === "memory") return state.memory.length > 0 ? String(state.memory.length) : "";
    if (tab === "attachments") return state.attachments.length > 0 ? String(state.attachments.length) : "";
    if (tab === "trace") return spanCount > 0 ? String(spanCount) : "";
    return "";
  };

  if (collapsed) {
    return (
      <aside className="tsl-console is-collapsed">
        <button
          className="tsl-console-expand"
          title="展开右栏 (Ctrl/⌘+J)"
          aria-label="展开右栏"
          onClick={onToggleCollapse}
        >
          ‹
        </button>
      </aside>
    );
  }

  return (
    <aside className="tsl-console">
      <div className="tsl-console-tabs">
        {tabs.map((tab) => {
          const badge = badgeOf(tab.id);
          return (
            <button
              key={tab.id}
              className={`tsl-console-tab ${state.consoleTab === tab.id ? "active" : ""}`}
              onClick={() => actions.setConsoleTab(tab.id)}
            >
              {tab.label}
              {badge && <span className="tsl-tab-badge">{badge}</span>}
            </button>
          );
        })}
        <button
          className={`tsl-btn ghost tsl-console-devbtn ${showDev ? "active" : ""}`}
          title={showDev ? "隐藏工程师诊断标签（智能体/任务/上下文/轨迹）" : "展开工程师诊断标签"}
          onClick={() => {
            if (showDev && DEV_IDS.has(state.consoleTab)) actions.setConsoleTab("plan");
            setDevOpen(!showDev);
          }}
        >
          {showDev ? "精简" : "诊断"}
        </button>
        <button
          className="tsl-btn ghost icon tsl-console-collapse"
          title="收起右栏 (Ctrl/⌘+J)"
          aria-label="收起右栏"
          onClick={onToggleCollapse}
        >
          ›
        </button>
      </div>

      <div className="tsl-console-body">
        <div key={state.consoleTab} className="tsl-console-pane">
          {state.consoleTab === "plan" && <PlanPanel model={model} />}
          {state.consoleTab === "agents" && <SubagentPanel model={model} />}
          {state.consoleTab === "board" && <BoardPanel model={model} />}
          {state.consoleTab === "context" && <ContextPanel model={model} />}
          {state.consoleTab === "memory" && <MemoryPanel model={model} />}
          {state.consoleTab === "attachments" && <AttachmentLibrary model={model} />}
          {state.consoleTab === "trace" && <TracePanel model={model} />}
        </div>
      </div>
    </aside>
  );
}
