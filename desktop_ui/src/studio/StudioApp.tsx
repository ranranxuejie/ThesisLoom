import { useCallback, useEffect, useRef, useState } from "react";
import { authLogout, fetchAuthStatus, fetchModelRouting } from "./api";
import { AppShell } from "./AppShell";
import { BrandLogo } from "./BrandLogo";
import type { StudioModel } from "./contract";
import { LoginModal } from "./LoginModal";
import { MaterialsModal } from "./MaterialsModal";
import { computeReadiness } from "./readiness";
import { inShell, installShellHotkeys, notifyShellTheme, onShellState } from "./shell";
import { KeyOnboardingModal } from "./KeyOnboardingModal";
import type { ModelRouting, RuntimeModelSettings, ThemeMode, ThemePreference } from "./types";
import { useStudio } from "./useStudio";

const THEME_KEY = "thesisloom:theme-mode";
const RUNTIME_KEY = "thesisloom:v3-runtime";

function loadThemePreference(): ThemePreference {
  try {
    const saved = localStorage.getItem(THEME_KEY);
    if (saved === "mono-light" || saved === "mono-dark" || saved === "system") return saved;
  } catch {
    /* ignore */
  }
  return "system";
}

function getSystemTheme(): ThemeMode {
  if (typeof window === "undefined" || !window.matchMedia) return "mono-dark";
  return window.matchMedia("(prefers-color-scheme: light)").matches ? "mono-light" : "mono-dark";
}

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
    thinking_depth: "medium",
  };
}

function saveRuntimeStorage(next: RuntimeModelSettings, publicMode: boolean) {
  try {
    const stored = publicMode ? { ...next, model_api_key: "" } : next;
    localStorage.setItem(RUNTIME_KEY, JSON.stringify(stored));
  } catch {
    /* ignore */
  }
}

export function StudioApp() {
  const [themePref, setThemePref] = useState<ThemePreference>(loadThemePreference);
  const [systemTheme, setSystemTheme] = useState<ThemeMode>(getSystemTheme);
  const theme: ThemeMode = themePref === "system" ? systemTheme : themePref;
  const [runtime, setRuntime] = useState<RuntimeModelSettings>(loadSavedRuntime);
  const [toast, setToast] = useState("");
  const [showMaterials, setShowMaterials] = useState(false);
  const [shellMaximized, setShellMaximized] = useState(false);
  const [authChecked, setAuthChecked] = useState(false);
  const [keyOnboardingOpen, setKeyOnboardingOpen] = useState(false);
  const [authState, setAuthState] = useState<{ public_mode: boolean; authenticated: boolean; username: string; is_admin: boolean }>({
    public_mode: false,
    authenticated: true,
    username: "",
    is_admin: false,
  });
  const desktopShell = inShell();

  useEffect(() => {
    void fetchAuthStatus()
      .then((res) =>
        setAuthState({
          public_mode: res.public_mode,
          authenticated: res.authenticated,
          username: res.username,
          is_admin: Boolean(res.is_admin),
        }),
      )
      .catch(() => {})
      .finally(() => setAuthChecked(true));
  }, []);

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    window.setTimeout(() => setToast((cur) => (cur === msg ? "" : cur)), 3600);
  }, []);

  const { state, actions } = useStudio(runtime, showToast);
  // Admins land on the admin console after a fresh visit with an existing
  // session, unless the URL explicitly points to another view.
  const adminLandedRef = useRef(false);
  useEffect(() => {
    if (!authState.is_admin || adminLandedRef.current) return;
    adminLandedRef.current = true;
    if (!new URLSearchParams(window.location.search).get("view")) {
      actions.setView("admin");
    }
  }, [authState.is_admin, actions]);
  // 每个项目只做一次「用后端路由覆盖本地 runtime」的初始化，避免刷新时覆盖用户手动选择
  const routingInitRef = useRef("");

  useEffect(() => {
    if (typeof window === "undefined" || !window.matchMedia) return;
    const mq = window.matchMedia("(prefers-color-scheme: light)");
    const onChange = (e: MediaQueryListEvent) => setSystemTheme(e.matches ? "mono-light" : "mono-dark");
    setSystemTheme(mq.matches ? "mono-light" : "mono-dark");
    if (mq.addEventListener) mq.addEventListener("change", onChange);
    else mq.addListener(onChange);
    return () => {
      if (mq.removeEventListener) mq.removeEventListener("change", onChange);
      else mq.removeListener(onChange);
    };
  }, []);

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", theme);
    try {
      localStorage.setItem(THEME_KEY, themePref);
    } catch {
      /* ignore */
    }
    notifyShellTheme(theme);
  }, [theme, themePref]);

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
        reviewer_model: String(prev.reviewer_model || ic.reviewer_model || ""),
        fast_model: String(prev.fast_model || ic.fast_model || ""),
        embed_model: prev.embed_model,
        rerank_model: prev.rerank_model,
      };
      saveRuntimeStorage(next, authState.public_mode);
      return next;
    });
  }, [state.ws?.inputs_config, authState.public_mode]);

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
      const reviewer = routing.reviewer_model || prev.reviewer_model || "";
      if (prev.model === lead && (prev.worker_model || "") === worker && (prev.reviewer_model || "") === reviewer) return prev;
      const next: RuntimeModelSettings = { ...prev, model: lead, worker_model: worker, reviewer_model: reviewer };
      saveRuntimeStorage(next, authState.public_mode);
      return next;
    });
  }, [state.ws?.model_routing, state.ws?.project, authState.public_mode]);

  // 应用某套 API 配置后：把后端实际生效的接入信息同步进 runtime。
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
          model_api_key: p.has_key ? "" : prev.model_api_key,
        };
        if (
          next.model_provider === prev.model_provider &&
          next.base_url === prev.base_url &&
          next.model_api_key === prev.model_api_key
        ) {
          return prev;
        }
        saveRuntimeStorage(next, authState.public_mode);
        return next;
      });
    } catch {
      /* 后端不可用或接口未就绪时保持原样 */
    }
  }, [authState.public_mode]);

  const updateRuntime = useCallback((patch: Partial<RuntimeModelSettings>) => {
    if (authState.public_mode && authState.authenticated) {
      const user = authState.username.trim().toLowerCase();
      if (user && Object.prototype.hasOwnProperty.call(patch, "model_api_key")) {
        try {
          const key = String(patch.model_api_key || "").trim();
          if (key) localStorage.setItem(`thesisloom:user-api-key:${user}`, key);
          else localStorage.removeItem(`thesisloom:user-api-key:${user}`);
        } catch {
          /* ignore */
        }
      }
    }
    setRuntime((prev) => {
      const next: RuntimeModelSettings = { ...prev, ...patch };
      saveRuntimeStorage(next, authState.public_mode);
      return next;
    });
  }, [authState.public_mode, authState.authenticated, authState.username]);

  // 公网模式下每个账号使用自己的本地 Key，避免同一浏览器切换账号时沿用上一位用户的密钥。
  useEffect(() => {
    if (!authChecked || !authState.public_mode || !authState.authenticated) return;
    const user = authState.username.trim().toLowerCase();
    if (!user) return;
    let saved = "";
    try {
      saved = localStorage.getItem(`thesisloom:user-api-key:${user}`) || "";
      const raw = localStorage.getItem(RUNTIME_KEY);
      if (raw) {
        const parsed = JSON.parse(raw) as RuntimeModelSettings;
        if (parsed && typeof parsed === "object") saveRuntimeStorage({ ...parsed, model_api_key: saved }, true);
      }
    } catch {
      /* ignore */
    }
    setRuntime((prev) => (prev.model_api_key === saved ? prev : { ...prev, model_api_key: saved }));
  }, [authChecked, authState.public_mode, authState.authenticated, authState.username]);

  const applyRouting = useCallback(
    (routing: ModelRouting) => {
      setRuntime((prev) => {
        const next: RuntimeModelSettings = {
          ...prev,
          model: routing.lead_model || prev.model,
          worker_model: routing.worker_model || "",
          reviewer_model: routing.reviewer_model || "",
          fast_model: routing.fast_model || prev.fast_model || "",
        };
        saveRuntimeStorage(next, authState.public_mode);
        return next;
      });
      if (authState.public_mode) return;
      void actions.refresh();
      void syncRuntimeConnection(state.ws?.project || "");
    },
    [actions, state.ws?.project, syncRuntimeConnection, authState.public_mode],
  );

  // 设置里的主题变化同步到界面（用户手动选“跟随系统”时不被后端单色值覆盖）
  useEffect(() => {
    const t = state.settings.theme as ThemePreference | undefined;
    if (!t || themePref === "system") return;
    if ((t === "mono-light" || t === "mono-dark" || t === "system") && t !== themePref) {
      setThemePref(t);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [state.settings.theme]);

  const applyThemePref = useCallback(
    (next: ThemePreference) => {
      setThemePref(next);
      const persistTheme: ThemeMode = next === "system" ? getSystemTheme() : next;
      void actions.saveSettings({ theme: persistTheme });
    },
    [actions],
  );

  const model: StudioModel = {
    state,
    actions,
    runtime,
    readiness: computeReadiness(state.ws, runtime),
    theme,
    themePref,
    onSetThemePref: applyThemePref,
    onToggleTheme: () => {
      const next: ThemePreference =
        themePref === "system" ? "mono-dark" : themePref === "mono-dark" ? "mono-light" : "system";
      applyThemePref(next);
    },
    onOpenMaterials: () => setShowMaterials(true),
    desktopShell,
    settings: state.settings,
    authUser: authState.public_mode && authState.authenticated ? authState.username : undefined,
    publicMode: authState.public_mode,
    isAdmin: authState.is_admin,
    onUpdateRuntime: updateRuntime,
    onLogout: () => {
      void authLogout()
        .catch(() => undefined)
        .finally(() => {
          setAuthState({ public_mode: true, authenticated: false, username: "", is_admin: false });
          setKeyOnboardingOpen(false);
          showToast("已退出登录");
        });
    },
  };

  const onboardingUser =
    authState.public_mode && authState.authenticated && !authState.is_admin
      ? authState.username.trim().toLowerCase()
      : "";
  const onboardingFlag = onboardingUser ? `thesisloom:key-onboarding:${onboardingUser}` : "";

  useEffect(() => {
    if (!authChecked || !onboardingUser || !onboardingFlag) return;
    if (keyOnboardingOpen) return;
    try {
      if (localStorage.getItem(onboardingFlag)) return;
    } catch {
      /* ignore */
    }
    if (model.readiness.model.hasKey) return;
    setKeyOnboardingOpen(true);
  }, [authChecked, onboardingUser, onboardingFlag, keyOnboardingOpen, model.readiness.model.hasKey]);

  const finishKeyOnboarding = useCallback(
    (status: "done" | "skipped") => {
      if (onboardingFlag) {
        try {
          localStorage.setItem(onboardingFlag, status);
        } catch {
          /* ignore */
        }
      }
      setKeyOnboardingOpen(false);
    },
    [onboardingFlag],
  );
  const handleKeyOnboardingSaved = useCallback(() => finishKeyOnboarding("done"), [finishKeyOnboarding]);
  const handleKeyOnboardingSkip = useCallback(() => finishKeyOnboarding("skipped"), [finishKeyOnboarding]);

  if (!authChecked) {
    return (
      <div className="tsl-splash">
        <BrandLogo size={40} />
        <div style={{ fontSize: 15, fontWeight: 700, letterSpacing: "-0.01em" }}>ThesisLoom</div>
        <div style={{ width: 240, height: 4, borderRadius: 999, background: "var(--border)", overflow: "hidden" }}>
          <div style={{ width: "92%", height: "100%", borderRadius: 999, background: "var(--accent-fill)", transition: "width 0.25s ease" }} />
        </div>
        <div className="tsl-muted" style={{ fontSize: 12.5 }}>
          正在校验会话凭证并装载工作区… <span className="tsl-mono">96%</span>
        </div>
      </div>
    );
  }

  return (
    <>
      <AppShell model={model} applyRouting={applyRouting} />

      {showMaterials && state.ws && (
        <MaterialsModal
          project={state.ws.project}
          bb={state.ws.blackboard}
          onClose={() => setShowMaterials(false)}
          onSaved={() => void actions.refresh()}
          onToast={showToast}
        />
      )}

      {toast && <div className="tsl-toast">{toast}</div>}

      {keyOnboardingOpen && onboardingUser && (
        <KeyOnboardingModal
          model={model}
          onSaved={handleKeyOnboardingSaved}
          onSkip={handleKeyOnboardingSkip}
        />
      )}

      {authState.public_mode && !authState.authenticated && (
        <LoginModal
          onSuccess={(username, isAdmin) => {
            setAuthState({ public_mode: true, authenticated: true, username, is_admin: Boolean(isAdmin) });
            if (isAdmin) actions.setView("admin");
            else void actions.refresh();
          }}
        />
      )}

      {shellMaximized ? null : null}
    </>
  );
}
