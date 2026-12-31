// 对话输入框左下角统一「模型 + 推理深度」切换浮层。
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { fetchModelProfiles, fetchRemoteModels, type ModelProfile } from "./api";
import {
  buildModelGroups,
  effectiveEndpoint,
  loadCachedRemoteModels,
  loadStoredLocalProfiles,
  lookupLocalApiKey,
  saveCachedRemoteModels,
  trimEndpointUrl,
  type ModelChoice,
} from "./modelCache";
import type { RuntimeModelSettings, ThinkingDepth } from "./types";

const DEPTH_OPTIONS: Array<{ value: ThinkingDepth; label: string; short: string }> = [
  { value: "off", label: "关闭", short: "关闭" },
  { value: "low", label: "低", short: "低" },
  { value: "medium", label: "中", short: "中" },
  { value: "high", label: "高", short: "高" },
  { value: "max", label: "Max", short: "Max" },
];

export interface ComposerModelMenuProps {
  project: string;
  runtime: RuntimeModelSettings;
  publicMode?: boolean;
  thinkingDepth: ThinkingDepth;
  onThinkingDepthChange: (depth: ThinkingDepth) => void;
  onSelectModel: (choice: ModelChoice) => void;
  onOpenSettings?: () => void;
  onToast?: (msg: string) => void;
}

function SparkIcon({ size = 13 }: { size?: number }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 16 16"
      fill="currentColor"
      aria-hidden="true"
      className="tsl-cmodel-spark"
    >
      <path d="M8 1.2L9.55 6.45L14.8 8L9.55 9.55L8 14.8L6.45 9.55L1.2 8L6.45 6.45L8 1.2Z" />
    </svg>
  );
}

export function ComposerModelMenu({
  project,
  runtime,
  publicMode,
  thinkingDepth,
  onThinkingDepthChange,
  onSelectModel,
  onOpenSettings,
  onToast,
}: ComposerModelMenuProps) {
  const [open, setOpen] = useState(false);
  const [profiles, setProfiles] = useState<ModelProfile[]>([]);
  const [fetchedModels, setFetchedModels] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [query, setQuery] = useState("");
  const anchorRef = useRef<HTMLDivElement | null>(null);
  const pulledUrlRef = useRef("");

  const curEndpoint = effectiveEndpoint(runtime.model_provider, runtime.base_url);
  const curDepthMeta = DEPTH_OPTIONS.find((d) => d.value === thinkingDepth) || DEPTH_OPTIONS[2];

  const loadProfilesAndModels = useCallback(
    async (forceRefresh: boolean) => {
      if (publicMode) {
        setProfiles(loadStoredLocalProfiles().profiles);
      } else {
        try {
          const res = await fetchModelProfiles();
          setProfiles(res.profiles || []);
        } catch {
          setProfiles(loadStoredLocalProfiles().profiles);
        }
      }

      const cached = loadCachedRemoteModels(curEndpoint);
      if (cached.length > 0 && !forceRefresh) {
        setFetchedModels(cached);
        return;
      }
      if (!curEndpoint) return;
      if (!forceRefresh && pulledUrlRef.current === curEndpoint) return;
      pulledUrlRef.current = curEndpoint;
      setLoading(true);
      try {
        const key = runtime.model_api_key || lookupLocalApiKey(undefined, curEndpoint);
        const res = await fetchRemoteModels(project, {
          baseUrl: curEndpoint,
          apiKey: key,
          refresh: forceRefresh,
        });
        if (res.ok && res.models.length > 0) {
          setFetchedModels(res.models);
          saveCachedRemoteModels(curEndpoint, res.models);
          if (forceRefresh) onToast?.(`已刷新 ${res.models.length} 个可用模型`);
        } else if (forceRefresh && res.message) {
          onToast?.(res.message);
        }
      } finally {
        setLoading(false);
      }
    },
    [curEndpoint, onToast, project, publicMode, runtime.model_api_key],
  );

  useEffect(() => {
    if (!open) return;
    void loadProfilesAndModels(false);
  }, [open, loadProfilesAndModels]);

  useEffect(() => {
    if (!open) return;
    const onDown = (e: MouseEvent) => {
      if (anchorRef.current && e.target instanceof Node && !anchorRef.current.contains(e.target)) {
        setOpen(false);
      }
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        setOpen(false);
        return;
      }
      const tag = (e.target as HTMLElement | null)?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA") return;
      if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
        e.preventDefault();
        const idx = DEPTH_OPTIONS.findIndex((d) => d.value === thinkingDepth);
        const cur = idx >= 0 ? idx : 2;
        const next = e.key === "ArrowRight"
          ? Math.min(DEPTH_OPTIONS.length - 1, cur + 1)
          : Math.max(0, cur - 1);
        if (next !== cur) onThinkingDepthChange(DEPTH_OPTIONS[next].value);
      }
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey, true);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey, true);
    };
  }, [open, thinkingDepth, onThinkingDepthChange]);

  const groups = useMemo(
    () => buildModelGroups(runtime, profiles, fetchedModels),
    [runtime, profiles, fetchedModels],
  );
  const totalModels = useMemo(() => groups.reduce((n, g) => n + g.items.length, 0), [groups]);

  const filteredGroups = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return groups;
    return groups
      .map((g) => ({
        ...g,
        items: g.items.filter(
          (it) => it.model.toLowerCase().includes(q) || g.label.toLowerCase().includes(q),
        ),
      }))
      .filter((g) => g.items.length > 0);
  }, [groups, query]);

  const isSelected = (item: ModelChoice) =>
    item.model === (runtime.model || "").trim() &&
    (!curEndpoint || trimEndpointUrl(item.base_url).toLowerCase() === curEndpoint.toLowerCase());

  const triggerLabel = (runtime.model || "").trim() || "选择模型";

  return (
    <div className="tsl-cmodel-anchor" ref={anchorRef}>
      <button
        type="button"
        className={`tsl-cmodel-trigger${open ? " is-open" : ""}`}
        aria-haspopup="menu"
        aria-expanded={open}
        title={`当前模型：${triggerLabel} · 推理深度：${curDepthMeta.label}（点击切换）`}
        onClick={() => setOpen((v) => !v)}
      >
        <SparkIcon size={13} />
        <span className="tsl-cmodel-trigger-name">{triggerLabel}</span>
        <span className="tsl-cmodel-trigger-depth">{curDepthMeta.short}</span>
      </button>

      {open && (
        <div className="tsl-cmodel-pop" role="dialog" aria-label="切换模型与推理深度">
          <div className="tsl-cmodel-head">
            {totalModels > 8 ? (
              <input
                className="tsl-cmodel-search"
                value={query}
                placeholder="筛选模型…"
                aria-label="筛选模型"
                onChange={(e) => setQuery(e.target.value)}
              />
            ) : (
              <span className="tsl-cmodel-head-title">模型切换</span>
            )}
            <div className="tsl-cmodel-head-actions">
              <button
                type="button"
                className="tsl-btn ghost tsl-cmodel-head-btn"
                title="拉取当前端点最新可用模型列表"
                disabled={loading || !curEndpoint}
                onClick={() => void loadProfilesAndModels(true)}
              >
                {loading ? <i className="tsl-spinner sm" /> : "↻"}
              </button>
              {onOpenSettings && (
                <button
                  type="button"
                  className="tsl-btn ghost tsl-cmodel-head-btn"
                  title="管理 API 密钥与多套端点配置"
                  onClick={() => {
                    setOpen(false);
                    onOpenSettings();
                  }}
                >
                  管理
                </button>
              )}
            </div>
          </div>

          <div className="tsl-cmodel-list">
            {filteredGroups.length === 0 ? (
              <div className="tsl-cmodel-empty">
                <span>{query ? "无匹配模型" : "暂无可用模型，请先配置 API"}</span>
                {!query && onOpenSettings && (
                  <button
                    type="button"
                    className="tsl-btn ghost"
                    style={{ marginTop: 6, fontSize: 12 }}
                    onClick={() => {
                      setOpen(false);
                      onOpenSettings();
                    }}
                  >
                    前往设置配置模型 →
                  </button>
                )}
              </div>
            ) : (
              filteredGroups.map((g) => (
                <div key={g.key} className="tsl-cmodel-group">
                  <div className="tsl-cmodel-group-head">
                    <span>{g.label}</span>
                    <span className="tsl-mono">{g.items.length}</span>
                  </div>
                  {g.items.map((item) => {
                    const active = isSelected(item);
                    return (
                      <button
                        key={`${g.key}::${item.model}`}
                        type="button"
                        className={`tsl-cmodel-item${active ? " is-active" : ""}`}
                        onClick={() => {
                          onSelectModel(item);
                          setOpen(false);
                        }}
                      >
                        <SparkIcon size={12} />
                        <span className="tsl-cmodel-item-name" title={item.model}>
                          {item.model}
                        </span>
                        {active && <span className="tsl-cmodel-check" aria-hidden="true">✓</span>}
                      </button>
                    );
                  })}
                </div>
              ))
            )}
          </div>

          <div className="tsl-cmodel-depth">
            <div className="tsl-cmodel-depth-head">
              <span>推理深度</span>
              <span className="tsl-cmodel-depth-hint">← →</span>
            </div>
            <div className="tsl-cmodel-depth-seg" role="radiogroup" aria-label="推理深度">
              {DEPTH_OPTIONS.map((opt) => {
                const active = thinkingDepth === opt.value;
                return (
                  <button
                    key={opt.value}
                    type="button"
                    role="radio"
                    aria-checked={active}
                    className={`tsl-cmodel-depth-btn${active ? " is-active" : ""}`}
                    onClick={() => onThinkingDepthChange(opt.value)}
                  >
                    {opt.label}
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
