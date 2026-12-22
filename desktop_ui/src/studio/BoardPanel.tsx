// 右栏 · 任务板：v3.2 PaperHarness 的并行任务队列
import type { StudioModel } from "./contract";
import { displayAgentName } from "./agentNames";
import type { BoardTask } from "./types";

const KIND_LABEL: Record<string, string> = {
  draft: "撰写",
  review: "审稿",
  verify: "核验",
  research: "调研",
  patch: "补丁",
  audit: "审计",
  figure: "图表",
};

const STATUS_LABEL: Record<BoardTask["status"], string> = {
  pending: "待执行",
  running: "进行中",
  done: "完成",
  failed: "失败",
  blocked: "阻塞",
  cancelled: "取消",
};

const STATUS_TONE: Record<BoardTask["status"], string> = {
  pending: "",
  running: "run",
  done: "ok",
  failed: "err",
  blocked: "warn",
  cancelled: "",
};

const STATUS_RANK: Record<BoardTask["status"], number> = {
  running: 0,
  failed: 1,
  blocked: 2,
  pending: 3,
  done: 4,
  cancelled: 5,
};

function updatedAtMs(task: BoardTask): number {
  const ms = Date.parse(task.updated_at);
  return Number.isNaN(ms) ? 0 : ms;
}

export function BoardPanel({ model }: { model: StudioModel }) {
  const board = model.state.board;

  if (board.length === 0) {
    return (
      <div className="tsl-scroll tsl-console-panel">
        <div className="tsl-empty">尚无任务，发起一次并行撰写后自动生成</div>
      </div>
    );
  }

  const doneIds = new Set(board.filter((t) => t.status === "done").map((t) => t.id));
  const pendingDeps = (task: BoardTask): string[] =>
    (task.blocked_by || []).filter((id) => !doneIds.has(id));
  const isReady = (task: BoardTask): boolean =>
    task.status === "pending" && pendingDeps(task).length === 0;

  const running = board.filter((t) => t.status === "running").length;
  const failed = board.filter((t) => t.status === "failed").length;
  const ready = board.filter(isReady).length;

  const ordered = [...board].sort((a, b) => {
    const rank = (STATUS_RANK[a.status] ?? 9) - (STATUS_RANK[b.status] ?? 9);
    if (rank !== 0) return rank;
    return updatedAtMs(b) - updatedAtMs(a);
  });

  return (
    <div className="tsl-scroll tsl-console-panel">
      <div className="tsl-board-head">
        <div className="tsl-board-head-row">
          <span className="tsl-board-head-title">
            任务板 <span className="tsl-mono">{board.length}</span>
          </span>
        </div>
        <div className="tsl-board-summary">
          <span className="tsl-chip mono">总数 {board.length}</span>
          <span className={`tsl-chip mono ${running > 0 ? "run" : ""}`}>进行中 {running}</span>
          <span className={`tsl-chip mono ${ready > 0 ? "ok" : ""}`}>就绪 {ready}</span>
          <span className={`tsl-chip mono ${failed > 0 ? "err" : ""}`}>失败 {failed}</span>
        </div>
      </div>

      <div className="tsl-board-list">
        {ordered.map((task) => {
          const deps = pendingDeps(task);
          const dimmed = task.status === "blocked" || (deps.length > 0 && task.status !== "done");
          return (
            <div
              key={task.id}
              className={`tsl-board-card tsl-board-card-${task.status} ${
                dimmed ? "tsl-board-card-dim" : ""
              }`}
            >
              <div className="tsl-board-row">
                <span className="tsl-chip tsl-board-kind">
                  {KIND_LABEL[task.kind] || task.kind}
                </span>
                <span className="tsl-board-subject" title={task.subject}>
                  {task.subject}
                </span>
                <span className={`tsl-chip ${STATUS_TONE[task.status]}`}>
                  {STATUS_LABEL[task.status] || task.status}
                </span>
              </div>
              <div className="tsl-board-meta">
                {task.owner && <span className="tsl-board-owner">{displayAgentName(task.owner)}</span>}
                <span className="tsl-board-rev tsl-mono">r{task.revision}</span>
                {task.attempts > 0 && <span className="tsl-chip warn">重试 {task.attempts}</span>}
                {(task.write_scope || []).length > 0 && (
                  <span className="tsl-board-scope tsl-mono" title={(task.write_scope || []).join(", ")}>
                    {(task.write_scope || []).join(", ")}
                  </span>
                )}
              </div>
              {deps.length > 0 && (
                <div className="tsl-board-deps">依赖: {deps.join(", ")}</div>
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}
