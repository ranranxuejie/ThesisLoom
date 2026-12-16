// 应用外壳：顶部视图标签（唯一导航）+ 项目栏 + 中栏 + 右栏 + 三项状态栏。
import { useCallback, useEffect, useMemo, useState } from "react";
import type { StudioModel } from "./contract";
import { ChatCenter } from "./ChatCenter";
import { CommandPalette } from "./CommandPalette";
import { CanvasView } from "./CanvasView";
import { EvidenceView, PublishView, ReviewView } from "./CenterSubViews";
import { LeftSidebar } from "./LeftSidebar";
import { RunConsole } from "./RunConsole";
import { AttachmentsView } from "./AttachmentsView";
import { SettingsView } from "./SettingsView";
import { StandardsView } from "./StandardsView";
import { shellAction } from "./shell";
import type { ModelRouting, StudioView } from "./types";

const VIEW_TABS: Array<{ id: StudioView; label: string; hint: string }> = [
  { id: "chat", label: "对话", hint: "与写作 agent 协作（Ctrl+1）" },
  { id: "canvas", label: "论文画布", hint: "文档树：自由标题、折叠、逐块编辑（Ctrl+2）" },
  { id: "evidence", label: "证据", hint: "论点-证据核验（Ctrl+3）" },
  { id: "review", label: "审稿", hint: "3 视角盲审与 Rebuttal（Ctrl+4）" },
  { id: "publish", label: "导出", hint: "Markdown / LaTeX / DOCX / BibTeX（Ctrl+5）" },
  { id: "standards", label: "写作规范", hint: "写作套路、审稿框架、长期记忆（Ctrl+6）" },
  { id: "settings", label: "设置", hint: "模型、上下文预算、超参数、字号（Ctrl+7）" },
];

function fmtTokens(n: number): string {
  if (!n) return "0";
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return String(n);
}

export function AppShell({
  model,
  applyRouting,
}: {
  model: StudioModel;
  applyRouting?: (routing: ModelRouting) => void;
}) {
  const { state, actions, runtime, theme, onToggleTheme, desktopShell, settings } = model;
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [sideCollapsed, setSideCollapsed] = useState(
    () => typeof window !== "undefined" && window.innerWidth <= 900,
  );
  const [consoleCollapsed, setConsoleCollapsed] = useState(
    () => typeof window !== "undefined" && window.innerWidth <= 1180,
  );
  const [toast, setToast] = useState("");

  // 字号：整体缩放界面（设置页可实时拖动）
  useEffect(() => {
    document.documentElement.style.setProperty("--tsl-zoom", String(settings.font_scale || 1.15));
  }, [settings.font_scale]);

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
      } else if (meta && /^[1-7]$/.test(e.key)) {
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

  const ctxPct = Math.min(100, Math.max(1, Math.round(ctx.utilization_pct || 0)));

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
          <span className="tsl-crumb-project">{project || "未选择项目"}</span>
          {title && (
            <>
              <span className="tsl-crumb-sep">/</span>
              <span className="tsl-crumb-title">{title}</span>
            </>
          )}
          <span className={`tsl-chip ${mode === "revision" ? "warn" : mode === "polish" ? "ok" : "run"}`}>
            {mode === "drafting" ? "初稿撰写" : mode === "revision" ? "大修改稿" : "终稿润色"}
          </span>
        </div>

        <div className="tsl-topbar-right">
          <button
            className="tsl-btn ghost"
            onClick={() => setPaletteOpen(true)}
            title="命令面板 (Ctrl/⌘+K)"
            aria-label="打开命令面板"
          >
            ⌘K
          </button>
          <button
            className="tsl-btn ghost tsl-topbar-model"
            title={`${routingText} · 点击进入设置`}
            onClick={() => actions.setView("settings")}
          >
            <i className="tsl-dot run" />
            {leadModel}
          </button>
          <button
            className="tsl-btn ghost icon"
            title={theme === "mono-light" ? "切换深色" : "切换浅色"}
            aria-label="切换主题"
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
        />

        <main className="tsl-main">
          <div className="tsl-viewtabs" role="tablist" aria-label="主视图">
            {VIEW_TABS.map((t) => (
              <button
                key={t.id}
                role="tab"
                aria-selected={state.activeView === t.id}
                className={`tsl-viewtab ${state.activeView === t.id ? "active" : ""}`}
                title={t.hint}
                onClick={() => {
                  actions.setView(t.id);
                  if (t.id === "standards") void actions.loadStandards();
                }}
              >
                {t.label}
                {t.id === "canvas" && pendingPatches > 0 && (
                  <span className="tsl-chip warn" style={{ marginLeft: 5 }}>
                    {pendingPatches}
                  </span>
                )}
                {t.id === "review" && (bb?.review_rounds?.length || 0) > 0 && (
                  <span className="tsl-chip mono" style={{ marginLeft: 5 }}>
                    {bb?.review_rounds?.length}
                  </span>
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
            {state.activeView === "standards" && <StandardsView model={model} />}
            {state.activeView === "attachments" && <AttachmentsView model={model} />}
            {state.activeView === "settings" && <SettingsView model={model} />}
            {!bb &&
              state.activeView !== "settings" &&
              state.activeView !== "standards" &&
              state.activeView !== "attachments" && (
                <div className="tsl-empty">正在连接工作区…</div>
              )}
          </div>
        </main>

        <RunConsole model={model} collapsed={consoleCollapsed} onToggleCollapse={() => setConsoleCollapsed((v) => !v)} />
      </div>

      <footer className="tsl-statusbar">
        <span className="tsl-status-item">
          <i className={`tsl-dot ${statusTone}`} />
          {statusText}
          {state.streaming.activity ? <span className="tsl-status-activity"> · {state.streaming.activity}</span> : null}
        </span>
        <button
          className="tsl-status-item tsl-status-ctx"
          title={`上下文占用 ${ctx.estimated_tokens} / ${ctx.budget_tokens} tokens，点击查看明细`}
          onClick={() => actions.setConsoleTab("context")}
        >
          <span className="tsl-bar tsl-bar-wide">
            <i
              className={ctxPct >= 85 ? "err" : ctxPct >= 65 ? "warn" : "run"}
              style={{ width: `${ctxPct}%` }}
            />
          </span>
          <span className="tsl-mono">
            {fmtTokens(ctx.estimated_tokens)}/{fmtTokens(ctx.budget_tokens)}
          </span>
        </button>
        <span className="tsl-status-item tsl-mono grow">
          {state.ws ? "SSE 已连接" : "SSE 未连接"}
          {bb?.trace_id ? ` · trace ${bb.trace_id.slice(0, 8)}` : ""}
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
          if (view === "standards") void actions.loadStandards();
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
        onUpload={() => {
          setPaletteOpen(false);
          actions.toast("把文件直接拖进对话框，或点输入框左侧「附件」");
        }}
      />

      {toast && (
        <div className="tsl-toast" role="status">
          {toast}
        </div>
      )}
    </div>
  );
}

export { fmtTokens };
