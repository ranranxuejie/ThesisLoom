import { useEffect, useMemo, useState } from "react";
import { runSectionCopilot, saveSectionEdit, verifyCitations } from "./api";
import type { StudioModel } from "./contract";

export function CanvasView({ model }: { model: StudioModel }) {
  const { state, actions, runtime } = model;
  const bb = state.ws?.blackboard;
  const sections = bb?.sections || [];
  const [secID, setSecID] = useState(sections[0]?.id || "abstract");
  const [draftText, setDraftText] = useState("");
  const [selectedQuote, setSelectedQuote] = useState("");
  const [copilotPrompt, setCopilotPrompt] = useState("");
  const [busy, setBusy] = useState(false);

  const curSec = sections.find((s) => s.id === secID) || sections[0];

  useEffect(() => {
    if (!curSec) return;
    setSecID(curSec.id);
    setDraftText(curSec.content || "");
    setSelectedQuote("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bb?.project_slug, curSec?.id, curSec?.content]);

  const pendingPatches = useMemo(() => (bb?.patches || []).filter((p) => p.status === "pending"), [bb?.patches]);
  const reports = bb?.citation_reports || [];
  const ghostTotal = reports.reduce((n, r) => n + (r.ghost_citations?.length || 0), 0);

  const handleCopilot = async (instruction: string) => {
    if (!curSec || busy) return;
    setBusy(true);
    try {
      await runSectionCopilot(bb!.project_slug, curSec.id, selectedQuote, instruction, runtime);
      setCopilotPrompt("");
      await actions.refresh();
      actions.toast("已生成局部 Diff 补丁，请在下方确认或拒绝");
    } catch (e) {
      actions.toast(String(e));
    } finally {
      setBusy(false);
    }
  };

  if (!bb) return <div className="tsl-empty">正在加载稿件…</div>;

  return (
    <div className="tsl-canvas">
      <div className="tsl-canvas-sections">
        {sections.map((s) => (
          <button
            key={s.id}
            className={`tsl-viewtab ${s.id === curSec?.id ? "active" : ""}`}
            onClick={() => setSecID(s.id)}
            title={`${s.title} · ${s.word_count} 字 · ${s.status}`}
          >
            {s.title}
            <span className="tsl-chip mono" style={{ marginLeft: 5 }}>
              {s.word_count}
            </span>
          </button>
        ))}
        <div style={{ marginLeft: "auto", display: "flex", gap: 6, alignItems: "center" }}>
          {ghostTotal > 0 ? (
            <span className="tsl-chip warn" title="引用核验发现的不存在引用">
              幽灵引用 {ghostTotal}
            </span>
          ) : (
            <span className="tsl-chip ok">引用已核验</span>
          )}
          <span className="tsl-chip mono">{pendingPatches.length} 待审 Diff</span>
        </div>
      </div>

      {!curSec && <div className="tsl-empty">该项目还没有章节，先在对话里让 Lead Architect 生成架构。</div>}

      {curSec && (
        <div className="tsl-canvas-body">
          <div className="tsl-canvas-editor">
            <div className="tsl-canvas-editor-head">
              <strong>{curSec.title}</strong>
              <span className="tsl-muted">
                {curSec.status} · {draftText.length} 字
              </span>
              <button
                className="tsl-btn primary"
                onClick={async () => {
                  await saveSectionEdit(bb.project_slug, curSec.id, curSec.title, draftText);
                  await actions.refresh();
                  actions.toast("章节已保存并完成证据核验");
                }}
              >
                保存章节
              </button>
            </div>
            <textarea
              className="tsl-canvas-text"
              value={draftText}
              placeholder="在此直接编辑正文，或用下方 Copilot / 右侧对话生成内容…"
              onChange={(e) => setDraftText(e.target.value)}
              onSelect={(e) => {
                const el = e.currentTarget;
                const sel = el.value.slice(el.selectionStart, el.selectionEnd).trim();
                if (sel) setSelectedQuote(sel);
              }}
            />
            <div className="tsl-canvas-copilot">
              <span className="tsl-chip">{selectedQuote ? `已选中 ${selectedQuote.length} 字` : "全节范围"}</span>
              <button className="tsl-btn" disabled={busy} onClick={() => handleCopilot("Polish academic tone concisely without altering any data.")}>
                学术润色
              </button>
              <button className="tsl-btn" disabled={busy} onClick={() => handleCopilot("Tighten prose by 20% keeping all technical facts and citations intact.")}>
                精简压缩
              </button>
              <button className="tsl-btn" disabled={busy} onClick={() => handleCopilot("Add logical transitions and align claims strictly with raw experimental results.")}>
                忠实对齐
              </button>
              <input
                className="tsl-input"
                style={{ flex: 1, minWidth: 160 }}
                placeholder="局部微调要求（回车生成 Diff）…"
                value={copilotPrompt}
                onChange={(e) => setCopilotPrompt(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && copilotPrompt.trim()) void handleCopilot(copilotPrompt.trim());
                }}
              />
            </div>
          </div>

          <div className="tsl-canvas-side tsl-scroll">
            <div className="tsl-section-title">待审 Diff ({pendingPatches.length})</div>
            {pendingPatches.length === 0 && <div className="tsl-empty">暂无待审补丁</div>}
            {pendingPatches.map((p) => (
              <div key={p.id} className="tsl-card">
                <div style={{ display: "flex", justifyContent: "space-between", gap: 6, alignItems: "center" }}>
                  <strong style={{ fontSize: 12 }}>{p.section_title}</strong>
                  <div style={{ display: "flex", gap: 4 }}>
                    <button className="tsl-btn primary" onClick={() => void actions.decidePatch(p.id, "accept")}>
                      接受
                    </button>
                    <button className="tsl-btn" onClick={() => void actions.decidePatch(p.id, "reject")}>
                      拒绝
                    </button>
                  </div>
                </div>
                <div className="tsl-muted">原因：{p.rationale}</div>
                {p.before && <div className="studio-diff-before">- {p.before}</div>}
                <div className="studio-diff-after">+ {p.after}</div>
              </div>
            ))}

            <div className="tsl-section-title">
              <span>引用核验</span>
              <button
                className="tsl-btn ghost"
                style={{ fontSize: 10.5, padding: "2px 6px" }}
                onClick={async () => {
                  try {
                    await verifyCitations(bb.project_slug);
                    await actions.refresh();
                    actions.toast("已完成引用重新核验");
                  } catch (e) {
                    actions.toast(String(e));
                  }
                }}
              >
                重新核验
              </button>
            </div>
            {reports.length === 0 && <div className="tsl-empty">尚无核验记录</div>}
            {reports.map((r) => (
              <div key={r.section_id} className="tsl-card">
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                  <strong style={{ fontSize: 12 }}>{r.section_id}</strong>
                  <span className={`tsl-chip ${r.passed ? "ok" : "warn"}`}>
                    {r.total_citations === 0 ? "无引用" : `落地率 ${(r.grounding_rate * 100).toFixed(1)}%`}
                  </span>
                </div>
                <div className="tsl-muted">
                  {r.total_citations === 0
                    ? "本节未标注 [cite:key]，数值断言暂无法溯源"
                    : `${r.valid_citations}/${r.total_citations} 条引用可溯源`}
                  {r.ghost_citations.length > 0 && ` · 幽灵引用: ${r.ghost_citations.join(", ")}`}
                </div>
                {r.unfaithful_claims.length > 0 && (
                  <div className="tsl-muted">待证断言 {r.unfaithful_claims.length} 条</div>
                )}
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
