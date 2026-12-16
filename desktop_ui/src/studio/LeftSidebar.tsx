// 左栏：52px 图标 rail + 项目列表 / 本会话资产 / 底部固定区。
import { useMemo, useState } from "react";
import type { LeftSidebarProps } from "./contract";
import type { ConsoleTab, ProjectSummary, StudioView } from "./types";

interface RailEntry {
  key: string;
  glyph: string;
  label: string;
  title: string;
  view?: StudioView;
  tab?: ConsoleTab;
  settings?: boolean;
}

const RAIL: RailEntry[] = [
  { key: "chat", glyph: "▣", label: "对话", title: "对话 (Ctrl/⌘+1)", view: "chat" },
  { key: "canvas", glyph: "▤", label: "画布", title: "论文画布 (Ctrl/⌘+2)", view: "canvas" },
  { key: "evidence", glyph: "▦", label: "证据", title: "证据图谱 (Ctrl/⌘+3)", view: "evidence" },
  { key: "review", glyph: "◈", label: "审稿", title: "审稿 (Ctrl/⌘+4)", view: "review" },
  { key: "publish", glyph: "⤓", label: "导出", title: "导出 (Ctrl/⌘+5)", view: "publish" },
  { key: "memory", glyph: "◎", label: "记忆", title: "长期记忆规则", tab: "memory" },
  { key: "settings", glyph: "⚙", label: "设置", title: "模型与运行时设置", settings: true },
];

/** updated_at → 刚刚 / N 分钟前 / N 小时前 / N 天前 */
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

interface AssetRow {
  label: string;
  value: string;
  badge?: string;
  tone?: string;
  title?: string;
  onClick: () => void;
}

export function LeftSidebar(props: LeftSidebarProps) {
  const { model, projects, collapsed, onToggleCollapse, onOpenPalette } = props;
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

  const rounds = bb?.chat_history?.length || 0;
  const pendingPatches = (bb?.patches || []).filter((p) => p.status === "pending").length;
  const wordCount = (bb?.sections || []).reduce((sum, s) => sum + (s.word_count || 0), 0);
  const papers = bb?.paper_cards?.length || 0;
  const evidences = bb?.claim_graph?.evidences?.length || 0;
  const reviewRounds = bb?.review_rounds?.length || 0;
  const ctx = state.context;
  const ctxPct = Math.round(ctx.utilization_pct || 0);
  const traceId = bb?.trace_id || state.ws?.trace_id || "";
  const memoryCount = state.memory.length;

  const onNew = () => {
    const nm = window.prompt("新建或打开项目名称（英文/数字/下划线）：");
    const name = (nm || "").trim();
    if (name) void actions.createProject(name);
  };

  const onDelete = (name: string) => {
    if (!window.confirm(`将项目「${name}」移入回收站？该操作不会删除磁盘上的原始文件。`)) return;
    void actions.deleteProject(name);
  };

  const assets: AssetRow[] = [
    {
      label: "原始素材",
      value: `${(bb?.raw_materials || "").length} 字`,
      badge: "编辑",
      title: "打开素材编辑器：实验数据与写作要求是正文的事实真源",
      onClick: () => model.onOpenMaterials(),
    },
    {
      label: "对话",
      value: `${rounds} 轮`,
      title: "回到对话流",
      onClick: () => actions.setView("chat"),
    },
    {
      label: "工具调用",
      value: `${state.harness.total_tool_calls} 次`,
      title: "在右栏查看 trace",
      onClick: () => actions.setConsoleTab("trace"),
    },
    {
      label: "待审 Diff",
      value: `${pendingPatches} 个`,
      badge: pendingPatches > 0 ? "待确认" : "无待审",
      tone: pendingPatches > 0 ? "warn" : "",
      title: "去论文画布审阅补丁",
      onClick: () => actions.setView("canvas"),
    },
    {
      label: "章节",
      value: `${wordCount.toLocaleString("en-US")} 字`,
      title: "去论文画布逐节编辑",
      onClick: () => actions.setView("canvas"),
    },
    {
      label: "文献",
      value: `${papers} 张`,
      title: "去证据图谱查看文献卡",
      onClick: () => actions.setView("evidence"),
    },
    {
      label: "证据",
      value: `${evidences} 条`,
      title: "去证据图谱查看论点-证据核验",
      onClick: () => actions.setView("evidence"),
    },
    {
      label: "审稿",
      value: `${reviewRounds} 轮`,
      title: "去审稿视图查看盲审报告",
      onClick: () => actions.setView("review"),
    },
    {
      label: "上下文",
      value: `${ctxPct}%`,
      badge: `${Math.round((ctx.estimated_tokens || 0) / 1000)}k`,
      tone: ctxPct >= 85 ? "err" : ctxPct >= 65 ? "warn" : "",
      title: `${ctx.estimated_tokens} / ${ctx.budget_tokens} tokens`,
      onClick: () => actions.setConsoleTab("context"),
    },
  ];

  return (
    <>
      <aside className="tsl-rail">
        {RAIL.map((item) => {
          const active = item.view
            ? state.activeView === item.view
            : item.tab
              ? state.consoleTab === item.tab
              : false;
          return (
            <button
              key={item.key}
              className={`tsl-rail-btn ${active ? "active" : ""}`}
              title={item.title}
              onClick={() => {
                if (item.view) actions.setView(item.view);
                else if (item.tab) actions.setConsoleTab(item.tab);
                else model.onOpenSettings();
              }}
            >
              <span className="tsl-rail-glyph">{item.glyph}</span>
              {item.label}
            </button>
          );
        })}
        <div className="tsl-rail-spacer" />
        <button
          className="tsl-rail-btn"
          title="收起/展开左栏 (Ctrl/⌘+B)"
          onClick={onToggleCollapse}
        >
          <span className="tsl-rail-glyph">{collapsed ? "›" : "‹"}</span>
          {collapsed ? "展开" : "收起"}
        </button>
        <button className="tsl-rail-btn" title="命令面板 (Ctrl/⌘+K)" onClick={onOpenPalette}>
          <span className="tsl-rail-glyph" style={{ fontSize: 11, letterSpacing: "-0.04em" }}>
            ⌘K
          </span>
        </button>
      </aside>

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
          <button className="tsl-btn ghost icon" title="新建项目" onClick={onNew}>
            ＋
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
            <span>本会话资产</span>
            <span className="tsl-side-hint" title={current || "未选择项目"}>
              {current || "未选择"}
            </span>
          </div>

          <div className="tsl-assets">
            {assets.map((a) => (
              <button key={a.label} className="tsl-asset" title={a.title} onClick={a.onClick}>
                <span className="tsl-asset-label">{a.label}</span>
                <span className="tsl-asset-value">{a.value}</span>
                {a.badge ? <span className={`tsl-chip ${a.tone || ""}`}>{a.badge}</span> : <span />}
              </button>
            ))}
          </div>
        </div>

        <div className="tsl-side-foot">
          <span className="tsl-side-foot-item" title="长期记忆规则数">
            记忆 {memoryCount}
          </span>
          <span className="tsl-side-foot-item tsl-mono" title={traceId || "暂无 trace"}>
            {traceId ? `trace ${traceId.slice(0, 8)}` : "trace —"}
          </span>
          <span className="tsl-side-foot-item tsl-side-foot-ver">v3.1 Studio</span>
        </div>
      </section>
    </>
  );
}
