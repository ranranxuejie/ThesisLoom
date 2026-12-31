// 设置完整页面：模型接入 / 上下文预算 / 运行超参数 / 外观 / 记忆 / 诊断。
import { useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import type { StudioModel } from "./contract";
import { ModelPicker } from "./ModelPicker";
import type { AppSettings, ThinkingDepth } from "./types";

const THINKING_OPTIONS: Array<{ value: ThinkingDepth; label: string; desc: string }> = [
  { value: "off", label: "关闭", desc: "最快响应，不做额外深度推理" },
  { value: "low", label: "低", desc: "轻量思考，适合快速润色与常规问答" },
  { value: "medium", label: "中", desc: "均衡深度与速度（推荐默认）" },
  { value: "high", label: "高", desc: "深度推理，适合架构规划、推导与审稿" },
  { value: "max", label: "Max", desc: "最大推理预算，适合复杂创新点与全局大改" },
];

const CONTEXT_PRESETS = [256_000, 512_000, 1_000_000, 2_000_000, 4_000_000];
const OUTPUT_PRESETS = [16_384, 32_768, 65_536, 131_072, 262_144];

const DEFAULTS: AppSettings = {
  context_window_tokens: 1_000_000,
  max_output_tokens: 65_536,
  compaction_ratio: 0.78,
  retain_turns: 12,
  attachment_tokens: 120_000,
  standards_tokens: 32_000,
  max_agent_steps: 64,
  max_tool_retries: 3,
  max_llm_retries: 3,
  max_wall_time_sec: 3600,
  max_run_cost_usd: 50,
  max_run_tokens: 4_000_000,
  concurrency: 4,
  temperature: 0.3,
  thinking_depth: "medium",
  request_timeout: 300,
  font_scale: 1.05,
  theme: "mono-dark",
  auto_remember: true,
  memory_inject_limit: 24,
  episodic_inject_top_n: 6,
  tool_timeout_seconds: 180,
};

function fmtNum(n: number): string {
  if (n >= 1_000_000) return `${n / 1_000_000}M`;
  if (n >= 1024 && n % 1024 === 0) return `${n / 1024}K`;
  if (n >= 1000) return `${Math.round(n / 1000)}K`;
  return String(n);
}

/** 人话提示：1000000 → 「100 万」。 */
function fmtWan(n: number): string {
  if (!n) return "0";
  if (n >= 10000) return `${(n / 10000).toFixed(n % 10000 === 0 ? 0 : 1)} 万`;
  return n.toLocaleString("en-US");
}

/** 把输入值夹到 [min, max]；空值/NaN 回落到 fallback。 */
function clamp(value: number, min: number, max: number, fallback: number): number {
  if (!Number.isFinite(value)) return fallback;
  return Math.min(max, Math.max(min, value));
}

function Field({
  label,
  hint,
  extra,
  children,
}: {
  label: string;
  hint?: string;
  extra?: ReactNode;
  children: ReactNode;
}) {
  return (
    <label className="tsl-field">
      <span className="tsl-field-label">
        {label}
        {extra}
      </span>
      {children}
      {hint && <span className="tsl-field-hint">{hint}</span>}
    </label>
  );
}

function NumberInput({
  value,
  onChange,
  min,
  max,
  step = 1,
}: {
  value: number;
  onChange: (v: number) => void;
  min?: number;
  max?: number;
  step?: number;
}) {
  return (
    <input
      className="tsl-input tsl-num"
      type="number"
      value={Number.isFinite(value) ? value : 0}
      min={min}
      max={max}
      step={step}
      onChange={(e) => {
        const v = Number(e.target.value);
        onChange(Number.isFinite(v) ? v : 0);
      }}
      onBlur={() => {
        // 失焦时把越界值收回到合法区间，避免把 0 / 99999 直接存进后端
        if (min === undefined && max === undefined) return;
        const lo = min ?? -Infinity;
        const hi = max ?? Infinity;
        const next = clamp(value, lo, hi, lo === -Infinity ? 0 : lo);
        if (next !== value) onChange(next);
      }}
    />
  );
}

export function SettingsView({ model }: { model: StudioModel }) {
  const { state, actions, runtime, settings, theme, onToggleTheme } = model;
  const [draft, setDraft] = useState<AppSettings>(settings);
  const [savedAt, setSavedAt] = useState("");

  useEffect(() => {
    setDraft(settings);
  }, [settings]);

  // 离开设置页时若未保存字号预览，自动恢复已落盘的 font_scale
  useEffect(() => {
    return () => {
      document.documentElement.style.setProperty("--tsl-zoom", String(settings.font_scale || 1.05));
    };
  }, [settings.font_scale]);

  const dirty = useMemo(() => {
    const strip = (s: AppSettings) => JSON.stringify({ ...s, updated_at: "" });
    return strip(draft) !== strip(settings);
  }, [draft, settings]);

  const set = <K extends keyof AppSettings>(key: K, value: AppSettings[K]) =>
    setDraft((prev) => ({ ...prev, [key]: value }));

  const applyScale = (v: number) => {
    set("font_scale", v);
    document.documentElement.style.setProperty("--tsl-zoom", String(v));
  };

  const save = async () => {
    await actions.saveSettings(draft);
    setSavedAt(new Date().toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit", hour12: false }));
  };

  const reset = () => {
    setDraft({ ...DEFAULTS, theme: draft.theme });
    document.documentElement.style.setProperty("--tsl-zoom", String(DEFAULTS.font_scale));
  };

  const reload = async () => {
    await actions.refresh();
    setDraft(settings);
    document.documentElement.style.setProperty("--tsl-zoom", String(settings.font_scale));
    actions.toast("已重新读取设置");
  };

  const windowTokens = draft.context_window_tokens || 0;

  return (
    <div className="tsl-page tsl-settings">
      <header className="tsl-page-head">
        <div>
          <h1 className="tsl-page-title">设置</h1>
          <p className="tsl-page-sub">
            模型接入、上下文预算、运行超参数与外观都在这里。保存后立即生效，不需要重启。
          </p>
        </div>
        <div className="tsl-page-actions">
          <button className="tsl-btn ghost" onClick={() => void reload()}>
            重新读取
          </button>
          <button className="tsl-btn" onClick={reset}>
            恢复默认
          </button>
          <button className="tsl-btn primary" disabled={!dirty} onClick={() => void save()}>
            {dirty ? "保存并生效" : savedAt ? `已保存 ${savedAt}` : "已保存"}
          </button>
        </div>
      </header>

      <div
        className="tsl-settings-columns"
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fit, minmax(380px, 1fr))",
          gap: 16,
          alignItems: "start",
        }}
      >
        <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
        <section className="tsl-settings-card">
          <h2>模型与接入</h2>
          <p className="tsl-muted">
            规划模型负责拆解与决策，执行模型负责写作与改写。
          </p>
          <ModelPicker
            inline
            project={state.project}
            runtime={runtime}
            usage={state.ws?.model_usage}
            publicMode={model.publicMode}
            onUpdateRuntime={model.onUpdateRuntime}
            onSaved={() => void actions.refresh()}
            onClose={() => undefined}
            onToast={actions.toast}
          />
        </section>

        <section className="tsl-settings-card">
          <h2>诊断</h2>
          <div className="tsl-kv">
            <span>项目</span>
            <strong>{state.project || "未选择"}</strong>
            <span>连接状态</span>
            <strong>{state.ws ? "SSE 已连接" : "未连接"}</strong>
            <span>本轮 trace</span>
            <strong>{state.ws?.trace_id || state.ws?.blackboard.trace_id || "—"}</strong>
            <span>上下文占用</span>
            <strong>
              {state.context.estimated_tokens.toLocaleString("en-US")} /{" "}
              {state.context.budget_tokens.toLocaleString("en-US")} tokens
            </strong>
            <span>设置文件</span>
            <strong>工作区根目录 / settings.json</strong>
          </div>
        </section>
        </div>

        <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
        <section className="tsl-settings-card">
          <h2>外观与字号</h2>
          <Field label={`界面字号 ${draft.font_scale.toFixed(2)}×`}>
            <div className="tsl-settings-row">
              <input
                type="range"
                min={85}
                max={160}
                value={Math.round(draft.font_scale * 100)}
                onChange={(e) => applyScale(Number(e.target.value) / 100)}
              />
              <div className="tsl-presets">
                {[0.9, 1.0, 1.15, 1.3, 1.5].map((v) => (
                  <button
                    key={v}
                    className={`tsl-chip ${Math.abs(draft.font_scale - v) < 0.01 ? "ok" : ""}`}
                    onClick={() => applyScale(v)}
                  >
                    {v.toFixed(2)}×
                  </button>
                ))}
              </div>
            </div>
          </Field>
          <div className="tsl-settings-2col">
            <Field label="主题">
              <div className="tsl-settings-row">
                <button
                  className={`tsl-btn ${(model.themePref ?? theme) === "system" ? "primary" : ""}`}
                  onClick={() => model.onSetThemePref?.("system")}
                >
                  跟随系统
                </button>
                <button
                  className={`tsl-btn ${(model.themePref ?? theme) === "mono-light" ? "primary" : ""}`}
                  onClick={() => (model.onSetThemePref ? model.onSetThemePref("mono-light") : theme !== "mono-light" && onToggleTheme())}
                >
                  浅色
                </button>
                <button
                  className={`tsl-btn ${(model.themePref ?? theme) === "mono-dark" ? "primary" : ""}`}
                  onClick={() => (model.onSetThemePref ? model.onSetThemePref("mono-dark") : theme !== "mono-dark" && onToggleTheme())}
                >
                  深色
                </button>
              </div>
            </Field>
            <Field label="字号预览">
              <div className="tsl-settings-preview">
                论文正文示例：本文提出 SemiGNN，在标签稀缺场景下把故障诊断准确率从 88.4% 提升到 92.18%。
              </div>
            </Field>
          </div>
        </section>

        <section className="tsl-settings-card">
          <h2>推理与思考深度</h2>
          <p className="tsl-muted">
            控制模型在规划、写作、圆桌会议与审稿时的思考深度（支持在对话输入框右下角随时快速切换）。不支持推理参数的端点将自动兼容降级。
          </p>
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap", marginTop: 8 }}>
            {THINKING_OPTIONS.map((opt) => {
              const curDepth: ThinkingDepth = draft.thinking_depth || runtime.thinking_depth || "medium";
              const active = curDepth === opt.value;
              return (
                <button
                  key={opt.value}
                  type="button"
                  className={`tsl-btn ${active ? "primary" : ""}`}
                  title={opt.desc}
                  onClick={() => {
                    set("thinking_depth", opt.value);
                    model.onUpdateRuntime?.({ thinking_depth: opt.value });
                  }}
                >
                  {opt.label}
                </button>
              );
            })}
          </div>
          <div className="tsl-muted" style={{ fontSize: 12, marginTop: 6 }}>
            {THINKING_OPTIONS.find((o) => o.value === (draft.thinking_depth || runtime.thinking_depth || "medium"))?.desc}
          </div>
        </section>

        <section className="tsl-settings-card">
          <h2>上下文预算</h2>
          <p className="tsl-muted">
            默认 1M tokens。长文写作时把预算调大，压缩会更少触发；预算越小越省钱，但更容易丢上下文。
          </p>
          <Field
            label="上下文窗口"
            hint={`当前：${windowTokens.toLocaleString("en-US")} tokens（约 ${fmtWan(windowTokens)}），占用超过 ${Math.round(
              draft.compaction_ratio * 100,
            )}% 时触发压缩`}
          >
            <div className="tsl-settings-row">
              <NumberInput
                value={draft.context_window_tokens}
                min={8192}
                step={8192}
                onChange={(v) => set("context_window_tokens", v)}
              />
              <div className="tsl-presets">
                {CONTEXT_PRESETS.map((p) => (
                  <button
                    key={p}
                    className={`tsl-chip ${windowTokens === p ? "ok" : ""}`}
                    onClick={() => set("context_window_tokens", p)}
                  >
                    {fmtNum(p)}
                  </button>
                ))}
              </div>
            </div>
          </Field>
          <div className="tsl-settings-2col">
            <Field label="单次输出上限" hint="单次模型回复的最大 tokens（最高支持 1M）">
              <div className="tsl-settings-row">
                <NumberInput value={draft.max_output_tokens} min={512} max={1000000} step={4096} onChange={(v) => set("max_output_tokens", v)} />
                <div className="tsl-presets">
                  {OUTPUT_PRESETS.map((p) => (
                    <button
                      key={p}
                      className={`tsl-chip ${draft.max_output_tokens === p ? "ok" : ""}`}
                      onClick={() => set("max_output_tokens", p)}
                    >
                      {fmtNum(p)}
                    </button>
                  ))}
                </div>
              </div>
            </Field>
            <Field label="压缩水位" hint="占用超过该比例时开始压缩">
              <div className="tsl-settings-row">
                <input
                  type="range"
                  min={30}
                  max={95}
                  value={Math.round(draft.compaction_ratio * 100)}
                  onChange={(e) => set("compaction_ratio", Number(e.target.value) / 100)}
                />
                <span className="tsl-mono">{Math.round(draft.compaction_ratio * 100)}%</span>
              </div>
            </Field>
            <Field label="压缩后保留消息数" hint="压缩上下文后保留最近多少条完整对话消息">
              <NumberInput value={draft.retain_turns} min={2} max={40} onChange={(v) => set("retain_turns", v)} />
            </Field>
            <Field label="附件注入预算" hint="每轮注入附件摘录的 tokens">
              <NumberInput value={draft.attachment_tokens} min={500} step={500} onChange={(v) => set("attachment_tokens", v)} />
            </Field>
            <Field label="规范注入预算" hint="每轮注入写作规范的 tokens">
              <NumberInput value={draft.standards_tokens} min={500} step={500} onChange={(v) => set("standards_tokens", v)} />
            </Field>
          </div>
        </section>

        <details className="tsl-settings-card tsl-settings-advanced">
          <summary style={{ cursor: "pointer", fontWeight: 600, fontSize: 14 }}>
            高级运行参数（重试、超时、预算与并发）
          </summary>
          <p className="tsl-muted" style={{ marginTop: 8 }}>
            默认参数已针对长文写作与推理模型优化；仅在调试限流、超时或并行度时调整。
          </p>
          <div className="tsl-settings-2col" style={{ marginTop: 10 }}>
            <Field label="模型最大重试" hint="模型调用失败（超时 / 限流 / 5xx）后最多重试几次；0 表示不重试">
              <NumberInput value={draft.max_llm_retries} min={0} max={5} onChange={(v) => set("max_llm_retries", v)} />
            </Field>
            <Field label="工具最大重试" hint="单个工具失败后最多重试几次；0 表示失败即放弃并回报给规划模型">
              <NumberInput value={draft.max_tool_retries} min={0} max={5} onChange={(v) => set("max_tool_retries", v)} />
            </Field>
            <Field label="模型调用超时（秒）" hint="单次模型请求的最长等待时间；长文补全建议 ≥ 300 秒">
              <NumberInput value={draft.request_timeout} min={10} max={1800} step={30} onChange={(v) => set("request_timeout", v)} />
            </Field>
            <Field
              label="工具执行超时（秒）"
              hint="单个工具（代码扫描 / 文献检索 / 导出）的最长执行时间"
            >
              <NumberInput value={draft.tool_timeout_seconds || 180} min={10} max={1800} step={30} onChange={(v) => set("tool_timeout_seconds", v)} />
            </Field>
            <Field label="单轮最大步数" hint="单轮里 agent 最多执行多少步工具循环（长文规划建议 ≥ 64）">
              <NumberInput value={draft.max_agent_steps} min={1} max={200} onChange={(v) => set("max_agent_steps", v)} />
            </Field>
            <Field label="单轮墙钟上限（秒）" hint="一轮对话的总耗时上限（最高 8 小时）">
              <NumberInput value={draft.max_wall_time_sec} min={30} max={28800} step={60} onChange={(v) => set("max_wall_time_sec", v)} />
            </Field>
            <Field label="单轮 token 上限" hint="一轮对话累计消耗的 tokens 上限（含工具结果）">
              <NumberInput value={draft.max_run_tokens} min={10000} step={10000} onChange={(v) => set("max_run_tokens", v)} />
            </Field>
            <Field label="单轮成本上限（USD）" hint="按 provider 定价估算，超预算立即熔断">
              <NumberInput value={draft.max_run_cost_usd} min={0} step={0.5} onChange={(v) => set("max_run_cost_usd", v)} />
            </Field>
            <Field label="并行写作并发" hint="同时推进的子智能体数量（1–16）">
              <NumberInput value={draft.concurrency} min={1} max={16} onChange={(v) => set("concurrency", v)} />
            </Field>
            <Field label="采样温度" hint="0 最稳定、1 最发散；-1 表示交给模型默认值">
              <NumberInput value={draft.temperature} min={-1} max={2} step={0.1} onChange={(v) => set("temperature", v)} />
            </Field>
          </div>
        </details>

        <section className="tsl-settings-card">
          <h2>记忆</h2>
          <p className="tsl-muted">控制「记住…」的自动沉淀与每轮注入量；规范库在「写作规范」页管理。</p>
          <div className="tsl-settings-2col">
            <Field label="自动记住用户要求">
              <label className="tsl-switch tsl-switch-inline">
                <input
                  type="checkbox"
                  checked={draft.auto_remember}
                  onChange={(e) => set("auto_remember", e.target.checked)}
                />
                <span />
                <em className="tsl-muted">{draft.auto_remember ? "已开启" : "已关闭"}</em>
              </label>
            </Field>
            <Field label="每轮注入记忆条数">
              <NumberInput value={draft.memory_inject_limit} min={1} max={40} onChange={(v) => set("memory_inject_limit", v)} />
            </Field>
            <Field label="情景记忆召回条数">
              <NumberInput value={draft.episodic_inject_top_n} min={0} max={10} onChange={(v) => set("episodic_inject_top_n", v)} />
            </Field>
          </div>
        </section>
        </div>
      </div>

      {dirty && (
        <div className="tsl-settings-savebar">
          <span>有未保存的修改</span>
          <button
            className="tsl-btn"
            onClick={() => {
              setDraft(settings);
              document.documentElement.style.setProperty("--tsl-zoom", String(settings.font_scale || 1.05));
            }}
          >
            放弃
          </button>
          <button className="tsl-btn primary" onClick={() => void save()}>
            保存并生效
          </button>
        </div>
      )}
    </div>
  );
}
