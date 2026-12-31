// 左栏：项目列表 + 本会话关键指标 + 左下角账号区。
import { useEffect, useMemo, useState } from "react";
import { renameProject } from "./api";
import type { LeftSidebarProps } from "./contract";
import type { ProjectPreset, ProjectSummary } from "./types";
import { SidebarResources } from "./SidebarResources";

const PIN_KEY = "thesisloom:pinned-projects";
function loadPinned(): string[] {
  try {
    const raw = JSON.parse(localStorage.getItem(PIN_KEY) || "[]");
    return Array.isArray(raw) ? raw.map(String) : [];
  } catch {
    return [];
  }
}

function relTime(iso?: string): string {
  if (!iso) return "";
  const t = Date.parse(iso);
  if (!Number.isFinite(t)) return "";
  const diff = Date.now() - t;
  if (diff < 60_000) return "刚刚";
  const mins = Math.floor(diff / 60_000);
  if (mins < 60) return `${mins} 分钟前`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours} 小时前`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days} 天前`;
  return new Date(t).toLocaleDateString("zh-CN", { month: "2-digit", day: "2-digit" });
}

export function LeftSidebar(props: LeftSidebarProps) {
  const { model, projects, collapsed, onToggleCollapse, onNewProject } = props;
  const { state, actions } = model;
  const [query, setQuery] = useState("");
  const [pinned, setPinned] = useState<string[]>(loadPinned);
  const [menuAnchor, setMenuAnchor] = useState<{ name: string; top: number; left: number } | null>(null);
  const [confirmDel, setConfirmDel] = useState("");
  const [renamingFor, setRenamingFor] = useState("");
  const [renameDraft, setRenameDraft] = useState("");
  const [renameBusy, setRenameBusy] = useState(false);
  const [creating, setCreating] = useState(false);
  const [newName, setNewName] = useState("");
  const [newPreset, setNewPreset] = useState<ProjectPreset>("zh_thesis");
  const busyProject = state.busyProject;

  useEffect(() => {
    if (!menuAnchor) return;
    const close = () => {
      setMenuAnchor(null);
      setConfirmDel("");
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") close();
    };
    window.addEventListener("click", close);
    window.addEventListener("keydown", onKey);
    window.addEventListener("resize", close);
    return () => {
      window.removeEventListener("click", close);
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("resize", close);
    };
  }, [menuAnchor]);

  const bb = state.ws?.blackboard;
  const current = state.project || bb?.project_slug || "";
  const menuProject = menuAnchor ? projects.find((p) => p.name === menuAnchor.name) : null;
  const menuReadonly = menuProject?.readonly === true;

  const togglePin = (name: string) => {
    setPinned((prev) => {
      const next = prev.includes(name) ? prev.filter((x) => x !== name) : [name, ...prev];
      try { localStorage.setItem(PIN_KEY, JSON.stringify(next)); } catch { /* ignore */ }
      return next;
    });
    setMenuAnchor(null);
  };

  const list: ProjectSummary[] = useMemo(() => {
    const q = query.trim().toLowerCase();
    const filtered = !q
      ? projects
      : projects.filter(
          (p) => p.name.toLowerCase().includes(q) || (p.title || "").toLowerCase().includes(q),
        );
    return [...filtered].sort((a, b) => {
      const pa = pinned.includes(a.name) ? 0 : 1;
      const pb = pinned.includes(b.name) ? 0 : 1;
      return pa - pb;
    });
  }, [projects, query, pinned]);

  const pendingPatches = (bb?.patches || []).filter((p) => p.status === "pending").length;
  const words = state.document?.stats.words ?? (bb?.sections || []).reduce((sum, s) => sum + (s.word_count || 0), 0);
  const reports = bb?.citation_reports || [];
  const citedReports = reports.filter((r) => (r.total_citations || 0) > 0);
  const grounding = citedReports.length
    ? Math.round((citedReports.reduce((n, r) => n + (r.grounding_rate || 0), 0) / citedReports.length) * 100)
    : null;

  const submitCreate = () => {
    const name = newName.trim();
    if (!name) return;
    setCreating(false);
    setNewName("");
    void actions.createProject(name, newPreset);
  };

  const submitRename = async (oldName: string) => {
    const next = renameDraft.trim();
    if (!next || next === oldName) {
      setRenamingFor("");
      return;
    }
    setRenameBusy(true);
    try {
      const res = await renameProject(oldName, next);
      setRenamingFor("");
      setMenuAnchor(null);
      if (res.ok) {
        actions.toast(`已重命名为 ${res.new_name || next}`);
        await actions.switchProject(res.new_name || next);
      } else {
        actions.toast(res.message || "重命名失败");
      }
    } catch (e) {
      actions.toast(String(e));
    } finally {
      setRenameBusy(false);
    }
  };

  const onNew = () => {
    if (onNewProject) {
      onNewProject();
      return;
    }
    setCreating((v) => !v);
    setNewName("");
    setNewPreset("zh_thesis");
  };

  if (collapsed) {
    return (
      <aside
        className="tsl-side is-collapsed"
        aria-hidden="true"
        style={{ width: 0, overflow: "hidden", border: "none", padding: 0 }}
      />
    );
  }

  return (
    <section className="tsl-side">
      <div className="tsl-side-head">
        <div className="tsl-search">
          <input
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索项目…"
            aria-label="搜索项目"
          />
        </div>
        <button
          className="tsl-btn ghost icon"
          title="收起项目栏 (Ctrl/⌘+B)"
          aria-label="收起项目栏"
          onClick={onToggleCollapse}
        >
          ‹
        </button>
      </div>

      <div className="tsl-scroll tsl-side-body">
        <div className="tsl-section-title">
          <span>项目 ({list.length})</span>
          <button
            className="tsl-btn ghost tsl-side-mini"
            disabled={busyProject?.action === "create"}
            onClick={onNew}
            style={{ display: "inline-flex", alignItems: "center", gap: 4 }}
          >
            {busyProject?.action === "create" ? (
              <>
                <span className="tsl-spinner sm" /> 创建中…
              </>
            ) : (
              "＋ 新建"
            )}
          </button>
        </div>

        {creating && (
          <div style={{ display: "flex", flexDirection: "column", gap: 4, marginBottom: 8 }}>
            <div style={{ display: "flex", gap: 4 }}>
              <input
                className="tsl-input"
                style={{ flex: 1, fontSize: 12, padding: "4px 6px" }}
                placeholder="输入项目名（英文/数字/下划线）"
                value={newName}
                autoFocus
                onChange={(e) => setNewName(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") submitCreate();
                  if (e.key === "Escape") setCreating(false);
                }}
              />
              <button className="tsl-btn primary" style={{ padding: "4px 8px", fontSize: 12 }} onClick={submitCreate}>
                创建
              </button>
            </div>
            <select
              className="tsl-select"
              aria-label="论文预设"
              style={{ fontSize: 12, padding: "4px 6px" }}
              value={newPreset}
              onChange={(e) => setNewPreset(e.target.value as ProjectPreset)}
            >
              <option value="zh_thesis">中文学位论文</option>
              <option value="zh_journal">中文期刊论文</option>
              <option value="en_ieee">IEEE 英文论文</option>
              <option value="blank">空白项目</option>
            </select>
          </div>
        )}

        <div className="tsl-proj-list">
          {list.length === 0 && <div className="tsl-empty tsl-side-empty">没有匹配的项目</div>}
          {list.map((p) => {
            const isCurrent = p.name === current;
            const isPinned = pinned.includes(p.name);
            const menuOpen = menuAnchor?.name === p.name;
            return (
              <div key={p.name} className="tsl-side-projrow" style={{ position: "relative" }}>
                <div style={{ display: "flex", alignItems: "center", width: "100%" }}>
                  {renamingFor === p.name ? (
                    <div style={{ display: "flex", gap: 4, flex: 1, padding: "2px 0" }}>
                      <input
                        className="tsl-input"
                        style={{ flex: 1, fontSize: 12, padding: "3px 6px" }}
                        value={renameDraft}
                        autoFocus
                        onChange={(e) => setRenameDraft(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") void submitRename(p.name);
                          if (e.key === "Escape") setRenamingFor("");
                        }}
                      />
                      <button
                        className="tsl-btn primary"
                        disabled={renameBusy}
                        style={{ padding: "2px 6px", fontSize: 11, display: "inline-flex", alignItems: "center", gap: 4 }}
                        onClick={() => void submitRename(p.name)}
                      >
                        {renameBusy && <span className="tsl-spinner sm" />}
                        {renameBusy ? "保存中" : "保存"}
                      </button>
                    </div>
                  ) : (
                    <>
                      {(() => {
                        const rowBusy = busyProject?.name === p.name ? busyProject.action : null;
                        return (
                          <button
                            className={`tsl-proj tsl-side-projbtn ${isCurrent ? "active" : ""}`}
                            title={`${p.name}${p.title ? ` — ${p.title}` : ""}${p.running ? " · 运行中" : isCurrent ? " · 当前项目" : ""}`}
                            disabled={Boolean(rowBusy)}
                            style={rowBusy ? { opacity: 0.75, cursor: "wait" } : undefined}
                            onClick={() => {
                              if (isCurrent) return;
                              void actions.switchProject(p.name);
                            }}
                          >
                            {rowBusy ? (
                              <span className="tsl-spinner sm" />
                            ) : (
                              <i className={`tsl-dot ${p.running ? "run" : isCurrent ? "ok" : ""}`} />
                            )}
                            <span className="tsl-side-projstack">
                              <span className="tsl-proj-name tsl-side-projname">
                                {p.name}
                                {p.origin === "demo" && (
                                  <span className="tsl-muted" style={{ fontSize: 10.5, marginLeft: 5 }}>
                                    示例
                                  </span>
                                )}
                                {isPinned && <span className="tsl-muted" style={{ fontSize: 10.5, marginLeft: 5 }}>置顶</span>}
                              </span>
                              <span className="tsl-side-projsub">
                                {rowBusy === "delete"
                                  ? "正在删除…"
                                  : rowBusy === "open"
                                    ? "正在打开…"
                                    : p.running
                                      ? `运行中 · ${p.title || relTime(p.updated_at)}`
                                      : p.title
                                        ? p.title
                                        : relTime(p.updated_at)}
                              </span>
                            </span>
                          </button>
                        );
                      })()}
                      <button
                        className="tsl-btn ghost icon tsl-side-projdel"
                        title={`管理 ${p.name}`}
                        aria-label={`管理 ${p.name}`}
                        onClick={(e) => {
                          e.stopPropagation();
                          setConfirmDel("");
                          if (menuOpen) {
                            setMenuAnchor(null);
                            return;
                          }
                          const rect = (e.currentTarget as HTMLElement).getBoundingClientRect();
                          const top = Math.min(rect.top, window.innerHeight - 150);
                          const left = Math.min(rect.right + 6, window.innerWidth - 170);
                          setMenuAnchor({ name: p.name, top: Math.max(8, top), left });
                        }}
                      >
                        ⋯
                      </button>
                    </>
                  )}
                </div>
              </div>
            );
          })}
        </div>

        <div className="tsl-section-title">
          <span>当前论文</span>
          <span className="tsl-side-hint" title={current || "未选择项目"}>
            {current || "未选择"}
          </span>
        </div>

        <div className="tsl-side-kpis">
          <div className="tsl-kpi">
            <span className="tsl-kpi-value">{words.toLocaleString("en-US")}</span>
            <span className="tsl-kpi-label">正文字数</span>
          </div>
          <button className="tsl-kpi" onClick={() => actions.setView("canvas")}>
            <span className={`tsl-kpi-value ${pendingPatches > 0 ? "warn" : ""}`}>{pendingPatches}</span>
            <span className="tsl-kpi-label">待审 Diff</span>
          </button>
          <button className="tsl-kpi" onClick={() => actions.setView("evidence")}>
            <span className={`tsl-kpi-value ${grounding !== null && grounding < 100 ? "warn" : "ok"}`}>
              {grounding === null ? "—" : `${grounding}%`}
            </span>
            <span className="tsl-kpi-label">引文可解析</span>
          </button>
        </div>
      </div>

      {menuAnchor && (
        <div
          role="menu"
          onClick={(e) => e.stopPropagation()}
          style={{
            position: "fixed",
            top: menuAnchor.top,
            left: menuAnchor.left,
            zIndex: 160,
            width: 152,
            padding: 6,
            display: "flex",
            flexDirection: "column",
            gap: 2,
            background: "var(--bg-elevated)",
            color: "var(--text-1)",
            border: "1px solid var(--border)",
            borderRadius: 10,
            boxShadow: "var(--shadow-md)",
          }}
        >
          <button
            role="menuitem"
            className="tsl-btn ghost"
            style={{ justifyContent: "flex-start", padding: "6px 10px", fontSize: 12.5, width: "100%" }}
            onClick={() => togglePin(menuAnchor.name)}
          >
            {pinned.includes(menuAnchor.name) ? "取消置顶" : "置顶项目"}
          </button>
          {menuReadonly ? (
            <div className="studio-muted" style={{ padding: "6px 10px", fontSize: 12 }}>
              示例项目只读，请在顶部复制为我的项目。
            </div>
          ) : (
            <>
              <button
                role="menuitem"
                className="tsl-btn ghost"
                style={{ justifyContent: "flex-start", padding: "6px 10px", fontSize: 12.5, width: "100%" }}
                onClick={() => {
                  setRenamingFor(menuAnchor.name);
                  setRenameDraft(menuAnchor.name);
                  setMenuAnchor(null);
                }}
              >
                重命名
              </button>
              <div style={{ height: 1, background: "var(--border)", margin: "4px 2px" }} />
              {confirmDel === menuAnchor.name ? (
                <button
                  role="menuitem"
                  className="tsl-btn danger"
                  style={{ justifyContent: "flex-start", padding: "6px 10px", fontSize: 12.5, width: "100%" }}
                  onClick={() => {
                    const target = menuAnchor.name;
                    setConfirmDel("");
                    setMenuAnchor(null);
                    void actions.deleteProject(target);
                  }}
                >
                  确认删除
                </button>
              ) : (
                <button
                  role="menuitem"
                  className="tsl-btn danger"
                  style={{ justifyContent: "flex-start", padding: "6px 10px", fontSize: 12.5, width: "100%" }}
                  onClick={() => setConfirmDel(menuAnchor.name)}
                >
                  删除项目
                </button>
              )}
            </>
          )}
        </div>
      )}

      <SidebarResources model={model} />

      {model.authUser && (
        <div
          style={{
            borderTop: "1px solid var(--border)",
            padding: "10px 12px",
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            gap: 8,
            flexShrink: 0,
            background: "var(--bg-base)",
          }}
        >
          <div style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0 }}>
            <span
              style={{
                width: 24,
                height: 24,
                borderRadius: "50%",
                background: "var(--text-1)",
                color: "var(--ink-inverse)",
                display: "inline-flex",
                alignItems: "center",
                justifyContent: "center",
                fontSize: 11.5,
                fontWeight: 700,
                flexShrink: 0,
              }}
            >
              {model.authUser.slice(0, 1).toUpperCase()}
            </span>
            <span
              style={{
                fontSize: 12.5,
                fontWeight: 600,
                overflow: "hidden",
                textOverflow: "ellipsis",
                whiteSpace: "nowrap",
              }}
              title={model.authUser}
            >
              {model.authUser}
            </span>
          </div>
          {model.onLogout && (
            <button
              type="button"
              className="tsl-btn ghost"
              style={{ padding: "3px 8px", fontSize: 12, flexShrink: 0 }}
              onClick={model.onLogout}
            >
              退出
            </button>
          )}
        </div>
      )}
    </section>
  );
}
