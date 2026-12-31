import type { MeetingParticipantPayload, ModelProfile } from "./api";
import type { RuntimeModelSettings } from "./types";

export interface MeetingModelEntry {
  id: string;
  label: string;
  profileId?: string;
  profileName: string;
  provider: string;
  base_url: string;
  model: string;
}

const POOL_KEY = "thesisloom:meeting-pool";
const LOCAL_KEYS_STORAGE = "thesisloom:profile-keys";
const LOCAL_PROFILES_STORAGE = "thesisloom:local-profiles";

function trimUrl(u: string): string {
  return (u || "").trim().replace(/\/+$/, "");
}

export function makePoolId(baseUrl: string, model: string): string {
  return `${trimUrl(baseUrl).toLowerCase()}::${model.trim()}`;
}

export function loadMeetingPool(): MeetingModelEntry[] {
  try {
    const raw = JSON.parse(localStorage.getItem(POOL_KEY) || "[]");
    if (!Array.isArray(raw)) return [];
    return raw.filter((x) => x && typeof x.model === "string" && x.model.trim() !== "");
  } catch {
    return [];
  }
}

export function saveMeetingPool(list: MeetingModelEntry[]): void {
  try {
    localStorage.setItem(POOL_KEY, JSON.stringify(list));
  } catch {
    /* ignore */
  }
}

export function toggleMeetingPoolEntry(entry: MeetingModelEntry): MeetingModelEntry[] {
  const cur = loadMeetingPool();
  const exists = cur.some((x) => x.id === entry.id);
  const next = exists ? cur.filter((x) => x.id !== entry.id) : [...cur, entry];
  saveMeetingPool(next);
  return next;
}

export function removeMeetingPoolEntry(id: string): MeetingModelEntry[] {
  const next = loadMeetingPool().filter((x) => x.id !== id);
  saveMeetingPool(next);
  return next;
}

/** 汇总所有可供开会勾选的候选模型（会议池 + 已保存本地配置 + 当前生效路由模型，按 id 去重）。 */
export function collectMeetingCandidates(runtime: RuntimeModelSettings): MeetingModelEntry[] {
  const map = new Map<string, MeetingModelEntry>();
  const add = (e: MeetingModelEntry) => {
    const m = e.model.trim();
    if (!m) return;
    const id = e.id || makePoolId(e.base_url, m);
    if (!map.has(id)) map.set(id, { ...e, id, model: m, label: e.label || m });
  };
  for (const item of loadMeetingPool()) add(item);
  try {
    const raw = JSON.parse(localStorage.getItem(LOCAL_PROFILES_STORAGE) || "{}");
    const profiles: ModelProfile[] = Array.isArray(raw?.profiles) ? raw.profiles : [];
    for (const p of profiles) {
      const bu = p.provider === "deepseek" ? "https://api.deepseek.com" : trimUrl(p.base_url || "");
      const prov = p.provider === "deepseek" ? "deepseek" : "base_url";
      for (const m of [p.lead_model, p.worker_model, p.reviewer_model, p.fast_model]) {
        if (!m?.trim()) continue;
        add({
          id: makePoolId(bu, m),
          label: `${m.trim()} (${p.name || prov})`,
          profileId: p.id,
          profileName: p.name || prov,
          provider: prov,
          base_url: bu,
          model: m.trim(),
        });
      }
    }
  } catch {
    /* ignore */
  }
  const rtUrl = trimUrl(runtime.base_url || (runtime.model_provider === "deepseek" ? "https://api.deepseek.com" : ""));
  for (const m of [runtime.model, runtime.worker_model, runtime.reviewer_model, runtime.fast_model]) {
    if (!m?.trim()) continue;
    add({
      id: makePoolId(rtUrl, m),
      label: m.trim(),
      profileName: "当前配置",
      provider: runtime.model_provider || "base_url",
      base_url: rtUrl,
      model: m.trim(),
    });
  }
  return Array.from(map.values());
}

export function resolveParticipantPayload(
  entry: MeetingModelEntry,
  runtime: RuntimeModelSettings,
): MeetingParticipantPayload {
  let apiKey = "";
  try {
    const keys = JSON.parse(localStorage.getItem(LOCAL_KEYS_STORAGE) || "{}") as Record<string, string>;
    if (entry.profileId && keys[entry.profileId]) apiKey = keys[entry.profileId];
    else if (entry.base_url && keys[trimUrl(entry.base_url)]) apiKey = keys[trimUrl(entry.base_url)];
  } catch {
    /* ignore */
  }
  if (!apiKey && trimUrl(runtime.base_url || "") === trimUrl(entry.base_url || "")) {
    apiKey = runtime.model_api_key || "";
  }
  return {
    id: entry.id,
    label: entry.label,
    provider: entry.provider || "base_url",
    base_url: entry.base_url,
    api_key: apiKey,
    model: entry.model,
  };
}

export function isMeetingIntent(text: string): boolean {
  const s = text.trim();
  if (!s) return false;
  if (/^\/meeting(\s|$)/i.test(s)) return true;
  return /(让|请|召集|组织).*(多个|多种|几个|不同)模型.*(开会|讨论|表决|投票|圆桌)|多模型(开会|讨论|投票|表决|圆桌)|模型们.*开(个)?会/.test(s);
}
