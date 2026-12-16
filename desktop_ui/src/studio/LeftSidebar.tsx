// 左栏：项目列表 + 本会话关键指标（只保留 3 条，其余在右栏/画布查看）。
import { useMemo, useState } from "react";
import type { LeftSidebarProps } from "./contract";
import type { ProjectSummary } from "./types";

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
  const { model, projects, collapsed, onToggleCollapse } = props;
  const { state, actions } = model;
  const [query, setQuery] = useState("");

  const bb = state.ws?.blackboard;
  const current = state.project || bb?.project_slug || "";

  const list: ProjectSummary[] = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return projects;
    return projects.filter(
      (p) => p.name.toLowerCase().includes(q) || (p.title || "").toLowerCase().includes(q),
    );
  }, [projects, query]);

  const pendingPatches = (bb?.patches || []).filter((p) => p.status === "pending").length;
  const words = state.document?.stats.words ?? (bb?.sections || []).reduce((sum, s) => sum + (s.word_count || 0), 0);
  const reports = bb?.citation_reports || [];
  const grounding = reports.length
    ? Math.round((reports.reduce((n, r) => n + (r.grounding_rate || 0), 0) / reports.length) * 100)
    : null;

  const onNew = () => {
    const nm = window.prompt("新建或打开项目名称（英文/数字/下划线）：");
    const name = (nm || "").trim();
    if (name) void actions.createProject(name);
  };

  const onDelete = (name: string) => {
    if (!window.confirm(`将项目「${name}」移入回收站？该操作不会删除磁盘上的原始文件。`)) return;
    void actions.deleteProject(name);
  };

  if (collapsed) {
    return (
      <aside className="tsl-side is-collapsed">
        <button className="tsl-side-expand" title="展开项目栏 (Ctrl/⌘+B)" onClick={onToggleCollapse}>
          ›
        </button>
      </aside>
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
        <button className="tsl-btn ghost icon" title="新建项目" aria-label="新建项目" onClick={onNew}>
          ＋
        </button>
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
          <button className="tsl-btn ghost tsl-side-mini" onClick={onNew}>
            新建
          </button>
        </div>

        <div className="tsl-proj-list">
          {list.length === 0 && <div className="tsl-empty tsl-side-empty">没有匹配的项目</div>}
          {list.map((p) => {
            const isCurrent = p.name === current;
            return (
              <div key={p.name} className="tsl-side-projrow">
                <button
                  className={`tsl-proj tsl-side-projbtn ${isCurrent ? "active" : ""}`}
                  title={p.title || p.name}
                  onClick={() => void actions.switchProject(p.name)}
                >
                  <i className={`tsl-dot ${p.running ? "run" : isCurrent ? "ok" : ""}`} />
                  <span className="tsl-proj-name tsl-side-projname">{p.name}</span>
                  <span className="tsl-proj-meta tsl-side-projmeta">{relTime(p.updated_at)}</span>
                </button>
                <button
                  className="tsl-btn ghost icon tsl-side-projdel"
                  title={`删除 ${p.name}`}
                  aria-label={`删除 ${p.name}`}
                  onClick={() => onDelete(p.name)}
                >
                  ⋯
                </button>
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
            <span className="tsl-kpi-label">引用落地率</span>
          </button>
        </div>

        <div className="tsl-side-quick">
    <button className="tsl-btn" onClick={() => model.onOpenMaterials()}>
      原始素材 / 实验数据
    </button>
    <button className="tsl-btn" onClick={() => actions.setView("attachments")}>
      附件库（{state.attachments.length}）
    </button>
          <button className="tsl-btn" onClick={() => actions.setView("standards")}>
            写作规范（{state.standards.filter((s) => s.enabled).length} 启用）
          </button>
        </div>
      </div>

      <div className="tsl-side-foot">
        <button
          className="tsl-side-foot-item"
          title="打开写作规范页管理长期记忆"
          onClick={() => actions.setView("standards")}
        >
          记忆 {state.memory.length}
        </button>
      </div>
    </section>
  );
}
