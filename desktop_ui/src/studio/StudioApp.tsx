import { useCallback, useEffect, useRef, useState } from "react";
import { fetchModelRouting } from "./api";
import { AppShell } from "./AppShell";
import type { StudioModel } from "./contract";
import { MaterialsModal } from "./MaterialsModal";
import { SettingsModal, WritingProfileModal } from "./Modals";
import { inShell, installShellHotkeys, notifyShellTheme, onShellState } from "./shell";
import type { ModelRouting, RuntimeModelSettings, ThemeMode } from "./types";
import { useStudio } from "./useStudio";

const THEME_KEY = "thesisloom:theme-mode";
const RUNTIME_KEY = "thesisloom:v3-runtime";

function loadSavedRuntime(): RuntimeModelSettings {
  try {
    const raw = localStorage.getItem(RUNTIME_KEY);
    if (raw) {
      const parsed = JSON.parse(raw) as RuntimeModelSettings;
      if (parsed && parsed.model) return parsed;
    }
  } catch {
    /* ignore */
  }
  return {
    model_provider: "base_url",
    base_url: "",
    model_api_key: "",
    model: "DeepSeek-V4.1-Flash",
    worker_model: "",
    fast_model: "",
  };
}

export function StudioApp() {
  const [theme, setTheme] = useState<ThemeMode>(() =>
    localStorage.getItem(THEME_KEY) === "mono-dark" ? "mono-dark" : "mono-light",
  );
  const [runtime, setRuntime] = useState<RuntimeModelSettings>(loadSavedRuntime);
  const [toast, setToast] = useState("");
  const [showProfile, setShowProfile] = useState(false);
  const [showSettings, setShowSettings] = useState(false);
  const [showMaterials, setShowMaterials] = useState(false);
  const [shellMaximized, setShellMaximized] = useState(false);
  const desktopShell = inShell();

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    window.setTimeout(() => setToast((cur) => (cur === msg ? "" : cur)), 3600);
  }, []);

  const { state, actions } = useStudio(runtime, showToast);
  // 每个项目只做一次「用后端路由覆盖本地 runtime」的初始化，避免刷新时覆盖用户手动选择
  const routingInitRef = useRef("");

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", theme);
    localStorage.setItem(THEME_KEY, theme);
    notifyShellTheme(theme);
  }, [theme]);

  useEffect(() => {
    const offState = onShellState(setShellMaximized);
    const offKeys = installShellHotkeys();
    return () => {
      offState();
      offKeys();
    };
  }, []);

  // 首次连上工作区时，用项目 inputs.json 里的模型配置补全本地运行时设置
  useEffect(() => {
    const ic = (state.ws?.inputs_config || {}) as Record<string, unknown>;
    if (!ic || Object.keys(ic).length === 0) return;
    setRuntime((prev) => {
      if (prev.model_api_key && prev.base_url) return prev;
      const next: RuntimeModelSettings = {
        model_provider: String(ic.model_provider || prev.model_provider || "base_url"),
        base_url: String(ic.base_url || prev.base_url || ""),
        model_api_key: String(ic.model_api_key || prev.model_api_key || ""),
        model: String(ic.model || prev.model || "DeepSeek-V4.1-Flash"),
        worker_model: String(prev.worker_model || ic.worker_model || ""),
        fast_model: String(prev.fast_model || ic.fast_model || ""),
        embed_model: prev.embed_model,
        rerank_model: prev.rerank_model,
      };
      localStorage.setItem(RUNTIME_KEY, JSON.stringify(next));
      return next;
    });
  }, [state.ws?.inputs_config]);

  // 后端已持久化双模型路由时，用它的 lead/worker 覆盖本地（不覆盖 api_key）
  useEffect(() => {
    const routing = state.ws?.model_routing;
    if (!routing) return;
    const key = state.ws?.project || "";
    if (routingInitRef.current === key) return;
    routingInitRef.current = key;
    setRuntime((prev) => {
      const lead = routing.lead_model || prev.model;
      const worker = routing.worker_model || prev.worker_model || "";
      if (prev.model === lead && (prev.worker_model || "") === worker) return prev;
      const next: RuntimeModelSettings = { ...prev, model: lead, worker_model: worker };
      localStorage.setItem(RUNTIME_KEY, JSON.stringify(next));
      return next;
    });
  }, [state.ws?.model_routing, state.ws?.project]);

  // 应用某套 API 配置后：把后端实际生效的接入信息同步进 runtime。
  // 聊天请求会带上 runtime，若本地残留旧的 base_url / key，会盖掉刚激活的配置，所以这里必须对齐。
  const syncRuntimeConnection = useCallback(async (projectSlug: string) => {
    if (!projectSlug) return;
    try {
      const res = await fetchModelRouting(projectSlug);
      const p = res.provider;
      if (!p) return;
      setRuntime((prev) => {
        const next: RuntimeModelSettings = {
          ...prev,
          model_provider: p.model_provider || prev.model_provider,
          base_url: p.base_url || prev.base_url,
          // 后端已保存密钥时清空本地密钥，让后端使用配置里的 key
          model_api_key: p.has_key ? "" : prev.model_api_key,
        };
        if (
          next.model_provider === prev.model_provider &&
          next.base_url === prev.base_url &&
          next.model_api_key === prev.model_api_key
        ) {
          return prev;
        }
        localStorage.setItem(RUNTIME_KEY, JSON.stringify(next));
        return next;
      });
    } catch {
      /* 后端不可用或接口未就绪时保持原样 */
    }
  }, []);

  // 应用双模型路由后：同步 runtime（规划=lead / 执行=worker / fast），再刷新工作区
  const applyRouting = useCallback(
    (routing: ModelRouting) => {
      setRuntime((prev) => {
        const next: RuntimeModelSettings = {
          ...prev,
          model: routing.lead_model || prev.model,
          worker_model: routing.worker_model || "",
          fast_model: routing.fast_model || prev.fast_model || "",
        };
        localStorage.setItem(RUNTIME_KEY, JSON.stringify(next));
        return next;
      });
      void actions.refresh();
      void syncRuntimeConnection(state.ws?.project || "");
    },
    [actions, state.ws?.project, syncRuntimeConnection],
  );

  const model: StudioModel = {
    state,
    actions,
    runtime,
    theme,
    onToggleTheme: () => setTheme((t) => (t === "mono-light" ? "mono-dark" : "mono-light")),
    onOpenSettings: () => setShowSettings(true),
    onOpenProfile: () => setShowProfile(true),
    onOpenMaterials: () => setShowMaterials(true),
    desktopShell,
  };

  return (
    <>
      <AppShell model={model} applyRouting={applyRouting} />

      {showProfile && state.ws && (
        <WritingProfileModal
          project={state.ws.project}
          globalProfile={state.ws.global_profile}
          projectProfile={state.ws.blackboard.profile_override}
          onClose={() => setShowProfile(false)}
          onSaved={() => void actions.refresh()}
          onToast={showToast}
        />
      )}

      {showSettings && (
        <SettingsModal
          runtime={runtime}
          onChange={(next) => {
            setRuntime(next);
            localStorage.setItem(RUNTIME_KEY, JSON.stringify(next));
          }}
          onClose={() => setShowSettings(false)}
          onToast={showToast}
        />
      )}

      {showMaterials && state.ws && (
        <MaterialsModal
          project={state.ws.project}
          bb={state.ws.blackboard}
          onClose={() => setShowMaterials(false)}
          onSaved={() => void actions.refresh()}
          onToast={showToast}
        />
      )}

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
            maxWidth: "70vw",
          }}
        >
          {toast}
        </div>
      )}

      {shellMaximized ? null : null}
    </>
  );
}
