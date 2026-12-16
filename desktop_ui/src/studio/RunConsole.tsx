// 右栏 Run Console：计划 / 智能体 / 任务 / 上下文 / 记忆 / 轨迹
import type { RunConsoleProps } from "./contract";
import { BoardPanel } from "./BoardPanel";
import { ContextPanel } from "./ContextPanel";
import { MemoryPanel } from "./MemoryPanel";
import { PlanPanel } from "./PlanPanel";
import { SubagentPanel } from "./SubagentPanel";
import { TracePanel } from "./TracePanel";
import type { ConsoleTab } from "./types";

const TABS: ReadonlyArray<{ id: ConsoleTab; label: string }> = [
  { id: "plan", label: "计划" },
  { id: "agents", label: "智能体" },
  { id: "board", label: "任务" },
  { id: "context", label: "上下文" },
  { id: "memory", label: "记忆" },
  { id: "trace", label: "轨迹" },
];

export function RunConsole({ model, collapsed, onToggleCollapse }: RunConsoleProps) {
  const { state, actions } = model;

  const totalSteps = state.plan.length;
  const doneSteps = state.plan.filter((s) => s.status === "done").length;
  const runningAgents = state.subagents.filter((s) => s.status === "running").length;
  const runningTasks = state.board.filter((t) => t.status === "running").length;
  const pendingPatches = (state.ws?.blackboard.patches || []).filter((p) => p.status === "pending").length;
  const utilization = Math.round(state.context.utilization_pct || 0);
  const spanCount = state.traces?.span_count ?? state.traces?.spans.length ?? 0;

  const badgeOf = (tab: ConsoleTab): string => {
    if (tab === "plan") return totalSteps > 0 ? `${doneSteps}/${totalSteps}` : "";
    if (tab === "agents") return runningAgents > 0 ? String(runningAgents) : "";
    if (tab === "board") return runningTasks > 0 ? String(runningTasks) : "";
    if (tab === "memory") return state.memory.length > 0 ? String(state.memory.length) : "";
    if (tab === "trace") return spanCount > 0 ? String(spanCount) : "";
    return "";
  };

  const utilTone = utilization >= 85 ? "err" : utilization >= 65 ? "warn" : "";

  return (
    <aside className={`tsl-console ${collapsed ? "is-collapsed" : ""}`}>
      <div className="tsl-console-tabs">
        {TABS.map((tab) => {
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
      </div>

      <div className="tsl-console-overview">
        <span className={`tsl-chip mono ${runningAgents > 0 ? "run" : ""}`}>
          运行 {runningAgents}
        </span>
        <span className="tsl-chip mono">
          计划 {doneSteps}/{totalSteps}
        </span>
        <span className={`tsl-chip mono ${utilTone}`}>上下文 {utilization}%</span>
        <span className={`tsl-chip mono ${pendingPatches > 0 ? "warn" : ""}`}>
          待审 Diff {pendingPatches}
        </span>
        <button
          className="tsl-btn ghost icon tsl-console-collapse"
          title="收起右栏 (Ctrl/⌘+J)"
          onClick={onToggleCollapse}
        >
          ▥
        </button>
      </div>

      <div className="tsl-console-body">
        {/* key 变化触发一次短促淡入，避免右栏切 tab 时内容硬切 */}
        <div key={state.consoleTab} className="tsl-console-pane">
          {state.consoleTab === "plan" && <PlanPanel model={model} />}
          {state.consoleTab === "agents" && <SubagentPanel model={model} />}
          {state.consoleTab === "board" && <BoardPanel model={model} />}
          {state.consoleTab === "context" && <ContextPanel model={model} />}
          {state.consoleTab === "memory" && <MemoryPanel model={model} />}
          {state.consoleTab === "trace" && <TracePanel model={model} />}
        </div>
      </div>
    </aside>
  );
}
