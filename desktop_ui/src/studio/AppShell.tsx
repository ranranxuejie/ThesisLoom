import { useCallback, useEffect, useMemo, useState } from "react";
import type { StudioModel } from "./contract";
import { ChatCenter } from "./ChatCenter";
import { CommandPalette } from "./CommandPalette";
import { CanvasView } from "./CanvasView";
import { EvidenceView, PublishView, ReviewView } from "./CenterSubViews";
import { LeftSidebar } from "./LeftSidebar";
import { ModelPicker } from "./ModelPicker";
import { RunConsole } from "./RunConsole";
import { shellAction } from "./shell";
import type { ModelRouting, StudioView } from "./types";

const VIEW_TABS: Array<{ id: StudioView; label: string; hint: string }> = [
  { id: "chat", label: "对话", hint: "与 Lead Architect 协作" },
  { id: "canvas", label: "论文画布", hint: "逐节编辑与 Diff 审阅" },
  { id: "evidence", label: "证据图谱", hint: "论点-证据核验" },
  { id: "review", label: "审稿", hint: "3 视角盲审与 Rebuttal" },
  { id: "publish", label: "导出", hint: "图表与格式导出" },
];

function fmtTokens(n: number): string {
  if (!n) return "0";
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return String(n);
}

function fmtDuration(ms: number): string {
  if (ms < 1000) return `${ms}ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`;
  return `${Math.floor(ms / 60000)}m${Math.round((ms % 60000) / 1000)}s`;
}

export function AppShell({
  model,
  applyRouting,
}: {
  model: StudioModel;
  /** 双模型路由保存成功后的回调；由 StudioApp 统一更新 runtime 与 localStorage */
  applyRouting?: (routing: ModelRouting) => void;
}) {
  const { state, actions, runtime, theme, onToggleTheme, onOpenSettings, onOpenProfile, desktopShell } = model;
  const [paletteOpen, setPaletteOpen] = useState(false);
  // 窄屏默认把右栏收成抽屉、再窄把左栏也收成抽屉，避免遮住对话区
  const [sideCollapsed, setSideCollapsed] = useState(
    () => typeof window !== "undefined" && window.innerWidth <= 900,
  );
  const [consoleCollapsed, setConsoleCollapsed] = useState(
    () => typeof window !== "undefined" && window.innerWidth <= 1180,
  );
  const [toast, setToast] = useState("");

  useEffect(() => {
    const onResize = () => {
      if (window.innerWidth <= 1180) setConsoleCollapsed(true);
      if (window.innerWidth <= 900) setSideCollapsed(true);
    };
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);

  const bb = state.ws?.blackboard;
  const project = state.project || bb?.project_slug || "";
  const mode = bb?.mode || "drafting";
  const title = bb?.title || "";
  const pendingPatches = (bb?.patches || []).filter((p) => p.status === "pending").length;
  const ctx = state.context;
  const harness = state.harness;

  useEffect(() => {
    if (!state.error) return;
    setToast(state.error);
    const t = setTimeout(() => setToast(""), 4200);
    return () => clearTimeout(t);
  }, [state.error]);

  const onNewProject = useCallback(() => {
    const nm = window.prompt("新建或打开项目名称（英文/数字/下划线）：");
    if (nm) void actions.createProject(nm);
  }, [actions]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const meta = e.metaKey || e.ctrlKey;
      if (meta && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((v) => !v);
      } else if (meta && e.key.toLowerCase() === "b") {
        e.preventDefault();
        setSideCollapsed((v) => !v);
      } else if (meta && e.key.toLowerCase() === "j") {
        e.preventDefault();
        setConsoleCollapsed((v) => !v);
      } else if (e.key === "Escape") {
        setPaletteOpen(false);
      } else if (meta && /^[1-5]$/.test(e.key)) {
        e.preventDefault();
        const tab = VIEW_TABS[Number(e.key) - 1];
        if (tab) actions.setView(tab.id);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [actions]);

  const running = state.running || Boolean(state.streaming.text) || Boolean(state.streaming.activity);
  const statusTone = state.error ? "err" : running ? "run" : "ok";
  const statusText = state.error ? "异常" : running ? "运行中" : "空闲";

  const handleRoutingSaved = useCallback(
    (routing: ModelRouting) => {
      if (applyRouting) applyRouting(routing);
      else void actions.refresh();
    },
    [applyRouting, actions],
  );

  const leadModel = runtime.model || "未配置模型";
  const workerModel = runtime.worker_model || "";
  const routingText = workerModel ? `规划 ${leadModel} · 执行 ${workerModel}` : `规划 ${leadModel}`;

  const bodyClass = useMemo(
    () =>
      ["tsl-body", sideCollapsed ? "is-side-collapsed" : "", consoleCollapsed ? "is-console-collapsed" : ""]
        .filter(Boolean)
        .join(" "),
    [sideCollapsed, consoleCollapsed],
  );

  return (
    <div className="tsl-app">
      <header
        className={`tsl-topbar ${desktopShell ? "drag-region" : ""}`}
        onPointerDown={(e) => {
          if (!desktopShell || e.button !== 0) return;
          if ((e.target as HTMLElement).closest("button, select, input, a, [role=button]")) return;
          shellAction("drag");
        }}
        onDoubleClick={(e) => {
          if (!desktopShell) return;
          if ((e.target as HTMLElement).closest("button, select, input, a, [role=button]")) return;
          shellAction("maximize");
        }}
      >
        <div className="tsl-brand">
          <span className="tsl-brand-mark">TL</span>
          <span>ThesisLoom</span>
        </div>

        <div className="tsl-crumbs">
          <span className="tsl-crumb-sep">/</span>
          <span className="tsl-crumb-project">{project || "未选择项目"}</span>
          {title && (
            <>
              <span className="tsl-crumb-sep">▸</span>
              <span className="tsl-crumb-title">{title}</span>
            </>
          )}
          <span className={`tsl-chip ${mode === "revision" ? "warn" : mode === "polish" ? "ok" : "run"}`}>
            {mode === "drafting" ? "初稿撰写" : mode === "revision" ? "大修改稿" : "终稿润色"}
          </span>
        </div>

        <div className="tsl-topbar-right">
          <button className="tsl-btn ghost" onClick={() => setPaletteOpen(true)} title="命令面板 (Ctrl/⌘+K)">
            <span>⌘K</span>
          </button>
          <ModelPicker
            project={project}
            runtime={runtime}
            usage={state.ws?.model_usage}
            onSaved={handleRoutingSaved}
            onClose={() => undefined}
            onToast={actions.toast}
          />
          <button
            className="tsl-btn ghost icon"
            title="收起/展开左栏 (Ctrl/⌘+B)"
            onClick={() => setSideCollapsed((v) => !v)}
          >
            ▤
          </button>
          <button
            className="tsl-btn ghost icon"
            title="收起/展开右栏 (Ctrl/⌘+J)"
            onClick={() => setConsoleCollapsed((v) => !v)}
          >
            ▥
          </button>
          <button className="tsl-btn ghost icon" title="写作规范" onClick={onOpenProfile}>
            ✎
          </button>
          <button className="tsl-btn ghost icon" title="模型设置" onClick={onOpenSettings}>
            ⚙
          </button>
          <button
            className="tsl-btn ghost icon"
            title={theme === "mono-light" ? "切换深色" : "切换浅色"}
            onClick={onToggleTheme}
          >
            {theme === "mono-light" ? "◐" : "◑"}
          </button>
          {desktopShell && (
            <div className="tsl-win-controls">
              <button className="tsl-win-btn" title="最小化" onClick={() => shellAction("minimize")}>
                —
              </button>
              <button className="tsl-win-btn" title="最大化" onClick={() => shellAction("maximize")}>
                □
              </button>
              <button className="tsl-win-btn close" title="关闭" onClick={() => shellAction("close")}>
                ✕
              </button>
            </div>
          )}
        </div>
      </header>

      <div className={bodyClass}>
        <LeftSidebar
          model={model}
          projects={state.ws?.projects || []}
          collapsed={sideCollapsed}
          onToggleCollapse={() => setSideCollapsed((v) => !v)}
          onOpenPalette={() => setPaletteOpen(true)}
        />

        <main className="tsl-main">
          <div className="tsl-viewtabs">
            {VIEW_TABS.map((t) => (
              <button
                key={t.id}
                className={`tsl-viewtab ${state.activeView === t.id ? "active" : ""}`}
                title={t.hint}
                onClick={() => actions.setView(t.id)}
              >
                {t.label}
                {t.id === "canvas" && pendingPatches > 0 && <span className="tsl-chip warn" style={{ marginLeft: 5 }}>{pendingPatches} Diff</span>}
                {t.id === "review" && (bb?.review_rounds?.length || 0) > 0 && (
                  <span className="tsl-chip mono" style={{ marginLeft: 5 }}>{bb?.review_rounds?.length} 轮</span>
                )}
              </button>
            ))}
            <div className="tsl-viewtabs-right">
              {running && (
                <button className="tsl-btn danger" onClick={actions.cancel}>
                  ■ 中断
                </button>
              )}
            </div>
          </div>

          {/* key 变化触发一次克制的入场过渡（淡入 + 轻微上浮 + 2px 模糊消除） */}
          <div key={state.activeView} className="tsl-viewpane">
            {state.activeView === "chat" && <ChatCenter model={model} onOpenView={actions.setView} />}
            {state.activeView === "canvas" && <CanvasView model={model} />}
            {state.activeView === "evidence" && bb && <EvidenceView bb={bb} />}
            {state.activeView === "review" && bb && (
              <ReviewView bb={bb} runtime={runtime} onRefresh={() => void actions.refresh()} onToast={actions.toast} />
            )}
            {state.activeView === "publish" && bb && (
              <PublishView bb={bb} runtime={runtime} onRefresh={() => void actions.refresh()} onToast={actions.toast} />
            )}
            {!bb && <div className="tsl-empty">正在连接工作区…</div>}
          </div>
        </main>

        <RunConsole model={model} collapsed={consoleCollapsed} onToggleCollapse={() => setConsoleCollapsed((v) => !v)} />
      </div>

      <footer className="tsl-statusbar">
        <span className="tsl-status-item">
          <i className={`tsl-dot ${statusTone}`} />
          {statusText}
        </span>
        <span className="tsl-status-item">{mode}</span>
        <span className="tsl-status-item tsl-modelpop-status" title={routingText}>
          {routingText}
        </span>
        <span className="tsl-status-item" title="上下文占用 / 预算">
          <span className="tsl-bar" style={{ width: 54 }}>
            <i
              className={ctx.utilization_pct >= 85 ? "err" : ctx.utilization_pct >= 65 ? "warn" : "run"}
              style={{ width: `${Math.min(100, Math.max(2, ctx.utilization_pct))}%` }}
            />
          </span>
          <span className="tsl-mono">
            {fmtTokens(ctx.estimated_tokens)}/{fmtTokens(ctx.budget_tokens)}
          </span>
        </span>
        <span className="tsl-status-item tsl-mono">${harness.cost_usd.toFixed(4)}</span>
        <span className="tsl-status-item">工具 {harness.total_tool_calls}</span>
        <span className="tsl-status-item">重试 {harness.total_retries}</span>
        <span className="tsl-status-item">压缩 {ctx.compaction_count}</span>
        <span className="tsl-status-item grow">
          {state.streaming.activity ? `▸ ${state.streaming.activity}` : bb?.trace_id ? `trace ${bb.trace_id}` : ""}
        </span>
        <span className="tsl-status-item">
          <i className={`tsl-dot ${state.ws ? "ok" : "warn"}`} />
          SSE {state.ws ? "已连接" : "未连接"}
        </span>
      </footer>

      <CommandPalette
        open={paletteOpen}
        onClose={() => setPaletteOpen(false)}
        projects={state.ws?.projects || []}
        currentProject={project}
        onOpenProject={(name) => {
          void actions.switchProject(name);
          setPaletteOpen(false);
        }}
        onOpenView={(view) => {
          actions.setView(view);
          setPaletteOpen(false);
        }}
        onOpenSettings={() => {
          onOpenSettings();
          setPaletteOpen(false);
        }}
        onOpenProfile={() => {
          onOpenProfile();
          setPaletteOpen(false);
        }}
        onToggleTheme={() => {
          onToggleTheme();
          setPaletteOpen(false);
        }}
        onNewProject={() => {
          setPaletteOpen(false);
          onNewProject();
        }}
        onRefresh={() => {
          void actions.refresh();
          setPaletteOpen(false);
        }}
        onRetryLast={() => {
          void actions.retryLast();
          setPaletteOpen(false);
        }}
      />

      {toast && (
        <div
          style={{
            position: "fixed",
            bottom: 40,
            left: "50%",
            transform: "translateX(-50%)",
            background: "#09090b",
            color: "#fafafa",
            border: "1px solid #3f3f46",
            borderRadius: 8,
            padding: "7px 14px",
            fontSize: 12,
            zIndex: 95,
            boxShadow: "0 8px 24px rgba(0,0,0,0.28)",
          }}
        >
          {toast}
        </div>
      )}
    </div>
  );
}

export { fmtDuration, fmtTokens };
