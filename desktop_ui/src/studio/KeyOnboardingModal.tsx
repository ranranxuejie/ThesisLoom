import { useEffect, useRef, useState } from "react";
import type { StudioModel } from "./contract";

const DEEPSEEK_BASE_URL = "https://api.deepseek.com";
const OPENAI_COMPAT_DEFAULT_BASE_URL = "https://agi.tongji.edu.cn/v1";
const BLOCKED_ENDPOINT_PATTERN = /acai|onrender/i;

type ProviderId = "deepseek" | "openai_compat";

function normalizeProvider(raw: string): ProviderId {
  return (raw || "").trim().toLowerCase() === "deepseek" ? "deepseek" : "openai_compat";
}

export function KeyOnboardingModal({
  model,
  onSaved,
  onSkip,
}: {
  model: StudioModel;
  onSaved: () => void;
  onSkip: () => void;
}) {
  const initialProvider = normalizeProvider(model.runtime.model_provider);
  const [provider, setProvider] = useState<ProviderId>(initialProvider);
  const [baseUrl, setBaseUrl] = useState(
    initialProvider === "deepseek"
      ? DEEPSEEK_BASE_URL
      : model.runtime.base_url.trim() || OPENAI_COMPAT_DEFAULT_BASE_URL,
  );
  const [apiKey, setApiKey] = useState("");
  const [modelName, setModelName] = useState(model.runtime.model || "DeepSeek-V4.1-Flash");
  const [showKey, setShowKey] = useState(false);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const keyRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    const timer = window.setTimeout(() => keyRef.current?.focus(), 40);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        onSkip();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("keydown", onKey);
    };
  }, [onSkip]);

  const chooseProvider = (next: ProviderId) => {
    setError("");
    setProvider(next);
    if (next === "deepseek") {
      setBaseUrl(DEEPSEEK_BASE_URL);
    } else if (!baseUrl.trim() || baseUrl.trim() === DEEPSEEK_BASE_URL) {
      setBaseUrl(OPENAI_COMPAT_DEFAULT_BASE_URL);
    }
  };

  const save = async () => {
    if (saving) return;
    const key = apiKey.trim();
    const name = modelName.trim();
    const effectiveBase = provider === "deepseek" ? DEEPSEEK_BASE_URL : baseUrl.trim().replace(/\/+$/, "");
    if (!key) {
      setError("请先填写 API Key");
      keyRef.current?.focus();
      return;
    }
    if (!effectiveBase) {
      setError("请填写 Base URL");
      return;
    }
    if (provider !== "deepseek" && BLOCKED_ENDPOINT_PATTERN.test(effectiveBase)) {
      setError("请填写真实的 OpenAI 兼容端点");
      return;
    }
    if (!name) {
      setError("请填写要使用的模型名称");
      return;
    }
    setSaving(true);
    setError("");
    try {
      model.onUpdateRuntime?.({
        model_provider: provider === "deepseek" ? "deepseek" : "base_url",
        base_url: effectiveBase,
        model_api_key: key,
        model: name,
        worker_model: name,
        reviewer_model: "",
        fast_model: "",
      });
      model.actions.toast("模型配置已保存，可以开始使用");
      onSaved();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div
      className="studio-modal-backdrop tsl-keyonboarding-backdrop"
      role="presentation"
      onClick={(e) => {
        if (e.target === e.currentTarget) onSkip();
      }}
    >
      <div
        className="studio-modal tsl-keyonboarding-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="tsl-keyonboarding-title"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="tsl-keyonboarding-head">
          <div>
            <span className="tsl-chip mono">首次设置</span>
            <h2 id="tsl-keyonboarding-title">先配置模型 API Key</h2>
            <p>填写你的模型密钥后，就可以开始写作、翻译和审稿。</p>
          </div>
          <button type="button" className="tsl-btn ghost icon" onClick={onSkip} title="稍后配置" aria-label="关闭并稍后配置">
            ✕
          </button>
        </div>

        <div className="tsl-keyonboarding-body">
          <div className="tsl-modelpop-row">
            <span className="tsl-modelpop-label">接入方式</span>
            <div className="tsl-modelpop-seg" role="radiogroup" aria-label="模型接入方式">
              <button
                type="button"
                role="radio"
                aria-checked={provider === "deepseek"}
                className={`tsl-modelpop-seg-btn${provider === "deepseek" ? " active" : ""}`}
                onClick={() => chooseProvider("deepseek")}
              >
                DeepSeek 官方
              </button>
              <button
                type="button"
                role="radio"
                aria-checked={provider === "openai_compat"}
                className={`tsl-modelpop-seg-btn${provider === "openai_compat" ? " active" : ""}`}
                onClick={() => chooseProvider("openai_compat")}
              >
                OpenAI 兼容
              </button>
            </div>
          </div>

          <div className="tsl-modelpop-row">
            <label className="tsl-modelpop-label" htmlFor="tsl-keyonboarding-key">
              API Key
            </label>
            <div className="tsl-keyonboarding-keyrow">
              <input
                ref={keyRef}
                id="tsl-keyonboarding-key"
                className="tsl-input"
                type={showKey ? "text" : "password"}
                autoComplete="off"
                placeholder="粘贴你的 API Key"
                value={apiKey}
                onChange={(e) => {
                  setApiKey(e.target.value);
                  if (error) setError("");
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter") void save();
                }}
              />
              <button
                type="button"
                className="tsl-btn ghost"
                onClick={() => setShowKey((v) => !v)}
                aria-label={showKey ? "隐藏 API Key" : "显示 API Key"}
              >
                {showKey ? "隐藏" : "显示"}
              </button>
            </div>
            <span className="tsl-modelpop-note">
              API Key 仅保存在当前浏览器，不会写入服务器配置。
              {provider === "deepseek" && (
                <>
                  {" "}
                  <a href="https://platform.deepseek.com/api_keys" target="_blank" rel="noreferrer">
                    获取 DeepSeek API Key ↗
                  </a>
                </>
              )}
            </span>
          </div>

          <div className="tsl-modelpop-row">
            <label className="tsl-modelpop-label" htmlFor="tsl-keyonboarding-baseurl">
              Base URL
            </label>
            <input
              id="tsl-keyonboarding-baseurl"
              className={`tsl-input${provider === "deepseek" ? " tsl-modelpop-readonly" : ""}`}
              value={provider === "deepseek" ? DEEPSEEK_BASE_URL : baseUrl}
              readOnly={provider === "deepseek"}
              placeholder="https://api.openai.com/v1"
              onChange={(e) => {
                setBaseUrl(e.target.value);
                if (error) setError("");
              }}
            />
          </div>

          <div className="tsl-modelpop-row">
            <label className="tsl-modelpop-label" htmlFor="tsl-keyonboarding-model">
              模型名称
            </label>
            <input
              id="tsl-keyonboarding-model"
              className="tsl-input"
              value={modelName}
              placeholder="例如 DeepSeek-V4.1-Flash / gpt-4o-mini"
              onChange={(e) => {
                setModelName(e.target.value);
                if (error) setError("");
              }}
            />
          </div>

          {error && (
            <div className="tsl-keyonboarding-error" role="alert">
              {error}
            </div>
          )}
        </div>

        <div className="tsl-keyonboarding-foot">
          <button type="button" className="tsl-btn ghost" onClick={onSkip} disabled={saving}>
            稍后配置
          </button>
          <button type="button" className="tsl-btn primary" onClick={() => void save()} disabled={saving}>
            {saving ? "保存中…" : "保存并开始使用"}
          </button>
        </div>
      </div>
    </div>
  );
}
