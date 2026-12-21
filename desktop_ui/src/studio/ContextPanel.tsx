// 右栏 · 上下文面板：上下文水位、压缩与记忆、Harness 护栏、引用核验
import { Fragment } from "react";
import type { StudioModel } from "./contract";

function fmtTokens(n: number): string {
  if (!n || n <= 0) return "0";
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
  if (n >= 1000) return `${(n / 1000).toFixed(1)}k`;
  return String(Math.round(n));
}

function fmtRelative(iso?: string): string {
  if (!iso) return "—";
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return iso;
  const diff = Date.now() - t;
  if (diff <= 0) return "刚刚";
  const s = Math.floor(diff / 1000);
  if (s < 60) return `${Math.max(1, s)} 秒前`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} 分钟前`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h} 小时前`;
  const d = Math.floor(h / 24);
  if (d < 30) return `${d} 天前`;
  return iso.slice(0, 16).replace("T", " ");
}

export function ContextPanel({ model }: { model: StudioModel }) {
  const { context: ctx, harness, ws } = model.state;
  const bb = ws?.blackboard;

  const budget = ctx.budget_tokens || 0;
  const hasThreshold = typeof ctx.threshold_tokens === "number" && ctx.threshold_tokens > 0;
  const threshold = hasThreshold ? (ctx.threshold_tokens as number) : budget;
  const pressure =
    typeof ctx.pressure_pct === "number"
      ? ctx.pressure_pct
      : threshold > 0
        ? (ctx.estimated_tokens / threshold) * 100
        : ctx.utilization_pct || 0;
  const pct = Math.min(100, Math.round(pressure));
  const tone = pct >= 85 ? "err" : pct >= 65 ? "warn" : "run";

  const conversationTokens = Math.max(0, ctx.estimated_tokens - ctx.pinned_tokens);

  const paramChips: Array<[string, string]> = [];
  if (ctx.window_tokens !== undefined) paramChips.push(["窗口", fmtTokens(ctx.window_tokens)]);
  if (ctx.output_reserve !== undefined) paramChips.push(["输出预留", fmtTokens(ctx.output_reserve)]);
  if (ctx.headroom_tokens !== undefined) paramChips.push(["余量", fmtTokens(ctx.headroom_tokens)]);
  if (ctx.retain_tokens !== undefined) paramChips.push(["保留尾部", fmtTokens(ctx.retain_tokens)]);

  const pressureStats: Array<[string, string]> = [];
  if (ctx.pruned_tool_results !== undefined) {
    pressureStats.push(["零成本裁剪", String(ctx.pruned_tool_results)]);
  }
  if (ctx.prompt_rebuilds !== undefined) {
    pressureStats.push(["提示重建", String(ctx.prompt_rebuilds)]);
  }
  if (ctx.prompt_delta_sections !== undefined) {
    pressureStats.push(["增量段", String(ctx.prompt_delta_sections)]);
  }

  const orderMap = new Map<string, number>();
  (bb?.sections || []).forEach((s, idx) => orderMap.set(s.id, s.order || idx + 1));
  const handoffList = Object.values(model.state.handoffs || {}).sort((a, b) => {
    const oa = orderMap.get(a.section_id) ?? 999;
    const ob = orderMap.get(b.section_id) ?? 999;
    return oa - ob;
  });
  const handoffCount = handoffList.length || ctx.handoff_count || 0;

  const reports = bb?.citation_reports || [];
  const avgGrounding = reports.length
    ? reports.reduce((sum, r) => sum + (r.grounding_rate || 0), 0) / reports.length
    : 0;
  const ghostTotal = reports.reduce((sum, r) => sum + (r.ghost_citations?.length || 0), 0);

  const sectionTitle = (id: string): string =>
    bb?.sections.find((s) => s.id === id)?.title || id;

  const compactionRows: Array<[string, string]> = [
    ["压缩次数", `${ctx.compaction_count} 次`],
    ["累计节省", fmtTokens(ctx.saved_tokens)],
    ["最近压缩", fmtRelative(ctx.last_compacted_at)],
    ["外置产物", `${ctx.offloaded_artifacts} 个`],
    ["索引 chunk", String(ctx.indexed_chunks)],
    ["记忆规则", `${ctx.memory_rules} 条`],
    ["本轮检索命中", `${ctx.retrieved_chunks} chunk`],
  ];

  const harnessRows: Array<[string, string]> = [
    ["步数", String(harness.steps_taken)],
    ["累计 tokens", fmtTokens(harness.tokens_used)],
    ["成本 USD", `$${harness.cost_usd.toFixed(4)}`],
  ];

  return (
    <div className="tsl-scroll tsl-console-panel">
      {/* 1. 上下文占用（压力式） */}
      <div className="tsl-ctx-block">
        <div className="tsl-section-title">
          <span>上下文占用</span>
          <span className="tsl-ctx-pressure-budget tsl-mono">预算 {fmtTokens(budget)}</span>
        </div>
        <div className="tsl-ctx-block-body">
          <div className="tsl-ctx-pressure-row">
            <span className={`tsl-ctx-pressure-big tsl-ctx-pressure-${tone}`}>{pct}%</span>
            <span className="tsl-ctx-pressure-ratio tsl-mono">
              {fmtTokens(ctx.estimated_tokens)}
              <span className="tsl-ctx-pressure-sep"> / </span>
              {fmtTokens(threshold)}
            </span>
            <span className="tsl-ctx-pressure-hint">
              {pct >= 85 ? "超阈值" : pct >= 65 ? "偏高" : hasThreshold ? "阈值" : "预算"}
            </span>
          </div>
          <div className="tsl-bar">
            <i className={tone} style={{ width: `${Math.max(2, Math.min(100, pct))}%` }} />
          </div>
          {paramChips.length > 0 && (
            <div className="tsl-ctx-pressure-chips">
              {paramChips.map(([label, value]) => (
                <span key={label} className="tsl-chip mono">
                  {label} {value}
                </span>
              ))}
            </div>
          )}
          <div className="tsl-ctx-breakdown">
            {ctx.pinned_tokens > 0 && (
              <span className="tsl-chip mono">固定 {fmtTokens(ctx.pinned_tokens)}</span>
            )}
            {ctx.retrieved_chunks > 0 && (
              <span className="tsl-chip mono">检索 {ctx.retrieved_chunks} chunk</span>
            )}
            {conversationTokens > 0 && (
              <span className="tsl-chip mono">对话 ~{fmtTokens(conversationTokens)}</span>
            )}
          </div>
          {pressureStats.length > 0 && (
            <div className="tsl-ctx-pressure-stats">
              {pressureStats.map(([label, value]) => (
                <span key={label}>
                  {label} <span className="tsl-ctx-pressure-stat-value">{value}</span>
                </span>
              ))}
            </div>
          )}
        </div>
      </div>

      {/* 1.5 章节交接 */}
      <div className="tsl-ctx-block">
        <div className="tsl-section-title">
          <span>交接</span>
          <span className="tsl-mono">{handoffCount} 个章节</span>
        </div>
        <div className="tsl-ctx-block-body">
          {handoffList.length === 0 ? (
            <div className="tsl-ctx-handoff-empty">暂无章节交接</div>
          ) : (
            <div className="tsl-ctx-handoff-list">
              {handoffList.map((handoff) => (
                <div key={handoff.section_id} className="tsl-ctx-handoff-row">
                  <span className="tsl-ctx-handoff-title" title={handoff.title}>
                    {handoff.title || handoff.section_id}
                  </span>
                  <span className="tsl-ctx-handoff-metrics">
                    <span>{handoff.char_count} 字</span>
                    <span>引 {(handoff.citations || []).length}</span>
                    <span
                      className={
                        (handoff.open_questions || []).length > 0 ? "tsl-ctx-handoff-todo" : ""
                      }
                    >
                      待办 {(handoff.open_questions || []).length}
                    </span>
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>
      </div>

      {/* 2. 压缩与记忆 */}
      <div className="tsl-ctx-block">
        <div className="tsl-section-title">
          <span>压缩与记忆</span>
          <span className="tsl-mono">{ctx.compaction_count} 次</span>
        </div>
        <div className="tsl-ctx-block-body">
          <div className="tsl-ctx-kv">
            {compactionRows.map(([label, value]) => (
              <Fragment key={label}>
                <span className="tsl-ctx-kv-label">{label}</span>
                <span className="tsl-ctx-kv-value">{value}</span>
              </Fragment>
            ))}
          </div>
          {ctx.compacted_summary && (
            <details className="tsl-ctx-fold">
              <summary className="tsl-ctx-fold-summary">
                <span className="tsl-ctx-fold-glyph">▸</span>
                <span>压缩摘要</span>
              </summary>
              <div className="tsl-ctx-fold-body">{ctx.compacted_summary}</div>
            </details>
          )}
        </div>
      </div>

      {/* 3. Harness 护栏 */}
      <div className="tsl-ctx-block">
        <div className="tsl-section-title">
          <span>Harness 护栏</span>
          <span className="tsl-mono">{harness.total_tool_calls} 次调用</span>
        </div>
        <div className="tsl-ctx-block-body">
          <div className="tsl-ctx-grid">
            <div className="tsl-ctx-cell">
              <span className="tsl-ctx-cell-label">工具调用</span>
              <span className="tsl-ctx-cell-value">{harness.total_tool_calls}</span>
            </div>
            <div className="tsl-ctx-cell">
              <span className="tsl-ctx-cell-label">重试</span>
              <span className="tsl-ctx-cell-value">{harness.total_retries}</span>
            </div>
            <div
              className={`tsl-ctx-cell ${
                harness.loop_interceptions > 0 ? "tsl-ctx-cell-warn" : ""
              }`}
            >
              <span className="tsl-ctx-cell-label">
                拦截{harness.loop_interceptions > 0 ? " · 需关注" : ""}
              </span>
              <span className="tsl-ctx-cell-value">{harness.loop_interceptions}</span>
            </div>
            <div className={`tsl-ctx-cell ${harness.circuit_trips > 0 ? "tsl-ctx-cell-err" : ""}`}>
              <span className="tsl-ctx-cell-label">熔断</span>
              <span className="tsl-ctx-cell-value">{harness.circuit_trips}</span>
            </div>
          </div>
          <div className="tsl-ctx-kv">
            {harnessRows.map(([label, value]) => (
              <Fragment key={label}>
                <span className="tsl-ctx-kv-label">{label}</span>
                <span className="tsl-ctx-kv-value">{value}</span>
              </Fragment>
            ))}
          </div>
        </div>
      </div>

      {/* 4. 引用核验 */}
      <div className="tsl-ctx-block">
        <div className="tsl-section-title">
          <span>引用核验</span>
          <span className="tsl-mono">{reports.length} 章</span>
        </div>
        <div className="tsl-ctx-block-body">
          {reports.length === 0 ? (
            <div className="tsl-ctx-cite-empty">尚无引用核验结果，完成一次证据核验后展示</div>
          ) : (
            <>
              <div className="tsl-ctx-kv">
                <span className="tsl-ctx-kv-label">核验章节</span>
                <span className="tsl-ctx-kv-value">{reports.length}</span>
                <span className="tsl-ctx-kv-label">平均引文可解析率</span>
                <span className="tsl-ctx-kv-value">{(avgGrounding * 100).toFixed(1)}%</span>
                <span className="tsl-ctx-kv-label">幽灵引用</span>
                <span className={`tsl-ctx-kv-value ${ghostTotal > 0 ? "tsl-ctx-flag-err" : ""}`}>
                  {ghostTotal}
                </span>
              </div>
              <div className="tsl-ctx-cite-list">
                {reports.map((r) => (
                  <div key={r.section_id} className="tsl-ctx-cite-row">
                    <span className="tsl-ctx-cite-name">{sectionTitle(r.section_id)}</span>
                    <span className="tsl-ctx-cite-metrics">
                      <span>落地 {(r.grounding_rate * 100).toFixed(1)}%</span>
                      <span className={r.ghost_citations.length > 0 ? "tsl-ctx-flag-err" : ""}>
                        幽灵 {r.ghost_citations.length}
                      </span>
                    </span>
                  </div>
                ))}
              </div>
            </>
          )}
          <div className="tsl-ctx-foot">
            <span className="tsl-ctx-foot-note">数据随本轮事件实时刷新</span>
            <button
              className="tsl-btn ghost tsl-ctx-refresh"
              onClick={() => void model.actions.refresh()}
            >
              ↻ 刷新
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
