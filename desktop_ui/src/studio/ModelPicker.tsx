// 顶栏模型选择弹层：多套 API 配置的保存 / 切换 / 删除，规划模型（贵）+ 执行模型（便宜）分工。
// 只负责 UI 与 API 接线；应用成功后把生效路由交回 StudioApp 统一写 runtime / localStorage。
import { useCallback, useEffect, useRef, useState } from "react";
import {
  activateModelProfile,
  deleteModelProfile,
  fetchModelProfiles,
  fetchModelRouting,
  fetchRemoteModels,
  saveModelProfile,
  testModelConn,
  type ModelProfile,
} from "./api";
import type { ModelRouting, ModelRoutingPayload, ModelUsage, RuntimeModelSettings } from "./types";

export interface ModelPickerProps {
  project: string;
  runtime: RuntimeModelSettings;
  usage?: ModelUsage[];
  inline?: boolean;
  onSaved: (routing: ModelRouting) => void;
  onClose: () => void;
  onToast: (msg: string) => void;
}

type ProviderId = "deepseek" | "openai_compat";

const DEEPSEEK_BASE_URL = "https://api.deepseek.com";
const OPENAI_COMPAT_DEFAULT_BASE_URL = "https://agi.tongji.edu.cn/v1";
// 内置测试代理已移除：用户手填此类端点时直接拦截保存
const BLOCKED_ENDPOINT_PATTERN = /acai|onrender/i;
const BLOCKED_ENDPOINT_MESSAGE = "已移除内置测试代理，请填写真实的 OpenAI 兼容端点";

const PROVIDER_OPTIONS: Array<{ id: ProviderId; label: string }> = [
  { id: "deepseek", label: "DeepSeek 官方" },
  { id: "openai_compat", label: "OpenAI 兼容" },
];

const DATALIST_ID = "tsl-modelpop-models";

function normalizeProvider(raw: string): ProviderId {
  return (raw || "").trim().toLowerCase() === "deepseek" ? "deepseek" : "openai_compat";
}

function trimUrl(u: string): string {
  return (u || "").trim().replace(/\/+$/, "");
}

/** 归一化 base_url：DeepSeek 官方固定端点；历史遗留的失效端点不展示、不落库。 */
function sanitizeBaseUrl(raw: string, prov: ProviderId): string {
  if (prov === "deepseek") return DEEPSEEK_BASE_URL;
  const v = (raw || "").trim();
  if (!v || BLOCKED_ENDPOINT_PATTERN.test(v)) return OPENAI_COMPAT_DEFAULT_BASE_URL;
  return v;
}

function fmtTokens(n: number): string {
  if (!n) return "0";
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return String(n);
}

function summarize(usage: ModelUsage[], role: "planner" | "executor"): { calls: number; tokens: number } {
  let calls = 0;
  let tokens = 0;
  for (const u of usage) {
    if ((u.role || "").toLowerCase() !== role) continue;
    calls += u.calls || 0;
    tokens += (u.input_tokens || 0) + (u.output_tokens || 0);
  }
  return { calls, tokens };
}

function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

export function ModelPicker({ project, runtime, usage, inline, onSaved, onClose, onToast }: ModelPickerProps) {
  const [open, setOpen] = useState(Boolean(inline));
  const [profiles, setProfiles] = useState<ModelProfile[]>([]);
  const [activeId, setActiveId] = useState("");
  const [routeInfo, setRouteInfo] = useState<ModelRoutingPayload | null>(null);
  const [profileId, setProfileId] = useState("");
  const [name, setName] = useState("");
  const [provider, setProvider] = useState<ProviderId>("openai_compat");
  const [baseUrl, setBaseUrl] = useState(OPENAI_COMPAT_DEFAULT_BASE_URL);
  const [apiKey, setApiKey] = useState("");
  const [masked, setMasked] = useState("");
  const [hasKey, setHasKey] = useState(false);
  const [lead, setLead] = useState(runtime.model || "");
  const [worker, setWorker] = useState(runtime.worker_model || "");
  const [reviewer, setReviewer] = useState(runtime.reviewer_model || "");
  const [fast, setFast] = useState(runtime.fast_model || "");
  const [models, setModels] = useState<string[]>([]);
  const [usageRows, setUsageRows] = useState<ModelUsage[]>(usage || []);
  const [err, setErr] = useState("");
  const [status, setStatus] = useState("");
  const [busy, setBusy] = useState<"" | "routing" | "models" | "save" | "apply" | "delete">("");
  const anchorRef = useRef<HTMLDivElement | null>(null);

  const closePanel = useCallback(() => {
    if (!inline) setOpen(false);
    onClose();
  }, [inline, onClose]);

  const fillFromProfile = (p: ModelProfile) => {
    const prov = normalizeProvider(p.provider);
    setProfileId(p.id);
    setName(p.name || "");
    setProvider(prov);
    setBaseUrl(sanitizeBaseUrl(p.base_url, prov));
    setLead(p.lead_model || "");
    setWorker(p.worker_model || "");
    setReviewer(p.reviewer_model || "");
    setFast(p.fast_model || "");
    setMasked(p.api_key_masked || "");
    setHasKey(Boolean(p.api_key_masked));
    setApiKey("");
    setErr("");
    setStatus("");
  };

  const seedFromRuntime = (route: ModelRoutingPayload | null) => {
    const prov = normalizeProvider(route?.provider?.model_provider || runtime.model_provider || "");
    setProfileId("");
    setName("");
    setProvider(prov);
    const bu = (route?.provider?.base_url || runtime.base_url || "").trim();
    setBaseUrl(sanitizeBaseUrl(bu, prov));
    setLead(route?.routing?.lead_model || runtime.model || "");
    setWorker(route?.routing?.worker_model || runtime.worker_model || "");
    setReviewer(route?.routing?.reviewer_model || runtime.reviewer_model || "");
    setFast(route?.routing?.fast_model || runtime.fast_model || "");
    setMasked(route?.provider?.api_key_masked || "");
    setHasKey(Boolean(route?.provider?.has_key));
    setApiKey("");
    setErr("");
    setStatus("");
  };

  // 打开面板：拉一次配置列表 + 当前项目生效路由 / 用量
  const openPanel = useCallback(async () => {
    setOpen(true);
    setErr("");
    setStatus("");
    setApiKey("");
    setModels([]);
    setRouteInfo(null);
    setProfiles([]);
    setActiveId("");
    setProfileId("");
    setName("");
    setProvider(normalizeProvider(runtime.model_provider));
    setBaseUrl(sanitizeBaseUrl(runtime.base_url, normalizeProvider(runtime.model_provider)));
    setLead(runtime.model || "");
    setWorker(runtime.worker_model || "");
    setReviewer(runtime.reviewer_model || "");
    setFast(runtime.fast_model || "");
    setMasked("");
    setHasKey(false);
    setUsageRows(usage || []);
    setBusy("routing");
    const [profRes, routeRes] = await Promise.allSettled([
      fetchModelProfiles(),
      project ? fetchModelRouting(project) : Promise.resolve(null),
    ]);
    let route: ModelRoutingPayload | null = null;
    if (routeRes.status === "fulfilled" && routeRes.value) {
      route = routeRes.value;
      setRouteInfo(route);
      if (Array.isArray(route.usage)) setUsageRows(route.usage);
    }
    if (profRes.status === "fulfilled") {
      const list = profRes.value.profiles || [];
      setProfiles(list);
      setActiveId(profRes.value.active_id || "");
      const leadModel = route?.routing?.lead_model || "";
      const workerModel = route?.routing?.worker_model || "";
      const routeBase = trimUrl(route?.provider?.base_url || "");
      const matched = list.find(
        (p) =>
          leadModel &&
          p.lead_model === leadModel &&
          p.worker_model === workerModel &&
          (!routeBase || trimUrl(p.base_url) === routeBase),
      );
      // 优先用后端标记的 active_id；路由匹配只在 active 失效时兜底（同名/同配置可能重复）
      const preferred =
        list.find((p) => p.id === profRes.value.active_id) || matched || list[0] || null;
      if (preferred) fillFromProfile(preferred);
      else seedFromRuntime(route);
    } else {
      setErr(`读取配置列表失败：${errText(profRes.reason)}`);
      seedFromRuntime(route);
    }
    setBusy("");
  }, [project, runtime, usage]);

  // inline 模式下挂载即自动加载配置列表
  useEffect(() => {
    if (inline) void openPanel();
  }, [inline, openPanel]);

  // 点击外部 / Esc 关闭（仅浮层模式）
  useEffect(() => {
    if (!open || inline) return;
    const onDown = (e: MouseEvent) => {
      const el = anchorRef.current;
      if (el && e.target instanceof Node && !el.contains(e.target)) closePanel();
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        closePanel();
      }
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey, true);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey, true);
    };
  }, [open, closePanel]);

  const effectiveBaseUrl = provider === "deepseek" ? DEEPSEEK_BASE_URL : baseUrl.trim();
  const urlBlocked = provider !== "deepseek" && BLOCKED_ENDPOINT_PATTERN.test(baseUrl);
  const busyAny = busy !== "";

  const modelOptions = (current: string): string[] => {
    const set = new Set(models.filter(Boolean));
    if (current.trim()) set.add(current.trim());
    return Array.from(set);
  };

  const chooseProvider = (next: ProviderId) => {
    setErr("");
    setStatus("");
    setProvider(next);
    if (next === "deepseek") {
      setBaseUrl(DEEPSEEK_BASE_URL);
    } else if (!baseUrl.trim() || trimUrl(baseUrl) === DEEPSEEK_BASE_URL) {
      setBaseUrl(OPENAI_COMPAT_DEFAULT_BASE_URL);
    }
  };

  const selectProfile = (id: string) => {
    setErr("");
    setStatus("");
    if (!id) {
      seedFromRuntime(routeInfo);
      return;
    }
    const p = profiles.find((x) => x.id === id);
    if (p) fillFromProfile(p);
  };

  const pullModels = async () => {
    setErr("");
    setStatus("");
    setBusy("models");
    try {
      const res = await fetchRemoteModels(project, {
        baseUrl: effectiveBaseUrl,
        apiKey: apiKey.trim(),
        refresh: true,
      });
      if (!res.ok) {
        setErr(res.message || "拉取模型列表失败");
        return;
      }
      const list = (res.models || []).map((m) => String(m).trim()).filter(Boolean);
      setModels(list);
      if (list.length === 0) setErr("后端返回空模型列表，可直接手填模型 ID");
      else setStatus(res.cached ? `已加载本地缓存 ${list.length} 个模型` : `已拉取 ${list.length} 个模型`);
    } finally {
      setBusy("");
    }
  };

  const fallbackRouting = (p?: ModelProfile | null): ModelRouting => ({
    lead_model: p?.lead_model || lead.trim() || runtime.model,
    worker_model: p?.worker_model || worker.trim(),
    reviewer_model: p?.reviewer_model || reviewer.trim() || undefined,
    fast_model: p?.fast_model || fast.trim() || p?.lead_model || lead.trim() || runtime.model,
    embed_model: routeInfo?.routing?.embed_model || "",
    rerank_model: routeInfo?.routing?.rerank_model || "",
  });

  /** 保存表单；成功返回配置 id，校验失败返回 null（错误已写进 err）。 */
  const saveForm = async (): Promise<string | null> => {
    const nm = name.trim();
    if (!nm) {
      setErr("请填写配置名称");
      return null;
    }
    if (!lead.trim()) {
      setErr("请先选择规划模型");
      return null;
    }
    if (!worker.trim()) {
      setErr("请先选择执行模型");
      return null;
    }
    if (provider !== "deepseek" && !baseUrl.trim()) {
      setErr("请填写 Base URL");
      return null;
    }
    if (urlBlocked) {
      setErr(BLOCKED_ENDPOINT_MESSAGE);
      return null;
    }
    const res = await saveModelProfile({
      id: profileId || undefined,
      name: nm,
      provider,
      base_url: effectiveBaseUrl,
      api_key: apiKey.trim() || undefined,
      lead_model: lead.trim(),
      worker_model: worker.trim(),
      reviewer_model: reviewer.trim() || undefined,
      fast_model: fast.trim() || undefined,
    });
    let list = res.profiles || [];
    let saved = list.find((p) =>
      profileId ? p.id === profileId : p.name === nm && normalizeProvider(p.provider) === provider,
    );
    if (!saved) {
      // 后端未回传可定位的配置时兜底刷新一次
      try {
        const fresh = await fetchModelProfiles();
        list = fresh.profiles || [];
        setActiveId(fresh.active_id || "");
        saved = list.find((p) => (profileId ? p.id === profileId : p.name === nm));
      } catch {
        /* ignore */
      }
    }
    setProfiles(list);
    if (saved) fillFromProfile(saved);
    else setProfileId(profileId);
    return saved?.id || profileId || null;
  };

  const saveOnly = async () => {
    setErr("");
    setStatus("");
    setBusy("save");
    try {
      const id = await saveForm();
      if (!id) return;
      onToast(`已保存配置「${name.trim()}」`);
    } catch (e) {
      setErr(`保存失败：${errText(e)}`);
    } finally {
      setBusy("");
    }
  };

  const applyProfile = async (id: string, p?: ModelProfile | null) => {
    if (!project) {
      setErr("请先选择项目后再应用配置");
      return false;
    }
    const res = await activateModelProfile(id, project);
    onSaved(res.routing || fallbackRouting(p));
    return true;
  };

  const applySelected = async () => {
    if (!profileId) return;
    const p = profiles.find((x) => x.id === profileId) || null;
    if (p && BLOCKED_ENDPOINT_PATTERN.test(p.base_url || "")) {
      setErr(BLOCKED_ENDPOINT_MESSAGE);
      return;
    }
    setErr("");
    setStatus("");
    setBusy("apply");
    try {
      if (await applyProfile(profileId, p)) {
        onToast(`已应用配置「${p?.name || name.trim()}」`);
        setOpen(false);
        onClose();
      }
    } catch (e) {
      setErr(`应用失败：${errText(e)}`);
    } finally {
      setBusy("");
    }
  };

  const saveAndApply = async () => {
    setErr("");
    setStatus("");
    setBusy("save");
    try {
      const id = await saveForm();
      if (!id) return;
      if (await applyProfile(id, profiles.find((x) => x.id === id) || null)) {
        onToast(`已保存并应用配置「${name.trim()}」`);
        setOpen(false);
        onClose();
      }
    } catch (e) {
      setErr(`保存并应用失败：${errText(e)}`);
    } finally {
      setBusy("");
    }
  };

  const removeSelected = async () => {
    if (!profileId) return;
    const p = profiles.find((x) => x.id === profileId);
    if (!p) return;
    if (!window.confirm(`确定删除配置「${p.name}」？该操作不可撤销。`)) return;
    setErr("");
    setStatus("");
    setBusy("delete");
    try {
      await deleteModelProfile(p.id);
      const fresh = await fetchModelProfiles();
      const list = fresh.profiles || [];
      setProfiles(list);
      setActiveId(fresh.active_id || "");
      const next = list.find((x) => x.id === fresh.active_id) || list[0] || null;
      if (next) fillFromProfile(next);
      else seedFromRuntime(routeInfo);
      onToast(`已删除配置「${p.name}」`);
    } catch (e) {
      setErr(`删除失败：${errText(e)}`);
    } finally {
      setBusy("");
    }
  };

  const planner = summarize(usageRows, "planner");
  const executor = summarize(usageRows, "executor");
  const leadLabel = runtime.model || "未配置模型";
  const workerLabel = runtime.worker_model || "";
  const triggerText = workerLabel ? `规划 ${leadLabel} · 执行 ${workerLabel}` : `规划 ${leadLabel}`;
  const triggerTitle = workerLabel
    ? `规划模型：${leadLabel}\n执行模型：${workerLabel}\n点击管理 API 配置`
    : `规划模型：${leadLabel}\n点击管理 API 配置`;

  const actualLead = (runtime.model || routeInfo?.routing?.lead_model || "").trim();
  const actualWorker = (runtime.worker_model || routeInfo?.routing?.worker_model || "").trim();
  const routeMatchedId =
    (actualLead &&
      profiles.find(
        (p) =>
          p.lead_model === actualLead &&
          (!actualWorker || p.worker_model === actualWorker || (!p.worker_model && actualWorker === actualLead)),
      )?.id) ||
    "";
  // 只有当配置档与当前项目顶栏展示的实际生效模型一致时才标「当前生效」
  const effectiveId = actualLead ? routeMatchedId : profiles.some((p) => p.id === activeId) ? activeId : "";
  const canApply = Boolean(profileId && project && !busyAny && !urlBlocked);
  const canSave = !busyAny && !urlBlocked;

  const runConnTest = async () => {
    setErr("");
    setStatus("");
    try {
      const res = await testModelConn({
        ...runtime,
        model_provider: provider === "deepseek" ? "deepseek" : "base_url",
        base_url: trimUrl(baseUrl),
        model_api_key: apiKey.trim() || runtime.model_api_key,
        model: lead.trim() || runtime.model,
        worker_model: worker.trim() || runtime.worker_model,
      });
      if (res.ok) {
        setStatus(res.message || "连接测试通过 ✓");
        onToast("模型连接测试通过");
      } else {
        setErr(res.message || "连接测试失败");
      }
    } catch (e) {
      setErr(`连接失败：${errText(e)}`);
    }
  };

  const renderModelField = (
    kind: "lead" | "worker",
    value: string,
    onChange: (v: string) => void,
    placeholder: string,
  ) => {
    const inputId = `tsl-modelpop-${kind}`;
    return (
      <div className="tsl-modelpop-row">
        <label className="tsl-modelpop-label" htmlFor={inputId}>
          {kind === "lead" ? "规划模型（贵，负责拆解与决策）" : "执行模型（便宜，按指令干活）"}
        </label>
        {models.length > 0 ? (
          <select
            id={inputId}
            className="tsl-select"
            value={value}
            onChange={(e) => onChange(e.target.value)}
          >
            {!value && <option value="">请选择模型…</option>}
            {modelOptions(value).map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>
        ) : (
          <input
            id={inputId}
            className="tsl-input"
            list={DATALIST_ID}
            value={value}
            placeholder={placeholder}
            onChange={(e) => onChange(e.target.value)}
          />
        )}
      </div>
    );
  };

  return (
    <div className="tsl-modelpop-anchor" ref={anchorRef}>
      {!inline && (
        <button
          type="button"
          className={`tsl-chip mono tsl-modelpop-trigger${open ? " open" : ""}`}
          title={triggerTitle}
          aria-haspopup="dialog"
          aria-expanded={open}
          onClick={() => {
            if (open) closePanel();
            else void openPanel();
          }}
        >
          <span className="tsl-modelpop-trigger-text">{triggerText}</span>
          <span className="tsl-modelpop-caret">▾</span>
        </button>
      )}

      {(open || inline) && (
        <div
          className={inline ? "tsl-modelpop tsl-modelpop-inline" : "tsl-modelpop"}
          role={inline ? "region" : "dialog"}
          aria-label="模型与 API 配置"
          style={
            inline
              ? {
                  position: "static",
                  width: "100%",
                  maxWidth: "none",
                  boxShadow: "none",
                  border: "none",
                  padding: 0,
                  marginTop: 4,
                  background: "transparent",
                }
              : undefined
          }
          onPointerDown={(e) => e.stopPropagation()}
          onDoubleClick={(e) => e.stopPropagation()}
        >
          {!inline && (
            <div className="tsl-modelpop-head">
              <strong className="tsl-modelpop-title">模型配置</strong>
              <span className="tsl-muted">多套 API 配置，规划/执行模型分开</span>
            </div>
          )}

          <div className="tsl-modelpop-truth">
            <span className="tsl-chip ok">当前项目生效</span>
            <span className="tsl-mono" style={{ fontSize: 12 }}>
              规划 {leadLabel}
              {workerLabel && workerLabel !== leadLabel ? ` · 执行 ${workerLabel}` : ""}
              {runtime.reviewer_model ? ` · 审稿 ${runtime.reviewer_model}` : ""}
            </span>
          </div>

          <div className="tsl-modelpop-body">
            <div className="tsl-modelpop-row">
              <label className="tsl-modelpop-label" htmlFor="tsl-modelpop-profile">
                已保存配置
              </label>
              <div className="tsl-modelpop-actions">
                <select
                  id="tsl-modelpop-profile"
                  className="tsl-select"
                  value={profileId}
                  onChange={(e) => selectProfile(e.target.value)}
                  disabled={busyAny}
                >
                  <option value="">＋ 新建配置</option>
                  {profiles.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                      {effectiveId === p.id ? "（当前生效）" : ""}
                    </option>
                  ))}
                </select>
                <button className="tsl-btn" onClick={() => void applySelected()} disabled={!canApply}>
                  应用
                </button>
                <button
                  className="tsl-btn"
                  onClick={() => void removeSelected()}
                  disabled={!profileId || busyAny}
                >
                  删除
                </button>
              </div>
              {busy === "routing" && <span className="tsl-modelpop-note">正在读取配置…</span>}
            </div>

            <div className="tsl-modelpop-row">
              <label className="tsl-modelpop-label" htmlFor="tsl-modelpop-name">
                配置名称
              </label>
              <input
                id="tsl-modelpop-name"
                className="tsl-input"
                value={name}
                placeholder="例如：同济 DeepSeek / DeepSeek 官方"
                onChange={(e) => setName(e.target.value)}
              />
            </div>

            <div className="tsl-modelpop-row">
              <span className="tsl-modelpop-label">接入方式</span>
              <div className="tsl-modelpop-seg" role="radiogroup" aria-label="接入方式">
                {PROVIDER_OPTIONS.map((p) => (
                  <button
                    key={p.id}
                    type="button"
                    role="radio"
                    aria-checked={provider === p.id}
                    className={`tsl-modelpop-seg-btn${provider === p.id ? " active" : ""}`}
                    onClick={() => chooseProvider(p.id)}
                  >
                    {p.label}
                  </button>
                ))}
              </div>
            </div>

            <div className="tsl-modelpop-row">
              <label className="tsl-modelpop-label" htmlFor="tsl-modelpop-baseurl">
                Base URL
              </label>
              <input
                id="tsl-modelpop-baseurl"
                className={`tsl-input${provider === "deepseek" ? " tsl-modelpop-readonly" : ""}`}
                value={provider === "deepseek" ? DEEPSEEK_BASE_URL : baseUrl}
                readOnly={provider === "deepseek"}
                placeholder="https://api.openai.com/v1"
                onChange={(e) => setBaseUrl(e.target.value)}
              />
              {urlBlocked && <div className="tsl-modelpop-err">{BLOCKED_ENDPOINT_MESSAGE}</div>}
            </div>

            <div className="tsl-modelpop-row">
              <label className="tsl-modelpop-label" htmlFor="tsl-modelpop-apikey">
                API Key
              </label>
              <input
                id="tsl-modelpop-apikey"
                className="tsl-input"
                type="password"
                autoComplete="off"
                value={apiKey}
                placeholder={masked || (hasKey ? "已保存，留空不修改" : "sk-...")}
                onChange={(e) => setApiKey(e.target.value)}
              />
              <span className="tsl-modelpop-note">
                {masked
                  ? `已保存：${masked} · API Key 仅保存在您本地浏览器`
                  : "API Key 仅保存在您本地浏览器"}
              </span>
            </div>

            {renderModelField("lead", lead, setLead, "例如 DeepSeek-V4.1-Flash")}
            {renderModelField("worker", worker, setWorker, "例如 Qwen3.8-Flash-Next")}

            <div className="tsl-modelpop-row">
              <label className="tsl-modelpop-label" htmlFor="tsl-modelpop-reviewer">
                独立审稿模型（可选，异构盲审避免同源盲区；留空沿用规划模型）
              </label>
              <input
                id="tsl-modelpop-reviewer"
                className="tsl-input"
                list={DATALIST_ID}
                value={reviewer}
                placeholder="例如 claude-3-7-sonnet / gpt-4o / qwen-max（留空则沿用规划模型）"
                onChange={(e) => setReviewer(e.target.value)}
              />
            </div>

            <div className="tsl-modelpop-row">
              <label className="tsl-modelpop-label" htmlFor="tsl-modelpop-fast">
                快模型（可选，摘要抽取；留空沿用规划模型）
              </label>
              <input
                id="tsl-modelpop-fast"
                className="tsl-input"
                list={DATALIST_ID}
                value={fast}
                placeholder="留空即与规划模型一致"
                onChange={(e) => setFast(e.target.value)}
              />
            </div>

            <datalist id={DATALIST_ID}>
              {models.map((m) => (
                <option key={m} value={m} />
              ))}
            </datalist>

            <div className="tsl-modelpop-usage" title="按模型角色累计的调用与 token 用量">
              规划 {planner.calls} 次 / {fmtTokens(planner.tokens)} tok · 执行 {executor.calls} 次 /{" "}
              {fmtTokens(executor.tokens)} tok
            </div>

            {err && <div className="tsl-modelpop-err">{err}</div>}
            {!err && status && <div className="tsl-modelpop-ok">{status}</div>}
          </div>

          <div className="tsl-modelpop-foot">
            <div className="tsl-modelpop-foot-left">
              <button className="tsl-btn" onClick={() => void pullModels()} disabled={busyAny || !project}>
                {busy === "models" ? "拉取中…" : "拉取模型列表"}
              </button>
              <button className="tsl-btn ghost" onClick={() => void runConnTest()} disabled={busyAny}>
                测试连接
              </button>
              <span className="tsl-modelpop-note">
                {models.length > 0 ? `${models.length} 个可选` : "未拉取时可手填"}
              </span>
            </div>
            <div className="tsl-modelpop-foot-right">
              <button className="tsl-btn" onClick={() => void saveOnly()} disabled={!canSave}>
                {busy === "save" ? "保存中…" : "保存配置"}
              </button>
              <button className="tsl-btn primary" onClick={() => void saveAndApply()} disabled={!canSave || !project}>
                保存并应用
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
