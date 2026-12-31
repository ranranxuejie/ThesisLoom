// 应用外壳：顶部视图标签（唯一导航）+ 项目栏 + 中栏 + 右栏 + 三项状态栏。
import { Fragment, useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { CSSProperties, PointerEvent as ReactPointerEvent } from "react";
import type { StudioModel } from "./contract";
import { ChatCenter } from "./ChatCenter";
import { CommandPalette } from "./CommandPalette";
import { CanvasView } from "./CanvasView";
import { EvidenceView, PublishView } from "./CenterSubViews";
import { LeftSidebar } from "./LeftSidebar";
import { RunConsole } from "./RunConsole";
import { AttachmentsView } from "./AttachmentsView";
import { SettingsView } from "./SettingsView";
import { StandardsView } from "./StandardsView";
import { AdminView } from "./AdminView";
import { AboutView } from "./AboutView";
import { FeedbackModal } from "./FeedbackModal";
import { BrandLogo } from "./BrandLogo";
import { shellAction } from "./shell";
import type { ModelRouting, ProjectPreset, StudioView } from "./types";

const VIEW_TABS: Array<{
  id: StudioView;
  label: string;
  hint: string;
  shortcut?: string;
  adminOnly?: boolean;
}> = [
  { id: "chat", label: "对话", hint: "对话与人机协作主界面（Ctrl+1）；同时选中论文画布时并排，再次点击取消选中", shortcut: "1" },
  { id: "canvas", label: "论文画布", hint: "文档树：自由标题、折叠、逐块编辑（Ctrl+2）；同时选中对话时并排，再次点击取消选中", shortcut: "2" },
  { id: "attachments", label: "附件库", hint: "上传实验材料、代码与 BibTeX（Ctrl+3）", shortcut: "3" },
  { id: "evidence", label: "证据", hint: "参考文献与论点-证据核验（Ctrl+4）", shortcut: "4" },
  { id: "publish", label: "排版准备", hint: "作者元数据、期刊模板与 PDF / Markdown / LaTeX / DOCX 导出（Ctrl+5）", shortcut: "5" },
  { id: "standards", label: "写作规范", hint: "写作套路、审稿框架、长期记忆（Ctrl+6）", shortcut: "6" },
  { id: "settings", label: "设置", hint: "模型、思考深度、上下文预算、超参数与外观（Ctrl+7）", shortcut: "7" },
  { id: "admin", label: "管理后台", hint: "查看所有用户与项目（仅管理员，Ctrl+8）", shortcut: "8", adminOnly: true },
  { id: "about", label: "关于", hint: "版本号、应用简介、开发者与源代码" },
];

const PRIMARY_TAB_IDS = new Set<StudioView>([
  "chat",
  "canvas",
  "attachments",
  "evidence",
  "publish",
  "standards",
  "settings",
]);

const SIDE_WIDTH_MIN = 220;
const SIDE_WIDTH_MAX = 400;
const SIDE_WIDTH_KEY = "thesisloom:side-width";
const CONSOLE_WIDTH_MIN = 260;
const CONSOLE_WIDTH_MAX = 640;
const CONSOLE_WIDTH_KEY = "thesisloom:console-width";

function defaultSideWidth(): number {
  if (typeof window === "undefined") return 268;
  return window.innerWidth <= 1440 ? 236 : 268;
}

function clampSideWidth(value: number): number {
  if (!Number.isFinite(value)) return defaultSideWidth();
  return Math.min(SIDE_WIDTH_MAX, Math.max(SIDE_WIDTH_MIN, Math.round(value)));
}

function defaultConsoleWidth(): number {
  if (typeof window === "undefined") return 344;
  return window.innerWidth <= 1440 ? 312 : 344;
}

function clampConsoleWidth(value: number): number {
  if (!Number.isFinite(value)) return defaultConsoleWidth();
  return Math.min(CONSOLE_WIDTH_MAX, Math.max(CONSOLE_WIDTH_MIN, Math.round(value)));
}

const PRESET_CARDS: Array<{ id: ProjectPreset; title: string; desc: string }> = [
  { id: "zh_thesis", title: "中文学位论文", desc: "中文骨架 + GB/T 7714" },
  { id: "zh_journal", title: "中文期刊论文", desc: "中文期刊结构 + GB/T 7714" },
  { id: "en_ieee", title: "IEEE 英文论文", desc: "英文 IMRaD 标准结构" },
  { id: "blank", title: "空白项目", desc: "自定义章节结构" },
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
  const [feedbackOpen, setFeedbackOpen] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false);
  const [newProjOpen, setNewProjOpen] = useState(false);
  const [newProjDraft, setNewProjDraft] = useState("");
  const [newProjPreset, setNewProjPreset] = useState<ProjectPreset>("zh_thesis");
  const [copyOpen, setCopyOpen] = useState(false);
  const [copyName, setCopyName] = useState("my_paper");
  const [copyBusy, setCopyBusy] = useState(false);
  const moreRef = useRef<HTMLDivElement>(null);
  const openFeedback = useCallback(() => setFeedbackOpen(true), []);
  const closeFeedback = useCallback(() => setFeedbackOpen(false), []);
  const [sideCollapsed, setSideCollapsed] = useState(() => {
    if (typeof window === "undefined") return false;
    const saved = localStorage.getItem("thesisloom:side-collapsed");
    if (saved === "1") return true;
    if (saved === "0") return false;
    return window.innerWidth <= 960;
  });
  const [sideWidth, setSideWidth] = useState<number>(() => {
    if (typeof window === "undefined") return 268;
    try {
      const saved = Number(localStorage.getItem(SIDE_WIDTH_KEY));
      if (Number.isFinite(saved) && saved > 0) return clampSideWidth(saved);
    } catch {
      /* ignore */
    }
    return defaultSideWidth();
  });
  const [resizingSide, setResizingSide] = useState(false);
  const sideDragRef = useRef<{ startX: number; startWidth: number } | null>(null);
  const [consoleWidth, setConsoleWidth] = useState<number>(() => {
    if (typeof window === "undefined") return 344;
    try {
      const saved = Number(localStorage.getItem(CONSOLE_WIDTH_KEY));
      if (Number.isFinite(saved) && saved > 0) return clampConsoleWidth(saved);
    } catch {
      /* ignore */
    }
    return defaultConsoleWidth();
  });
  const [resizingConsole, setResizingConsole] = useState(false);
  const consoleDragRef = useRef<{ startX: number; startWidth: number } | null>(null);
  const [consoleCollapsed, setConsoleCollapsed] = useState(() => {
    if (typeof window === "undefined") return false;
    const saved = localStorage.getItem("thesisloom:console-collapsed");
    if (saved === "1") return true;
    if (saved === "0") return false;
    return window.innerWidth <= 1400;
  });

  useEffect(() => {
    try { localStorage.setItem("thesisloom:side-collapsed", sideCollapsed ? "1" : "0"); } catch { /* ignore */ }
  }, [sideCollapsed]);

  useEffect(() => {
    try { localStorage.setItem(SIDE_WIDTH_KEY, String(sideWidth)); } catch { /* ignore */ }
  }, [sideWidth]);

  useEffect(() => {
    try { localStorage.setItem(CONSOLE_WIDTH_KEY, String(consoleWidth)); } catch { /* ignore */ }
  }, [consoleWidth]);

  useEffect(() => {
    try { localStorage.setItem("thesisloom:console-collapsed", consoleCollapsed ? "1" : "0"); } catch { /* ignore */ }
  }, [consoleCollapsed]);
  const [toast, setToast] = useState("");

  // 字号：整体缩放界面（设置页可实时拖动）
  useEffect(() => {
    document.documentElement.style.setProperty("--tsl-zoom", String(settings.font_scale || 1.05));
  }, [settings.font_scale]);

  useEffect(() => {
    const onResize = () => {
      if (window.innerWidth <= 1400) setConsoleCollapsed(true);
      if (window.innerWidth <= 960) setSideCollapsed(true);
    };
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);

  const bb = state.ws?.blackboard;
  const visibleTabs = useMemo(
    () => VIEW_TABS.filter((t) => !t.adminOnly || model.isAdmin),
    [model.isAdmin],
  );
  const project = state.project || bb?.project_slug || "";
  const title = bb?.title || "";
  const readonly = Boolean(state.ws?.readonly);
  const pendingPatches = (bb?.patches || []).filter((p) => p.status === "pending").length;
  const ctx = state.context;

  useEffect(() => {
    if (!state.error) return;
    setToast(state.error);
    const t = setTimeout(() => setToast(""), 4200);
    return () => clearTimeout(t);
  }, [state.error]);

  const onNewProject = useCallback(() => {
    setNewProjDraft("");
    setNewProjPreset("zh_thesis");
    setNewProjOpen(true);
  }, []);

  const submitNewProject = useCallback(() => {
    const nm = newProjDraft.trim();
    if (!nm) return;
    setNewProjOpen(false);
    setNewProjDraft("");
    void actions.createProject(nm, newProjPreset);
  }, [newProjDraft, newProjPreset, actions]);

  const submitCopyProject = useCallback(async () => {
    const name = copyName.trim();
    if (!name || copyBusy) return;
    setCopyBusy(true);
    const ok = await actions.copyDemoProject(name);
    setCopyBusy(false);
    if (ok) {
      setCopyOpen(false);
      setCopyName("my_paper");
    }
  }, [actions, copyBusy, copyName]);

  useEffect(() => {
    if (!moreOpen) return;
    const onDown = (e: MouseEvent) => {
      if (moreRef.current && !moreRef.current.contains(e.target as Node)) setMoreOpen(false);
    };
    document.addEventListener("mousedown", onDown);
    return () => document.removeEventListener("mousedown", onDown);
  }, [moreOpen]);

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
        setMoreOpen(false);
        setNewProjOpen(false);
      } else if (meta && e.key === "8" && !model.isAdmin) {
        e.preventDefault();
        setFeedbackOpen(true);
      } else if (meta && /^[1-8]$/.test(e.key)) {
        e.preventDefault();
        const tab = VIEW_TABS.find((t) => t.shortcut === e.key && (!t.adminOnly || model.isAdmin));
        if (tab) {
          actions.setView(tab.id);
          if (tab.id === "standards") void actions.loadStandards();
        }
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [actions, model.isAdmin]);

  const running = state.running || Boolean(state.streaming.text) || Boolean(state.streaming.activity);
  const statusTone = state.error ? "err" : running ? "run" : "";
  const statusText = state.error ? "异常" : running ? "运行中" : "空闲";

  const handleRoutingSaved = useCallback(
    (routing: ModelRouting) => {
      if (applyRouting) applyRouting(routing);
      else void actions.refresh();
    },
    [applyRouting, actions],
  );

  const isTabSelected = (id: StudioView) =>
    state.activeView === id ||
    (state.activeView === "split" && (id === "chat" || id === "canvas"));

  const selectViewTab = (id: StudioView) => {
    if (id === "chat") {
      if (state.activeView === "split") {
        actions.setView("canvas");
        return;
      }
      if (state.activeView === "canvas") {
        actions.setView("split");
        return;
      }
      if (state.activeView !== "chat") actions.setView("chat");
      return;
    }
    if (id === "canvas") {
      if (state.activeView === "split") {
        actions.setView("chat");
        return;
      }
      if (state.activeView === "chat") {
        actions.setView("split");
        return;
      }
      if (state.activeView !== "canvas") actions.setView("canvas");
      return;
    }
    actions.setView(id);
    if (id === "standards") void actions.loadStandards();
  };

  const leadModel = runtime.model || "未配置模型";
  const workerModel = runtime.worker_model || "";
  const routingText = workerModel ? `规划 ${leadModel} · 执行 ${workerModel}` : `规划 ${leadModel}`;

  const startSideResize = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return;
    e.preventDefault();
    try {
      e.currentTarget.setPointerCapture(e.pointerId);
    } catch {
      /* ignore */
    }
    sideDragRef.current = { startX: e.clientX, startWidth: sideWidth };
    setResizingSide(true);
  };

  const moveSideResize = (e: ReactPointerEvent<HTMLDivElement>) => {
    const drag = sideDragRef.current;
    if (!drag) return;
    setSideWidth(clampSideWidth(drag.startWidth + (e.clientX - drag.startX)));
  };

  const endSideResize = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (!sideDragRef.current) return;
    sideDragRef.current = null;
    setResizingSide(false);
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {
      /* ignore */
    }
  };

  const startConsoleResize = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (e.button !== 0) return;
    e.preventDefault();
    try {
      e.currentTarget.setPointerCapture(e.pointerId);
    } catch {
      /* ignore */
    }
    consoleDragRef.current = { startX: e.clientX, startWidth: consoleWidth };
    setResizingConsole(true);
  };

  const moveConsoleResize = (e: ReactPointerEvent<HTMLDivElement>) => {
    const drag = consoleDragRef.current;
    if (!drag) return;
    setConsoleWidth(clampConsoleWidth(drag.startWidth - (e.clientX - drag.startX)));
  };

  const endConsoleResize = (e: ReactPointerEvent<HTMLDivElement>) => {
    if (!consoleDragRef.current) return;
    consoleDragRef.current = null;
    setResizingConsole(false);
    try {
      e.currentTarget.releasePointerCapture(e.pointerId);
    } catch {
      /* ignore */
    }
  };

  const bodyClass = useMemo(
    () =>
      [
        "tsl-body",
        sideCollapsed ? "is-side-collapsed" : "",
        consoleCollapsed ? "is-console-collapsed" : "",
        resizingSide ? "is-side-resizing" : "",
        resizingConsole ? "is-console-resizing" : "",
      ]
        .filter(Boolean)
        .join(" "),
    [sideCollapsed, consoleCollapsed, resizingSide, resizingConsole],
  );
  const bodyStyle = {
    "--tsl-side-w": `${sideWidth}px`,
    "--tsl-console-w": `${consoleWidth}px`,
  } as CSSProperties;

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
          <BrandLogo size={22} />
          <span>ThesisLoom</span>
        </div>

        <div className="tsl-crumbs">
          <span className="tsl-crumb-project">{project || "未选择项目"}</span>
          {title ? (
            <>
              <span className="tsl-crumb-sep">/</span>
              <span className="tsl-crumb-title" title={title}>
                {title}
              </span>
            </>
          ) : (
            <>
              <span className="tsl-crumb-sep">/</span>
              <span className="tsl-crumb-title tsl-muted">未命名论文</span>
            </>
          )}
        </div>

        <div className="tsl-topbar-right">
          <button
            className="tsl-btn ghost"
            onClick={() => setPaletteOpen(true)}
            title="命令面板 (Ctrl/⌘+K)"
            aria-label="打开命令面板"
            style={{
              display: "inline-flex",
              alignItems: "center",
              gap: 10,
              borderRadius: 999,
              padding: "3px 10px",
              fontSize: 12,
              background: "var(--bg-elevated)",
              border: "1px solid var(--border)",
              color: "var(--text-2)",
            }}
          >
            <span>搜索 / 命令…</span>
            <kbd className="tsl-mono" style={{ fontSize: 11, opacity: 0.8 }}>⌘K</kbd>
          </button>
          {model.isAdmin ? (
            <button
              className="tsl-btn ghost"
              title="查看所有用户与项目（仅管理员）"
              onClick={() => actions.setView("admin")}
            >
              管理后台
            </button>
          ) : (
            <button
              className="tsl-btn ghost"
              title="提交问题或建议（Ctrl+8）"
              onClick={openFeedback}
            >
              反馈
            </button>
          )}
          <button
            className="tsl-btn ghost tsl-topbar-model"
            title={`${model.readiness.model.ready ? routingText : model.readiness.model.reason} · 点击进入设置`}
            onClick={() => actions.setView("settings")}
          >
            <i
              className={`tsl-dot ${
                !model.readiness.model.ready ? "warn" : running ? "run" : state.error ? "err" : ""
              }`}
            />
            {model.readiness.model.ready ? leadModel : "模型未就绪"}
          </button>
          <button
            className="tsl-btn ghost icon"
            title={
              (model.themePref ?? theme) === "system"
                ? `跟随系统（当前${theme === "mono-light" ? "浅色" : "深色"}）· 点击切为深色`
                : (model.themePref ?? theme) === "mono-dark"
                  ? "深色主题 · 点击切为浅色"
                  : "浅色主题 · 点击切为跟随系统"
            }
            aria-label="切换主题（跟随系统 / 深色 / 浅色）"
            onClick={onToggleTheme}
          >
            {(model.themePref ?? theme) === "system" ? "◒" : theme === "mono-light" ? "◐" : "◑"}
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

      <div className={bodyClass} style={bodyStyle}>
        <LeftSidebar
          model={model}
          projects={state.ws?.projects || []}
          collapsed={sideCollapsed}
          onToggleCollapse={() => setSideCollapsed((v) => !v)}
          onNewProject={onNewProject}
        />

        {!sideCollapsed && (
          <div
            className={`tsl-side-resizer${resizingSide ? " is-active" : ""}`}
            role="separator"
            aria-orientation="vertical"
            aria-label="调整侧边栏宽度"
            aria-valuemin={SIDE_WIDTH_MIN}
            aria-valuemax={SIDE_WIDTH_MAX}
            aria-valuenow={sideWidth}
            tabIndex={0}
            title={`拖动调整侧边栏宽度（${sideWidth}px）；双击恢复默认`}
            onPointerDown={startSideResize}
            onPointerMove={moveSideResize}
            onPointerUp={endSideResize}
            onPointerCancel={endSideResize}
            onDoubleClick={() => setSideWidth(defaultSideWidth())}
            onKeyDown={(e) => {
              if (e.key === "ArrowLeft") {
                e.preventDefault();
                setSideWidth((w) => clampSideWidth(w - (e.shiftKey ? 24 : 8)));
              } else if (e.key === "ArrowRight") {
                e.preventDefault();
                setSideWidth((w) => clampSideWidth(w + (e.shiftKey ? 24 : 8)));
              } else if (e.key === "Home") {
                e.preventDefault();
                setSideWidth(SIDE_WIDTH_MIN);
              } else if (e.key === "End") {
                e.preventDefault();
                setSideWidth(SIDE_WIDTH_MAX);
              }
            }}
          />
        )}

        <main className="tsl-main">
          <div className="tsl-viewtabs" role="tablist" aria-label="主视图">
            {sideCollapsed && (
              <button
                type="button"
                className="tsl-btn ghost icon"
                style={{ marginRight: 6, width: 28, height: 28, flexShrink: 0 }}
                title="展开左侧项目栏 (Ctrl/⌘+B)"
                aria-label="展开左侧项目栏"
                onClick={() => setSideCollapsed(false)}
              >
                ›
              </button>
            )}
            {visibleTabs.filter((t) => PRIMARY_TAB_IDS.has(t.id)).map((t) => (
              <button
                key={t.id}
                role="tab"
                aria-selected={isTabSelected(t.id)}
                className={`tsl-viewtab ${isTabSelected(t.id) ? "active" : ""}`}
                title={t.hint}
                onClick={() => selectViewTab(t.id)}
              >
                {t.label}
                {t.id === "canvas" && pendingPatches > 0 && (
                  <span className="tsl-chip warn" style={{ marginLeft: 5 }}>
                    {pendingPatches}
                  </span>
                )}
                {t.id === "attachments" && state.attachments.length > 0 && (
                  <span className="tsl-chip mono" style={{ marginLeft: 5 }}>
                    {state.attachments.length}
                  </span>
                )}
              </button>
            ))}
            {(() => {
              const secondaryTabs = visibleTabs.filter((t) => !PRIMARY_TAB_IDS.has(t.id));
              const activeSec = secondaryTabs.find((t) => t.id === state.activeView);
              return (
                <div ref={moreRef} style={{ position: "relative" }}>
                  <button
                    type="button"
                    role="button"
                    aria-expanded={moreOpen}
                    className={`tsl-viewtab ${activeSec ? "active" : ""}`}
                    title="更多视图与关于"
                    onClick={() => setMoreOpen((v) => !v)}
                  >
                    {activeSec ? `${activeSec.label} ⌄` : "···"}
                  </button>
                  {moreOpen && (
                    <div
                      role="menu"
                      style={{
                        position: "absolute",
                        top: "calc(100% + 4px)",
                        left: 0,
                        zIndex: 120,
                        minWidth: 160,
                        padding: 4,
                        display: "flex",
                        flexDirection: "column",
                        gap: 2,
                        borderRadius: 12,
                        border: "1px solid var(--border)",
                        background: "var(--bg-elevated)",
                        boxShadow: "var(--shadow-md)",
                      }}
                    >
                      {secondaryTabs.map((t) => {
                        const sel = isTabSelected(t.id);
                        return (
                          <Fragment key={t.id}>
                            {!model.isAdmin && t.id === "about" && (
                              <button
                                type="button"
                                role="menuitem"
                                className="tsl-btn ghost"
                                title="提交问题或建议（Ctrl+8）"
                                style={{
                                  width: "100%",
                                  height: 32,
                                  padding: "0 12px",
                                  borderRadius: 8,
                                  justifyContent: "space-between",
                                  fontSize: 13,
                                }}
                                onClick={() => {
                                  openFeedback();
                                  setMoreOpen(false);
                                }}
                              >
                                <span>反馈</span>
                              </button>
                            )}
                            <button
                              type="button"
                              role="menuitem"
                              className="tsl-btn ghost"
                              title={t.hint}
                              style={{
                                width: "100%",
                                height: 32,
                                padding: "0 12px",
                                borderRadius: 8,
                                justifyContent: "space-between",
                                fontSize: 13,
                                color: sel ? "var(--text-1)" : undefined,
                                fontWeight: sel ? 600 : 400,
                                background: sel
                                  ? "linear-gradient(var(--overlay-selected), var(--overlay-selected))"
                                  : undefined,
                              }}
                              onClick={() => {
                                selectViewTab(t.id);
                                setMoreOpen(false);
                              }}
                            >
                              <span>{t.label}</span>
                              {sel && <span>✓</span>}
                            </button>
                          </Fragment>
                        );
                      })}
                    </div>
                  )}
                </div>
              );
            })()}
            <div className="tsl-viewtabs-right">
              {consoleCollapsed && (
                <button
                  type="button"
                  className="tsl-btn ghost"
                  style={{ padding: "3px 8px", fontSize: 12 }}
                  title="展开右侧进度与附件栏 (Ctrl/⌘+J)"
                  onClick={() => setConsoleCollapsed(false)}
                >
                  ‹ 展开右栏
                </button>
              )}
            </div>
          </div>

          {readonly && (
            <div
              role="status"
              style={{
                display: "flex",
                alignItems: "center",
                flexWrap: "wrap",
                gap: 10,
                padding: "8px 16px",
                borderBottom: "1px solid var(--border)",
                background: "var(--bg-elevated)",
                color: "var(--text-2)",
                fontSize: 12.5,
              }}
            >
              <span className="tsl-chip warn">示例项目 · 只读</span>
              <span>虚构数据的演示稿，用于体验完整工作流；编辑前请先复制为你的项目。</span>
              <button
                type="button"
                className="tsl-btn primary"
                style={{ marginLeft: "auto", padding: "4px 10px", fontSize: 12 }}
                onClick={() => {
                  setCopyName("my_paper");
                  setCopyOpen(true);
                }}
              >
                复制为我的项目
              </button>
            </div>
          )}

          <div key={state.activeView} className="tsl-viewpane" style={{ position: "relative" }}>
            {state.loadingWorkspace && bb && (
              <div className="tsl-loading-pill">
                <span className="tsl-spinner sm" />
                <span>
                  {state.busyProject?.action === "copy"
                    ? `正在复制示例项目 ${state.busyProject.name}…`
                    : state.busyProject?.action === "create"
                      ? `正在创建项目 ${state.busyProject.name}…`
                      : state.busyProject?.action === "open"
                        ? `正在打开 ${state.busyProject.name}…`
                        : "正在加载工作区…"}
                </span>
              </div>
            )}
            {state.activeView === "chat" && <ChatCenter model={model} onOpenView={actions.setView} />}
            {state.activeView === "canvas" && <CanvasView model={model} />}
            {state.activeView === "split" && (
              <div className="tsl-split-view">
                <section className="tsl-split-pane" aria-label="对话">
                  <ChatCenter model={model} onOpenView={actions.setView} />
                </section>
                <section className="tsl-split-pane" aria-label="论文画布">
                  <CanvasView model={model} />
                </section>
              </div>
            )}
            {state.activeView === "evidence" && bb && (
              <EvidenceView
                bb={bb}
                onRefresh={() => void actions.refresh()}
                onToast={actions.toast}
                onOpenView={actions.setView}
              />
            )}
            {state.activeView === "publish" && bb && (
              <PublishView
                bb={bb}
                runtime={runtime}
                readiness={model.readiness}
                onRefresh={() => void actions.refresh()}
                onToast={actions.toast}
                onOpenView={actions.setView}
              />
            )}
            {state.activeView === "standards" && <StandardsView model={model} />}
            {state.activeView === "attachments" && <AttachmentsView model={model} />}
            {state.activeView === "settings" && <SettingsView model={model} />}
            {state.activeView === "admin" && <AdminView model={model} />}
            {state.activeView === "about" && <AboutView model={model} />}
            {!bb &&
              state.activeView !== "settings" &&
              state.activeView !== "standards" &&
              state.activeView !== "attachments" &&
              state.activeView !== "admin" &&
              state.activeView !== "about" && (
                <div className="tsl-empty" style={{ display: "flex", alignItems: "center", justifyContent: "center", gap: 10 }}>
                  <span className="tsl-spinner" />
                  <span>正在加载工作区…</span>
                </div>
              )}
          </div>
        </main>

        {!consoleCollapsed && (
          <div
            className={`tsl-console-resizer${resizingConsole ? " is-active" : ""}`}
            role="separator"
            aria-orientation="vertical"
            aria-label="调整右侧栏宽度"
            aria-valuemin={CONSOLE_WIDTH_MIN}
            aria-valuemax={CONSOLE_WIDTH_MAX}
            aria-valuenow={consoleWidth}
            tabIndex={0}
            title={`拖动调整右侧栏宽度（${consoleWidth}px）；双击恢复默认`}
            onPointerDown={startConsoleResize}
            onPointerMove={moveConsoleResize}
            onPointerUp={endConsoleResize}
            onPointerCancel={endConsoleResize}
            onDoubleClick={() => setConsoleWidth(defaultConsoleWidth())}
            onKeyDown={(e) => {
              if (e.key === "ArrowLeft") {
                e.preventDefault();
                setConsoleWidth((w) => clampConsoleWidth(w + (e.shiftKey ? 24 : 8)));
              } else if (e.key === "ArrowRight") {
                e.preventDefault();
                setConsoleWidth((w) => clampConsoleWidth(w - (e.shiftKey ? 24 : 8)));
              } else if (e.key === "Home") {
                e.preventDefault();
                setConsoleWidth(CONSOLE_WIDTH_MIN);
              } else if (e.key === "End") {
                e.preventDefault();
                setConsoleWidth(CONSOLE_WIDTH_MAX);
              }
            }}
          />
        )}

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
          title={`上下文占用 ${fmtTokens(ctx.estimated_tokens)} / ${fmtTokens(ctx.budget_tokens)} tokens，点击查看明细`}
          onClick={() => actions.setConsoleTab("context")}
        >
          <span className="tsl-bar tsl-bar-wide">
            <i
              className={ctxPct >= 85 ? "err" : ctxPct >= 65 ? "warn" : "run"}
              style={{ width: `${ctxPct}%` }}
            />
          </span>
          <span className="tsl-mono">
            上下文 {ctxPct.toFixed(1)}%
          </span>
        </button>
        {(state.harness?.last_llm_tok_per_sec || 0) > 0 && (
          <span
            className="tsl-status-item tsl-mono"
            title="最近一次纯大模型推理生成吞吐率（仅计算模型输出 token / 模型响应耗时，不含工具执行时间）"
          >
            {(state.harness?.last_llm_tok_per_sec || 0).toFixed(1)} tok/s
          </span>
        )}
        <span className="tsl-status-item tsl-mono grow" style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
          <span>{state.ws ? "SSE 已连接" : "SSE 未连接"}</span>
          {bb?.trace_id && (
            <button
              type="button"
              className="tsl-btn ghost"
              title={`点击复制完整 Trace ID：${bb.trace_id}`}
              style={{ height: 20, padding: "0 5px", fontSize: 11, fontFamily: "var(--font-mono)" }}
              onClick={() => {
                navigator.clipboard?.writeText(bb.trace_id || "").then(
                  () => actions.toast("已复制 Trace ID"),
                  () => actions.toast("复制失败"),
                );
              }}
            >
              · trace {bb.trace_id.slice(0, 8)} ⧉
            </button>
          )}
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
          actions.setView("attachments");
        }}
      />

      {newProjOpen && (
        <div
          className="studio-modal-backdrop"
          role="presentation"
          onClick={(e) => {
            if (e.target === e.currentTarget) setNewProjOpen(false);
          }}
        >
          <div
            className="studio-modal tsl-feedback-modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="tsl-newproj-title"
            onClick={(e) => e.stopPropagation()}
            style={{ width: 460, maxWidth: "92vw" }}
          >
            <div className="tsl-feedback-head">
              <div>
                <strong id="tsl-newproj-title" style={{ fontSize: 14.5 }}>
                  新建项目
                </strong>
                <div className="tsl-feedback-hint" style={{ marginTop: 3 }}>
                  输入英文、数字或下划线名称，并选择初始论文结构预设。
                </div>
              </div>
              <button
                className="tsl-btn ghost icon"
                type="button"
                title="关闭"
                aria-label="关闭新建项目窗口"
                onClick={() => setNewProjOpen(false)}
              >
                ✕
              </button>
            </div>

            <div className="tsl-feedback-body">
              <div className="tsl-feedback-label">
                <span>项目名称</span>
              </div>
              <input
                className="tsl-input"
                autoFocus
                value={newProjDraft}
                placeholder="例如：my_paper_2026"
                onChange={(e) => setNewProjDraft(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") submitNewProject();
                  if (e.key === "Escape") setNewProjOpen(false);
                }}
              />

              <div className="tsl-feedback-label" style={{ marginTop: 4 }}>
                <span>论文结构预设</span>
              </div>
              <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8 }}>
                {PRESET_CARDS.map((card) => {
                  const selected = newProjPreset === card.id;
                  return (
                    <button
                      key={card.id}
                      type="button"
                      onClick={() => setNewProjPreset(card.id)}
                      style={{
                        textAlign: "left",
                        padding: "9px 11px",
                        borderRadius: 6,
                        border: selected ? "1px solid var(--text-1)" : "1px solid var(--border)",
                        background: selected ? "var(--bg-surface)" : "transparent",
                        backgroundImage: selected
                          ? "linear-gradient(var(--overlay-selected), var(--overlay-selected))"
                          : "none",
                        cursor: "pointer",
                        display: "flex",
                        flexDirection: "column",
                        gap: 2,
                      }}
                    >
                      <strong style={{ fontSize: 12.5, color: "var(--text-1)" }}>{card.title}</strong>
                      <span style={{ fontSize: 11, color: "var(--text-2)" }}>{card.desc}</span>
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="tsl-feedback-footer">
              <span className="tsl-feedback-hint">按 Enter 立即创建</span>
              <div style={{ display: "flex", gap: 8 }}>
                <button type="button" className="tsl-btn ghost" onClick={() => setNewProjOpen(false)}>
                  取消
                </button>
                <button
                  type="button"
                  className="tsl-btn primary"
                  disabled={!newProjDraft.trim()}
                  onClick={submitNewProject}
                >
                  创建项目
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {copyOpen && (
        <div
          style={{
            position: "fixed",
            inset: 0,
            zIndex: 1000,
            display: "flex",
            alignItems: "center",
            justifyContent: "center",
            background: "var(--overlay-scrim)",
          }}
          onClick={() => {
            if (!copyBusy) setCopyOpen(false);
          }}
        >
          <div
            role="dialog"
            aria-modal="true"
            aria-label="复制示例项目"
            onClick={(e) => e.stopPropagation()}
            style={{
              width: 400,
              maxWidth: "92vw",
              padding: 20,
              borderRadius: 16,
              border: "1px solid var(--border-strong)",
              background: "var(--bg-elevated)",
              color: "var(--text-1)",
              boxShadow: "var(--shadow-md)",
              display: "flex",
              flexDirection: "column",
              gap: 12,
            }}
          >
            <strong style={{ fontSize: 15 }}>复制为我的项目</strong>
            <div className="studio-muted" style={{ fontSize: 12.5 }}>
              将示例稿完整复制为一个可编辑项目；示例原稿保持只读。
            </div>
            <input
              className="tsl-input"
              autoFocus
              value={copyName}
              placeholder="输入新项目名称（英文 / 数字 / 下划线）"
              disabled={copyBusy}
              onChange={(e) => setCopyName(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") void submitCopyProject();
                if (e.key === "Escape" && !copyBusy) setCopyOpen(false);
              }}
            />
            <div style={{ display: "flex", justifyContent: "flex-end", gap: 8 }}>
              <button
                type="button"
                className="tsl-btn ghost"
                disabled={copyBusy}
                onClick={() => setCopyOpen(false)}
              >
                取消
              </button>
              <button
                type="button"
                className="tsl-btn primary"
                disabled={!copyName.trim() || copyBusy}
                onClick={() => void submitCopyProject()}
              >
                {copyBusy ? "复制中…" : "复制并打开"}
              </button>
            </div>
          </div>
        </div>
      )}

      {feedbackOpen && !model.isAdmin && <FeedbackModal model={model} onClose={closeFeedback} />}

      {toast && (
        <div className="tsl-toast" role="status">
          {toast}
        </div>
      )}
    </div>
  );
}

export { fmtTokens };
