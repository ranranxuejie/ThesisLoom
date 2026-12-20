// 工具调用卡片：默认单行折叠，点击展开参数 / 输出 / 产物 / 错误。
// 交互参考 Codex Desktop / Antigravity 的工具时间线。
import { useEffect, useState } from "react";
import type { ToolCallRecord, ToolCallStatus } from "./types";

const STATUS: Record<ToolCallStatus, { glyph: string; chip: string; label: string }> = {
  running: { glyph: "", chip: "run", label: "运行中" },
  done: { glyph: "✓", chip: "ok", label: "已完成" },
  failed: { glyph: "✕", chip: "err", label: "失败" },
  retried: { glyph: "↻", chip: "warn", label: "重试后成功" },
  intercepted: { glyph: "⊘", chip: "warn", label: "已拦截" },
  cancelled: { glyph: "—", chip: "", label: "已取消" },
};

function fmtMs(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return "—";
  if (ms < 1000) return `${Math.round(ms)}ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`;
  const m = Math.floor(ms / 60_000);
  const s = Math.round((ms % 60_000) / 1000);
  return `${m}m${s}s`;
}

/** 运行中计时：从 0.0s 起走，不出现「—」。 */
function fmtLive(ms: number): string {
  const safe = Math.max(0, Number.isFinite(ms) ? ms : 0);
  if (safe < 60_000) return `${(safe / 1000).toFixed(1)}s`;
  const m = Math.floor(safe / 60_000);
  const s = Math.round((safe % 60_000) / 1000);
  return `${m}m${s}s`;
}

function clip(text: string, max: number): string {
  const s = text.replace(/\s+/g, " ").trim();
  if (!s) return "";
  return s.length > max ? `${s.slice(0, max)}…` : s;
}

/** args_preview 若是合法 JSON 则美化，否则原样返回。 */
function prettyArgs(raw: string): string {
  const s = raw.trim();
  if (!s) return "（无参数）";
  try {
    return JSON.stringify(JSON.parse(s), null, 2);
  } catch {
    return raw;
  }
}

export function ToolCallCard({ call }: { call: ToolCallRecord }) {
  const [expanded, setExpanded] = useState(false);
  const [copied, setCopied] = useState(false);
  const [mountedAt] = useState(() => Date.now());
  const [now, setNow] = useState(() => Date.now());
  const running = call.status === "running";

  // 运行中每 500ms 走一次计时；卸载 / 状态变化时清理。
  useEffect(() => {
    if (!running) return;
    const timer = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(timer);
  }, [running]);

  const startedMs = call.started_at ? Date.parse(call.started_at) : Number.NaN;
  const startBase =
    Number.isFinite(startedMs) && now - startedMs >= 0 && now - startedMs < 600_000 ? startedMs : mountedAt;
  const elapsed = Math.max(0, now - startBase);
  // 后端若给出未知状态，退化为「完成」而不是崩掉整条消息。
  const meta = STATUS[call.status] ?? STATUS.done;
  const duration = running ? `进行中 ${fmtLive(elapsed)}` : fmtMs(call.duration_ms);
  const summary = clip(call.args_preview, 60);

  return (
    <div className={["tsl-tool", expanded ? "tsl-tool-expanded" : "", running ? "tsl-tool-live" : ""].filter(Boolean).join(" ")}>
      <div
        className="tsl-tool-head"
        role="button"
        tabIndex={0}
        aria-expanded={expanded}
        title={`${call.tool}${summary ? ` · ${summary}` : ""}`}
        onClick={() => setExpanded((v) => !v)}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            setExpanded((v) => !v);
          }
        }}
      >
        <span className="tsl-tool-glyph">{running ? <i className="tsl-spinner" /> : meta.glyph}</span>
        <span className="tsl-tool-name">{call.tool}</span>
        <span className="tsl-tool-args">{summary || "—"}</span>
        {call.retries > 0 && <span className="tsl-tool-retries">重试 {call.retries}</span>}
        <span className="tsl-tool-dur">{duration}</span>
        <span className={`tsl-chip ${meta.chip}`}>{meta.label}</span>
        <span className={["tsl-tool-caret", expanded ? "tsl-tool-caret-open" : ""].filter(Boolean).join(" ")}>▸</span>
      </div>

      {expanded && (
        <div className="tsl-tool-body">
          <div className="tsl-tool-field">
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
              <div className="tsl-tool-label">参数</div>
              <button
                type="button"
                className="tsl-btn ghost"
                style={{ height: 20, padding: "0 6px", fontSize: 11 }}
                onClick={(e) => {
                  e.stopPropagation();
                  navigator.clipboard?.writeText(prettyArgs(call.args_preview)).then(() => {
                    setCopied(true);
                    window.setTimeout(() => setCopied(false), 1500);
                  });
                }}
              >
                {copied ? "已复制" : "复制"}
              </button>
            </div>
            <pre className="tsl-tool-pre">{prettyArgs(call.args_preview)}</pre>
          </div>

          {call.output_preview ? (
            <div className="tsl-tool-field">
              <div className="tsl-tool-label">输出预览</div>
              <pre className="tsl-tool-pre tsl-tool-out">{call.output_preview}</pre>
            </div>
          ) : (
            !running &&
            !call.error && (
              <div className="tsl-tool-field tsl-tool-inline">
                <span className="tsl-tool-label">输出</span>
                <span className="tsl-muted">（无输出预览）</span>
              </div>
            )
          )}

          {call.artifact_ref && (
            <div className="tsl-tool-field tsl-tool-inline">
              <span className="tsl-tool-label">产物</span>
              <span className="tsl-chip mono">{call.artifact_ref}</span>
            </div>
          )}

          {call.error && (
            <div className="tsl-tool-field">
              <div className="tsl-tool-label">错误</div>
              <div className="tsl-tool-err">{call.error}</div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
