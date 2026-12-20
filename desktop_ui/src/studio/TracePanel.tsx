// 右栏 · 轨迹面板：trace 瀑布流（按 parent_span_id 建树缩进）
import { useEffect, useRef } from "react";
import type { StudioModel } from "./contract";
import type { TraceSpan } from "./types";

const KIND_LABEL: Record<string, string> = {
  llm: "LLM",
  rag: "RAG",
  tool: "工具",
  agent_loop: "智能体",
  verifier: "校验",
  guardrail: "护栏",
  workflow: "流程",
};

interface TraceRow {
  span: TraceSpan;
  depth: number;
}

function fmtTokens(n: number): string {
  if (!n || n <= 0) return "0";
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return String(Math.round(n));
}

function fmtDuration(ms: number): string {
  if (!ms || ms <= 0) return "0ms";
  if (ms < 1000) return `${Math.round(ms)}ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`;
  return `${Math.floor(ms / 60_000)}m${Math.round((ms % 60_000) / 1000)}s`;
}

function buildRows(spans: TraceSpan[]): TraceRow[] {
  const ids = new Set(spans.map((s) => s.span_id));
  const children = new Map<string, TraceSpan[]>();
  const roots: TraceSpan[] = [];
  for (const span of spans) {
    const parent = span.parent_span_id;
    if (parent && parent !== span.span_id && ids.has(parent)) {
      const bucket = children.get(parent);
      if (bucket) bucket.push(span);
      else children.set(parent, [span]);
    } else {
      roots.push(span);
    }
  }
  const rows: TraceRow[] = [];
  const seen = new Set<string>();
  const walk = (span: TraceSpan, depth: number) => {
    if (seen.has(span.span_id) || depth > 16) return;
    seen.add(span.span_id);
    rows.push({ span, depth });
    for (const child of children.get(span.span_id) || []) walk(child, depth + 1);
  };
  for (const root of roots) walk(root, 0);
  for (const span of spans) if (!seen.has(span.span_id)) walk(span, 0);
  return rows;
}

export function TracePanel({ model }: { model: StudioModel }) {
  const traces = model.state.traces;
  const loadTraces = model.actions.loadTraces;
  const requested = useRef(false);

  useEffect(() => {
    if (requested.current) return;
    if (traces && traces.spans.length > 0) return;
    requested.current = true;
    void loadTraces();
  }, [traces, loadTraces]);

  const spans = traces?.spans || [];
  const traceId = traces?.trace_id || model.state.ws?.blackboard.trace_id || "";
  const totalTokens =
    traces?.total_tokens ?? spans.reduce((sum, s) => sum + (s.input_tokens || 0) + (s.output_tokens || 0), 0);
  const totalCost = traces?.total_cost_usd ?? spans.reduce((sum, s) => sum + (s.cost_usd || 0), 0);
  const totalDuration =
    traces?.total_duration_ms ?? spans.reduce((max, s) => Math.max(max, s.duration_ms || 0), 0);
  const maxDuration = spans.reduce((max, s) => Math.max(max, s.duration_ms || 0), 0) || 1;

  const copyTraceId = () => {
    if (!traceId) return;
    void navigator.clipboard
      .writeText(traceId)
      .then(() => model.actions.toast("已复制 trace id"))
      .catch(() => model.actions.toast("复制失败，请手动选择"));
  };

  const rows = buildRows(spans);

  return (
    <div className="tsl-scroll tsl-console-panel">
      <div className="tsl-trace-head">
        <div className="tsl-trace-head-row">
          <button className="tsl-trace-id" title="点击复制 trace id" onClick={copyTraceId}>
            {traceId || "无 trace"}
          </button>
          <button
            className="tsl-btn ghost tsl-trace-refresh"
            onClick={() => void model.actions.loadTraces()}
          >
            ↻ 刷新
          </button>
        </div>
        <div className="tsl-trace-totals">
          <span className="tsl-trace-total">
            <span>总耗时</span>
            <span className="tsl-trace-total-value">{fmtDuration(totalDuration)}</span>
          </span>
          <span className="tsl-trace-total">
            <span>总 tokens</span>
            <span className="tsl-trace-total-value">{fmtTokens(totalTokens)}</span>
          </span>
          <span className="tsl-trace-total">
            <span>总成本</span>
            <span className="tsl-trace-total-value">${totalCost.toFixed(4)}</span>
          </span>
        </div>
      </div>

      {rows.length === 0 ? (
        <div className="tsl-empty">暂无 trace，发起一次对话后自动采集</div>
      ) : (
        <>
          <div className="tsl-trace-list">
            {rows.map(({ span, depth }) => {
              const status = (span.status || "").toLowerCase();
              const isError = status === "error" || status === "failed";
              const isRunning = status === "running";
              const tokens = (span.input_tokens || 0) + (span.output_tokens || 0);
              const width = Math.max(2, Math.min(100, ((span.duration_ms || 0) / maxDuration) * 100));
              return (
                <div
                  key={span.span_id}
                  className={`tsl-trace-row ${isError ? "tsl-trace-row-error" : ""} ${
                    isRunning ? "tsl-trace-row-running" : ""
                  }`}
                  style={{ paddingLeft: 12 + Math.min(depth, 8) * 12 }}
                >
                  <div className="tsl-trace-row-main">
                    {isRunning && <i className="tsl-dot run" />}
                    <span className={`tsl-trace-kind tsl-trace-kind-${span.kind}`}>
                      {KIND_LABEL[span.kind] || span.kind}
                    </span>
                    <span className="tsl-trace-name" title={span.name}>
                      {span.name}
                    </span>
                    <span className="tsl-trace-dur">{fmtDuration(span.duration_ms || 0)}</span>
                    {isRunning && <span className="tsl-trace-state run">运行中</span>}
                    {isError && <span className="tsl-trace-state err">✕ 失败</span>}
                  </div>
                  <div className="tsl-trace-bar-wrap">
                    <i
                      className={`tsl-trace-bar ${span.kind === "llm" ? "tsl-trace-bar-llm" : ""}`}
                      style={{ width: `${width}%` }}
                    />
                  </div>
                  {(tokens > 0 || (span.cost_usd || 0) > 0 || (span.ttft_ms || 0) > 0) && (
                    <div className="tsl-trace-sub">
                      {tokens > 0 && (
                        <span>
                          {fmtTokens(span.input_tokens || 0)} → {fmtTokens(span.output_tokens || 0)}
                        </span>
                      )}
                      {(span.cost_usd || 0) > 0 && <span>${(span.cost_usd || 0).toFixed(4)}</span>}
                      {(span.ttft_ms || 0) > 0 && <span>TTFT {span.ttft_ms}ms</span>}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
          <div className="tsl-trace-foot">
            共 {spans.length} 个 span · 相对条按最大耗时归一
          </div>
        </>
      )}
    </div>
  );
}
