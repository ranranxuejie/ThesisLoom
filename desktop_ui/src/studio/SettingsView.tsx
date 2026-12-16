// 设置完整页面：模型接入 / 上下文预算 / 运行超参数 / 外观 / 记忆 / 诊断。
import { useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import type { StudioModel } from "./contract";
import { ModelPicker } from "./ModelPicker";
import type { AppSettings } from "./types";

const CONTEXT_PRESETS = [128_000, 256_000, 512_000, 1_000_000, 2_000_000];

/** v3.3：工具执行超时后端 appcfg.Settings 还没有该字段，先落本地。 */
const TOOL_TIMEOUT_KEY = "thesisloom:tool-timeout-seconds";
const DEFAULT_TOOL_TIMEOUT = 90;

const DEFAULTS: AppSettings = {
  context_window_tokens: 1_000_000,
  max_output_tokens: 8192,
  compaction_ratio: 0.75,
  retain_turns: 6,
  attachment_tokens: 6000,
  standards_tokens: 6000,
  max_agent_steps: 16,
  max_tool_retries: 2,
  max_llm_retries: 2,
  max_wall_time_sec: 900,
  max_run_cost_usd: 5,
  max_run_tokens: 400000,
  concurrency: 3,
  temperature: 0.3,
  request_timeout: 110,
  font_scale: 1.15,
  theme: "mono-light",
  auto_remember: true,
  memory_inject_limit: 12,
  episodic_inject_top_n: 3,
  tool_timeout_seconds: DEFAULT_TOOL_TIMEOUT,
};

function fmtNum(n: number): string {
  if (n >= 1_000_000) return `${n / 1_000_000}M`;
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

/** 工具超时暂存本地：后端接入后自动随设置一起提交。 */
function loadToolTimeout(): number {
  try {
    const raw = Number(localStorage.getItem(TOOL_TIMEOUT_KEY));
    if (Number.isFinite(raw) && raw >= 10 && raw <= 600) return raw;
  } catch {
    /* localStorage 不可用时用默认值 */
  }
  return DEFAULT_TOOL_TIMEOUT;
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

/** 后端尚未持久化的字段标记。 */
function PendingBadge({ text }: { text: string }) {
  return (
    <span className="tsl-chip warn tsl-field-badge" title={text}>
      后端待接入
    </span>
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
  const [toolTimeout, setToolTimeout] = useState<number>(loadToolTimeout);

  // 后端设置变化（别的窗口/首次加载）时同步一次；工具超时是本地值，始终并回去
  useEffect(() => {
    setDraft({ ...settings, tool_timeout_seconds: toolTimeout });
  }, [settings, toolTimeout]);

  // 工具超时不计入 dirty：它存在 localStorage，改完即生效
  const dirty = useMemo(() => {
    const strip = (s: AppSettings) =>
      JSON.stringify({ ...s, tool_timeout_seconds: 0, updated_at: "" });
    return strip(draft) !== strip(settings);
  }, [draft, settings]);

  const set = <K extends keyof AppSettings>(key: K, value: AppSettings[K]) =>
    setDraft((prev) => ({ ...prev, [key]: value }));

  const applyToolTimeout = (v: number) => {
    const next = clamp(v, 10, 600, DEFAULT_TOOL_TIMEOUT);
    setToolTimeout(next);
    try {
      localStorage.setItem(TOOL_TIMEOUT_KEY, String(next));
    } catch {
      /* 忽略配额错误 */
    }
    setDraft((prev) => ({ ...prev, tool_timeout_seconds: next }));
  };

  const applyScale = (v: number) => {
    set("font_scale", v);
    document.documentElement.style.setProperty("--tsl-zoom", String(v));
  };

  const save = async () => {
    // tool_timeout_seconds 后端暂未持久化，但仍随设置提交，后端接入后自动生效
    await actions.saveSettings({ ...draft, tool_timeout_seconds: toolTimeout });
    setSavedAt(new Date().toLocaleTimeString("zh-CN", { hour: "2-digit", minute: "2-digit", hour12: false }));
  };

  const reset = () => {
    setDraft({ ...DEFAULTS, theme: draft.theme });
    document.documentElement.style.setProperty("--tsl-zoom", String(DEFAULTS.font_scale));
    setToolTimeout(DEFAULT_TOOL_TIMEOUT);
    try {
      localStorage.removeItem(TOOL_TIMEOUT_KEY);
    } catch {
      /* 忽略 */
    }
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

      <div className="tsl-settings-grid">
        <section className="tsl-settings-card">
          <h2>模型与接入</h2>
          <p className="tsl-muted">
            规划模型负责拆解与决策，执行模型负责写作与改写；接入信息按项目保存，可保存多套配置。
          </p>
          <div className="tsl-settings-inline">
            <ModelPicker
              project={state.project}
              runtime={runtime}
              usage={state.ws?.model_usage}
              onSaved={() => void actions.refresh()}
              onClose={() => undefined}
              onToast={actions.toast}
            />
            <span className="tsl-muted">点左侧芯片打开模型分工面板（规划 / 执行 / 快模型 + 多套 API 配置）</span>
          </div>
          <div className="tsl-kv">
            <span>当前规划模型</span>
            <strong>{runtime.model || "未配置"}</strong>
            <span>当前执行模型</span>
            <strong>{runtime.worker_model || "同规划模型"}</strong>
            <span>接入地址</span>
            <strong>{runtime.base_url || "未配置"}</strong>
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
            <Field label="单次输出上限" hint="单次模型回复的最大 tokens">
              <NumberInput value={draft.max_output_tokens} min={512} max={32768} step={512} onChange={(v) => set("max_output_tokens", v)} />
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
            <Field label="压缩后保留消息数" hint="压缩后保留最近多少条消息；按比例保留（retain_ratio）需后端新增字段，暂用条数表达">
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

        <section className="tsl-settings-card">
          <h2>可靠性与重试</h2>
          <p className="tsl-muted">
            这些是防止 agent 空转的硬边界。重试给太多会掩盖真实错误，给太少又容易被一次限流打断。
          </p>
          <div className="tsl-settings-2col">
            <Field label="模型最大重试" hint="模型调用失败（超时 / 限流 / 5xx）后最多重试几次；0 表示不重试">
              <NumberInput value={draft.max_llm_retries} min={0} max={5} onChange={(v) => set("max_llm_retries", v)} />
            </Field>
            <Field label="工具最大重试" hint="单个工具失败后最多重试几次；0 表示失败即放弃并回报给规划模型">
              <NumberInput value={draft.max_tool_retries} min={0} max={5} onChange={(v) => set("max_tool_retries", v)} />
            </Field>
            <Field label="模型调用超时（秒）" hint="单次模型请求的最长等待时间；长文补全建议 ≥ 120 秒">
              <NumberInput value={draft.request_timeout} min={10} max={600} step={10} onChange={(v) => set("request_timeout", v)} />
            </Field>
            <Field
              label="工具执行超时（秒）"
              extra={
                <PendingBadge text="后端 internal/appcfg.Settings 尚无 tool_timeout_seconds 字段：改动暂存本地，后端接入后随设置一起提交" />
              }
              hint="单个工具（检索 / 导出 / 写作子任务）的最长执行时间，超时按工具失败处理"
            >
              <NumberInput value={toolTimeout} min={10} max={600} step={10} onChange={applyToolTimeout} />
            </Field>
            <Field label="单轮最大步数" hint="单轮里 agent 最多执行多少步工具循环，超过即熔断（防止无限自问自答）">
              <NumberInput value={draft.max_agent_steps} min={1} max={60} onChange={(v) => set("max_agent_steps", v)} />
            </Field>
            <Field label="单轮墙钟上限（秒）" hint="一轮对话的总耗时上限；写长文时步数与墙钟都要给够">
              <NumberInput value={draft.max_wall_time_sec} min={30} max={7200} step={30} onChange={(v) => set("max_wall_time_sec", v)} />
            </Field>
          </div>
        </section>

        <section className="tsl-settings-card">
          <h2>预算与并发</h2>
          <p className="tsl-muted">
            单轮 token / 成本上限到了会自动停手并保留进展；并发决定同时能推进几个章节。
          </p>
          <div className="tsl-settings-2col">
            <Field label="单轮 token 上限" hint="一轮对话累计消耗的 tokens 上限（含工具结果）">
              <NumberInput value={draft.max_run_tokens} min={10000} step={10000} onChange={(v) => set("max_run_tokens", v)} />
            </Field>
            <Field label="单轮成本上限（USD）" hint="按 provider 定价估算，超预算立即熔断">
              <NumberInput value={draft.max_run_cost_usd} min={0} step={0.5} onChange={(v) => set("max_run_cost_usd", v)} />
            </Field>
            <Field label="并行写作并发" hint="同时推进的子智能体数量（1–8）；并发越高越快，但更容易撞写作作用域">
              <NumberInput value={draft.concurrency} min={1} max={8} onChange={(v) => set("concurrency", v)} />
            </Field>
            <Field label="采样温度" hint="0 最稳定、1 最发散；-1 表示不发送该参数，交给模型默认值">
              <NumberInput value={draft.temperature} min={-1} max={2} step={0.1} onChange={(v) => set("temperature", v)} />
            </Field>
          </div>
        </section>

        <section className="tsl-settings-card">
          <h2>外观</h2>
          <p className="tsl-muted">字号会整体缩放界面（含侧栏与画布），可随时拖动预览。</p>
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
                <button className={`tsl-btn ${theme === "mono-light" ? "primary" : ""}`} onClick={() => theme !== "mono-light" && onToggleTheme()}>
                  浅色
                </button>
                <button className={`tsl-btn ${theme === "mono-dark" ? "primary" : ""}`} onClick={() => theme !== "mono-dark" && onToggleTheme()}>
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

      {dirty && (
        <div className="tsl-settings-savebar">
          <span>有未保存的修改</span>
          <button className="tsl-btn" onClick={() => setDraft(settings)}>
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
