// 命令面板：项目 / 视图 / 命令的统一入口（Ctrl/⌘+K）
import { useEffect, useMemo, useRef, useState } from "react";
import type { KeyboardEvent as ReactKeyboardEvent } from "react";
import type { CommandPaletteProps } from "./contract";
import type { StudioView } from "./types";

interface PaletteItem {
  key: string;
  glyph: string;
  label: string;
  sub?: string;
  hint?: string;
  keywords?: string;
  run: () => void;
}

interface PaletteGroup {
  title: string;
  items: PaletteItem[];
}

const VIEW_ITEMS: Array<{ view: StudioView; label: string; hint: string }> = [
  { view: "chat", label: "对话", hint: "Ctrl+1" },
  { view: "canvas", label: "论文画布", hint: "Ctrl+2" },
  { view: "split", label: "对话 + 画布", hint: "并排查看" },
  { view: "attachments", label: "附件库", hint: "Ctrl+3" },
  { view: "evidence", label: "证据", hint: "Ctrl+4" },
  { view: "publish", label: "导出", hint: "Ctrl+5" },
  { view: "standards", label: "写作规范", hint: "Ctrl+6" },
  { view: "settings", label: "设置", hint: "Ctrl+7" },
  { view: "about", label: "关于", hint: "版本与源代码" },
];

export function CommandPalette(props: CommandPaletteProps) {
  const {
    open,
    onClose,
    projects,
    currentProject,
    onOpenProject,
    onOpenView,
    onToggleTheme,
    onNewProject,
    onRefresh,
    onRetryLast,
    onUpload,
  } = props;

  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!open) return;
    setQuery("");
    setActive(0);
    const timer = window.setTimeout(() => inputRef.current?.focus(), 0);
    return () => window.clearTimeout(timer);
  }, [open]);

  const groups = useMemo<PaletteGroup[]>(() => {
    const projectGroup: PaletteGroup = {
      title: "项目",
      items: projects.map((p) => ({
        key: `project:${p.name}`,
        glyph: "◇",
        label: p.title ? `${p.name} · ${p.title}` : p.name,
        sub: p.name === currentProject ? "当前" : p.updated_at ? p.updated_at.slice(0, 10) : "",
        keywords: `${p.name} ${p.title || ""}`,
        run: () => onOpenProject(p.name),
      })),
    };

    const viewGroup: PaletteGroup = {
      title: "视图",
      items: VIEW_ITEMS.map((v) => ({
        key: `view:${v.view}`,
        glyph: "▸",
        label: v.label,
        hint: v.hint,
        keywords: `视图 ${v.label} ${v.view}`,
        run: () => onOpenView(v.view),
      })),
    };

    const commandGroup: PaletteGroup = {
      title: "命令",
      items: [
        {
          key: "cmd:new-project",
          glyph: "＋",
          label: "新建项目",
          keywords: "新建 项目 create",
          run: onNewProject,
        },
        {
          key: "cmd:upload",
          glyph: "↑",
          label: "添加参考附件",
          keywords: "上传 附件 文件 upload attach",
          run: onUpload,
        },
        {
          key: "cmd:refresh",
          glyph: "↻",
          label: "刷新工作区",
          keywords: "刷新 重载 refresh",
          run: onRefresh,
        },
        {
          key: "cmd:retry",
          glyph: "↺",
          label: "重试上一轮",
          keywords: "重试 retry",
          run: onRetryLast,
        },
        {
          key: "cmd:theme",
          glyph: "◐",
          label: "切换主题",
          keywords: "主题 深色 浅色 theme",
          run: onToggleTheme,
        },
      ],
    };

    return [projectGroup, viewGroup, commandGroup];
  }, [projects, currentProject, onOpenProject, onOpenView, onNewProject, onRefresh, onRetryLast, onToggleTheme, onUpload]);

  const needle = query.trim().toLowerCase();
  const filtered = useMemo<PaletteGroup[]>(() => {
    if (!needle) return groups.filter((g) => g.items.length > 0);
    return groups
      .map((g) => ({
        title: g.title,
        items: g.items.filter((item) =>
          `${item.label} ${item.sub || ""} ${item.keywords || ""}`.toLowerCase().includes(needle),
        ),
      }))
      .filter((g) => g.items.length > 0);
  }, [groups, needle]);

  const flat = useMemo<PaletteItem[]>(() => filtered.flatMap((g) => g.items), [filtered]);
  const activeIndex = flat.length === 0 ? -1 : Math.min(active, flat.length - 1);

  useEffect(() => {
    setActive(0);
  }, [needle]);

  if (!open) return null;

  const execute = (item: PaletteItem | undefined) => {
    if (!item) return;
    item.run();
  };

  const onKeyDown = (e: ReactKeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Escape") {
      e.preventDefault();
      onClose();
      return;
    }
    if (e.key === "ArrowDown") {
      e.preventDefault();
      if (flat.length === 0) return;
      setActive((prev) => (prev + 1) % flat.length);
      return;
    }
    if (e.key === "ArrowUp") {
      e.preventDefault();
      if (flat.length === 0) return;
      setActive((prev) => (prev - 1 + flat.length) % flat.length);
      return;
    }
    if (e.key === "Enter") {
      e.preventDefault();
      execute(flat[activeIndex]);
    }
  };

  let cursor = -1;

  return (
    <div className="tsl-palette-backdrop" onMouseDown={onClose}>
      <div className="tsl-palette" onMouseDown={(e) => e.stopPropagation()}>
        <input
          ref={inputRef}
          className="tsl-palette-input"
          placeholder="搜索项目、视图或命令…"
          value={query}
          autoFocus
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={onKeyDown}
        />
        <div className="tsl-palette-list" style={{ flex: 1, minHeight: 0 }}>
          {flat.length === 0 && <div className="tsl-empty">无匹配项</div>}
          {filtered.map((group) => (
            <div key={group.title}>
              <div className="tsl-palette-group">{group.title}</div>
              {group.items.map((item) => {
                cursor += 1;
                const index = cursor;
                const isActive = index === activeIndex;
                return (
                  <button
                    key={item.key}
                    className={`tsl-palette-item ${isActive ? "active" : ""}`}
                    onMouseEnter={() => setActive(index)}
                    onClick={() => execute(item)}
                  >
                    <span className="tsl-muted">{item.glyph}</span>
                    <span
                      style={{
                        minWidth: 0,
                        display: "flex",
                        alignItems: "center",
                        gap: 6,
                        overflow: "hidden",
                      }}
                    >
                      <span style={{ minWidth: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                        {item.label}
                      </span>
                      {item.sub && (
                        <span className={item.sub === "当前" ? "tsl-chip ok" : "tsl-muted"} style={{ flexShrink: 0 }}>
                          {item.sub}
                        </span>
                      )}
                    </span>
                    {item.hint ? <span className="tsl-kbd">{item.hint}</span> : <span />}
                  </button>
                );
              })}
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
