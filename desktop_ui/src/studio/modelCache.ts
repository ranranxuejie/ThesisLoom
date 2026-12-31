// 共享的本地模型缓存与配置档读取工具，供 ModelPicker 与 ComposerModelMenu 复用。
import type { ModelProfile } from "./api";
import { loadMeetingPool } from "./meetingPool";
import type { RuntimeModelSettings } from "./types";

const LOCAL_PROFILES_STORAGE = "thesisloom:local-profiles";
const LOCAL_KEYS_STORAGE = "thesisloom:profile-keys";
const REMOTE_MODELS_CACHE_KEY = "thesisloom:remote-models-cache";
const DEEPSEEK_BASE_URL = "https://api.deepseek.com";

export interface ModelChoice {
  model: string;
  provider: "deepseek" | "base_url";
  base_url: string;
  profileId?: string;
  profileName: string;
  worker_model?: string;
  reviewer_model?: string;
  fast_model?: string;
}

export interface ModelGroup {
  key: string;
  label: string;
  base_url: string;
  provider: "deepseek" | "base_url";
  profileId?: string;
  items: ModelChoice[];
}

export function trimEndpointUrl(u: string): string {
  return (u || "").trim().replace(/\/+$/, "");
}

export function effectiveEndpoint(provider: string, baseUrl: string): string {
  if ((provider || "").trim().toLowerCase() === "deepseek") return DEEPSEEK_BASE_URL;
  return trimEndpointUrl(baseUrl);
}

export function loadStoredLocalProfiles(): { active_id: string; profiles: ModelProfile[] } {
  try {
    const raw = JSON.parse(localStorage.getItem(LOCAL_PROFILES_STORAGE) || "{}");
    return {
      active_id: typeof raw?.active_id === "string" ? raw.active_id : "",
      profiles: Array.isArray(raw?.profiles) ? (raw.profiles as ModelProfile[]) : [],
    };
  } catch {
    return { active_id: "", profiles: [] };
  }
}

export function lookupLocalApiKey(profileId: string | undefined, baseUrl: string): string {
  try {
    const raw = JSON.parse(localStorage.getItem(LOCAL_KEYS_STORAGE) || "{}") as Record<string, string>;
    if (profileId && raw[profileId]) return raw[profileId];
    const norm = trimEndpointUrl(baseUrl);
    if (norm && raw[norm]) return raw[norm];
  } catch {
    /* ignore */
  }
  return "";
}

export function loadCachedRemoteModels(baseUrl: string): string[] {
  const key = trimEndpointUrl(baseUrl).toLowerCase();
  if (!key) return [];
  try {
    const raw = JSON.parse(localStorage.getItem(REMOTE_MODELS_CACHE_KEY) || "{}") as Record<string, string[]>;
    const list = raw?.[key];
    return Array.isArray(list) ? list.map((s) => String(s).trim()).filter(Boolean) : [];
  } catch {
    return [];
  }
}

export function saveCachedRemoteModels(baseUrl: string, models: string[]): void {
  const key = trimEndpointUrl(baseUrl).toLowerCase();
  if (!key) return;
  const clean = Array.from(new Set(models.map((s) => String(s).trim()).filter(Boolean)));
  if (clean.length === 0) return;
  try {
    const raw = JSON.parse(localStorage.getItem(REMOTE_MODELS_CACHE_KEY) || "{}") as Record<string, string[]>;
    const next = raw && typeof raw === "object" ? { ...raw } : {};
    next[key] = clean;
    localStorage.setItem(REMOTE_MODELS_CACHE_KEY, JSON.stringify(next));
  } catch {
    /* ignore */
  }
}

function hostLabel(baseUrl: string, provider: string): string {
  if (provider === "deepseek") return "DeepSeek 官方";
  if (!baseUrl) return "当前模型配置";
  try {
    const host = new URL(baseUrl).hostname;
    if (host.includes("tongji")) return "同济 AGI";
    return host;
  } catch {
    return baseUrl;
  }
}

/** 按端点/配置档汇总所有可切换模型（当前端点优先，支持已保存配置 + 远端缓存 + 会议池）。 */
export function buildModelGroups(
  runtime: RuntimeModelSettings,
  profiles: ModelProfile[],
  liveModels: string[],
): ModelGroup[] {
  const groups = new Map<string, ModelGroup>();
  const seen = new Set<string>();

  const ensureGroup = (
    provider: "deepseek" | "base_url",
    baseUrl: string,
    label: string,
    profileId?: string,
  ): ModelGroup => {
    const ep = effectiveEndpoint(provider, baseUrl);
    const key = `${provider}::${ep.toLowerCase()}`;
    const existing = groups.get(key);
    if (existing) {
      if (!existing.profileId && profileId) existing.profileId = profileId;
      return existing;
    }
    const g: ModelGroup = {
      key,
      label: label || hostLabel(ep, provider),
      base_url: ep,
      provider,
      profileId,
      items: [],
    };
    groups.set(key, g);
    return g;
  };

  const addItem = (g: ModelGroup, model: string, extra?: Partial<ModelChoice>) => {
    const m = (model || "").trim();
    if (!m) return;
    const dedupe = `${g.key}::${m}`;
    if (seen.has(dedupe)) return;
    seen.add(dedupe);
    g.items.push({
      model: m,
      provider: g.provider,
      base_url: g.base_url,
      profileId: extra?.profileId ?? g.profileId,
      profileName: extra?.profileName ?? g.label,
      worker_model: extra?.worker_model,
      reviewer_model: extra?.reviewer_model,
      fast_model: extra?.fast_model,
    });
  };

  // 1. 当前生效端点排最前
  const curProv: "deepseek" | "base_url" =
    (runtime.model_provider || "").toLowerCase() === "deepseek" ? "deepseek" : "base_url";
  const curEp = effectiveEndpoint(curProv, runtime.base_url);
  const matchedProfile = profiles.find(
    (p) => effectiveEndpoint(p.provider, p.base_url).toLowerCase() === curEp.toLowerCase(),
  );
  const curGroup = ensureGroup(
    curProv,
    curEp,
    matchedProfile?.name || hostLabel(curEp, curProv),
    matchedProfile?.id,
  );
  // 保持端点内模型顺序稳定：先按配置档/远端缓存顺序铺开，再补充当前 runtime 中可能手填的自定义模型
  if (matchedProfile) {
    for (const m of [
      matchedProfile.lead_model,
      matchedProfile.worker_model,
      matchedProfile.reviewer_model,
      matchedProfile.fast_model,
    ]) {
      if (m) addItem(curGroup, m);
    }
  }
  for (const m of [...liveModels, ...loadCachedRemoteModels(curEp)]) addItem(curGroup, m);
  for (const m of [runtime.model, runtime.worker_model, runtime.reviewer_model, runtime.fast_model]) {
    if (m) addItem(curGroup, m);
  }

  // 2. 已保存的其他配置档
  for (const p of profiles) {
    const prov: "deepseek" | "base_url" = p.provider === "deepseek" ? "deepseek" : "base_url";
    const ep = effectiveEndpoint(prov, p.base_url);
    const g = ensureGroup(prov, ep, p.name || hostLabel(ep, prov), p.id);
    const meta = {
      profileId: p.id,
      profileName: p.name || g.label,
      worker_model: p.worker_model,
      reviewer_model: p.reviewer_model,
      fast_model: p.fast_model,
    };
    for (const m of [p.lead_model, p.worker_model, p.reviewer_model, p.fast_model]) {
      if (m) addItem(g, m, meta);
    }
    for (const m of loadCachedRemoteModels(ep)) addItem(g, m, meta);
  }

  // 3. 会议池里的其他模型
  for (const entry of loadMeetingPool()) {
    const prov: "deepseek" | "base_url" = entry.provider === "deepseek" ? "deepseek" : "base_url";
    const g = ensureGroup(prov, entry.base_url, entry.profileName || hostLabel(entry.base_url, prov), entry.profileId);
    addItem(g, entry.model, { profileId: entry.profileId, profileName: entry.profileName || g.label });
  }

  return Array.from(groups.values()).filter((g) => g.items.length > 0);
}
