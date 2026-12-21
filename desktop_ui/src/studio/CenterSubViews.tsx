import { useMemo, useState } from "react";
import { addManualPaper, exportDownloadUrl, runSectionCopilot, triggerStudioAction, verifyCitations } from "./api";
import { GlobalLibraryPanel } from "./GlobalLibraryPanel";
import { MetadataTemplatePanel } from "./MetadataTemplatePanel";
import type { Readiness } from "./readiness";
import type { Blackboard, ClaimNode, RuntimeModelSettings, StudioView } from "./types";

interface SubProps {
  bb: Blackboard;
  runtime: RuntimeModelSettings;
  onRefresh: () => void;
  onToast: (msg: string) => void;
  onOpenView?: (view: StudioView) => void;
  readiness?: Readiness;
}

interface EvidenceProps {
  bb: Blackboard;
  onRefresh?: () => void;
  onToast?: (msg: string) => void;
  onOpenView?: (view: StudioView) => void;
}

const CLAIM_LEVEL_META: Record<string, { label: string; tone: string }> = {
  citation_resolved: { label: "引文已解析", tone: "ok" },
  material_overlap: { label: "数值已见材料", tone: "ok" },
  unresolved: { label: "未找到来源", tone: "warn" },
  unchecked: { label: "未检查", tone: "" },
};

function claimEvidenceLevel(c: ClaimNode): string {
  if (c.evidence_level) return c.evidence_level;
  if (c.status === "verified") return c.claim_type === "experimental" ? "material_overlap" : "citation_resolved";
  if (c.status === "weak") return "unresolved";
  return "unchecked";
}

const CLAIM_TYPE_ZH: Record<string, string> = {
  experimental: "实验",
  literature: "文献",
  method: "方法",
  theoretical: "理论",
  general: "通用",
};

export function EvidenceView({ bb, onRefresh, onToast }: EvidenceProps) {
  const [tab, setTab] = useState<"references" | "global_library" | "literature" | "method" | "results" | "all">("references");
  const [query, setQuery] = useState("");
  const [verifying, setVerifying] = useState(false);
  const [addOpen, setAddOpen] = useState(false);
  const [paperForm, setPaperForm] = useState({ title: "", authors: "", year: "2025", cite_key: "", url: "", abstract: "" });

  const claims = bb.claim_graph?.claims || [];
  const evidences = bb.claim_graph?.evidences || [];
  const cards = bb.paper_cards || [];

  const litClaims = claims.filter(
    (c) => (c.citations && c.citations.length > 0) || c.claim_type === "literature" || c.section_id === "related",
  );
  const methodClaims = claims.filter(
    (c) => c.section_id === "method" || c.claim_type === "method" || c.claim_type === "theoretical",
  );
  const resultClaims = claims.filter(
    (c) =>
      c.section_id === "experiments" ||
      c.section_id === "discussion" ||
      c.section_id === "conclusion" ||
      c.claim_type === "experimental",
  );

  const rawActiveClaims =
    tab === "literature"
      ? litClaims
      : tab === "method"
        ? methodClaims
        : tab === "results"
          ? resultClaims
          : claims;
  const q = query.trim().toLowerCase();
  const activeClaims = q
    ? rawActiveClaims.filter((c) => `${c.statement} ${c.section_id} ${(c.citations || []).join(" ")}`.toLowerCase().includes(q))
    : rawActiveClaims;
  const filteredCards = q
    ? cards.filter((p) => `${p.title} ${p.authors} ${p.cite_key} ${p.venue}`.toLowerCase().includes(q))
    : cards;

  const boundCount = claims.filter((c) => ["citation_resolved", "material_overlap"].includes(claimEvidenceLevel(c))).length;
  const unresolvedCount = claims.filter((c) => claimEvidenceLevel(c) === "unresolved").length;
  const uncheckedCount = claims.filter((c) => claimEvidenceLevel(c) === "unchecked").length;

  const handleVerify = async () => {
    setVerifying(true);
    try {
      await verifyCitations(bb.project_slug);
      onRefresh?.();
      onToast?.("已完成全篇引用与证据核验");
    } catch (e) {
      onToast?.(String(e));
    } finally {
      setVerifying(false);
    }
  };

  const handleAddPaper = async () => {
    if (!paperForm.title.trim()) {
      onToast?.("请填写文献标题");
      return;
    }
    try {
      await addManualPaper(bb.project_slug, {
        title: paperForm.title.trim(),
        authors: paperForm.authors.trim(),
        year: Number(paperForm.year) || 2025,
        cite_key: paperForm.cite_key.trim() || undefined,
        url: paperForm.url.trim(),
        abstract: paperForm.abstract.trim(),
      });
      setPaperForm({ title: "", authors: "", year: "2025", cite_key: "", url: "", abstract: "" });
      setAddOpen(false);
      onRefresh?.();
      onToast?.("已手动添加文献条目");
    } catch (e) {
      onToast?.(String(e));
    }
  };

  const tabs: Array<{ id: typeof tab; label: string; count?: number }> = [
    { id: "references", label: "参考文献条目", count: cards.length },
    { id: "global_library", label: "跨项目文献库" },
    { id: "literature", label: "参考文献证据", count: litClaims.length },
    { id: "method", label: "模型方法证据", count: methodClaims.length },
    { id: "results", label: "实验结果证据", count: resultClaims.length },
    { id: "all", label: "全部声明", count: claims.length },
  ];

  return (
    <div className="studio-scroll">
      <div className="studio-card">
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 10, flexWrap: "wrap" }}>
          <div>
            <strong style={{ fontSize: 13 }}>
              证据与参考文献库（{cards.length} 篇文献 · {claims.length} 条声明 · {evidences.length} 条绑定证据）
            </strong>
            <div style={{ display: "flex", gap: 6, marginTop: 6, flexWrap: "wrap" }}>
              <span
                className="tsl-chip ok"
                title="仅表示引用标识能匹配到文献库条目，或数值能在材料中找到；不代表语义蕴含已核验。"
              >
                已绑定来源 {boundCount}
              </span>
              {unresolvedCount > 0 && <span className="tsl-chip warn">未找到来源 {unresolvedCount}</span>}
              {uncheckedCount > 0 && <span className="tsl-chip">未检查 {uncheckedCount}</span>}
            </div>
          </div>
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
            <button className="tsl-btn" onClick={() => setAddOpen((v) => !v)}>
              ＋ 手动添加文献
            </button>
            <button className="tsl-btn primary" disabled={verifying} onClick={() => void handleVerify()}>
              {verifying ? "核验中…" : "重新核验引用"}
            </button>
          </div>
        </div>
        {addOpen && (
          <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8, marginTop: 10, paddingTop: 10, borderTop: "1px solid var(--border)" }}>
            <input className="tsl-input" placeholder="文献标题 *" value={paperForm.title} onChange={(e) => setPaperForm({ ...paperForm, title: e.target.value })} />
            <input className="tsl-input" placeholder="自定义 cite_key（可选，如 Xu2022Anomaly）" value={paperForm.cite_key} onChange={(e) => setPaperForm({ ...paperForm, cite_key: e.target.value })} />
            <input className="tsl-input" placeholder="作者（逗号分隔）" value={paperForm.authors} onChange={(e) => setPaperForm({ ...paperForm, authors: e.target.value })} />
            <input className="tsl-input" placeholder="年份（如 2024）" value={paperForm.year} onChange={(e) => setPaperForm({ ...paperForm, year: e.target.value })} />
            <input className="tsl-input" style={{ gridColumn: "1 / -1" }} placeholder="核心结论/摘要（用于引用忠实度核验）" value={paperForm.abstract} onChange={(e) => setPaperForm({ ...paperForm, abstract: e.target.value })} />
            <div style={{ gridColumn: "1 / -1", display: "flex", justifyContent: "flex-end", gap: 6 }}>
              <button className="tsl-btn ghost" onClick={() => setAddOpen(false)}>取消</button>
              <button className="tsl-btn primary" onClick={() => void handleAddPaper()}>保存文献</button>
            </div>
          </div>
        )}
        <div style={{ display: "flex", gap: 6, flexWrap: "wrap", marginTop: 10, alignItems: "center" }}>
          {tabs.map((t) => (
            <button
              key={t.id}
              className={`tsl-btn ${tab === t.id ? "primary" : ""}`}
              onClick={() => setTab(t.id)}
            >
              {t.label}
              {t.count !== undefined ? ` (${t.count})` : ""}
            </button>
          ))}
          <input
            className="tsl-input"
            style={{ marginLeft: "auto", width: 200, padding: "4px 8px", fontSize: 12 }}
            placeholder="筛选文献或声明…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
      </div>

      {tab === "global_library" ? (
        <GlobalLibraryPanel
          project={bb.project_slug}
          projectCardCount={cards.length}
          onImported={onRefresh}
          onToast={onToast}
        />
      ) : tab === "references" ? (
        <div key="panel-references" style={{ display: "flex", flexDirection: "column", gap: 10 }}>
          {filteredCards.length === 0 ? (
            <div className="studio-muted">当前项目暂无匹配文献，可在附件库上传 `.bib`（自动解析入库）、使用 `/research` 联网检索或点击上方手动添加。</div>
          ) : (
            filteredCards.map((p, idx) => (
              <div key={`ref-${idx}-${p.cite_key || p.title}`} className="studio-card">
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 8 }}>
                  <strong style={{ fontSize: 13 }}>
                    [{idx + 1}] {p.title}
                  </strong>
                  <span className="tsl-chip mono" style={{ flexShrink: 0 }}>
                    {p.cite_key ? `[cite:${p.cite_key}]` : `${p.year || "—"}`}
                  </span>
                </div>
                <div className="studio-muted" style={{ fontSize: 12 }}>
                  {p.authors || "Unknown Authors"} · {p.venue || "arXiv / Preprint"} ({p.year || "—"})
                  {p.url && (
                    <>
                      {" · "}
                      <a href={p.url} target="_blank" rel="noreferrer" style={{ color: "var(--accent)" }}>
                        原文链接 ↗
                      </a>
                    </>
                  )}
                </div>
                {p.key_findings && (
                  <div style={{ fontSize: 12, marginTop: 4, lineHeight: 1.5 }}>{p.key_findings}</div>
                )}
              </div>
            ))
          )}
        </div>
      ) : (
        <div key={`panel-claims-${tab}`} style={{ display: "flex", flexDirection: "column", gap: 10 }}>
          {activeClaims.length === 0 && <div className="studio-muted">该分类下暂未检测到声明。</div>}
          {activeClaims.map((c, idx) => {
            const level = claimEvidenceLevel(c);
            const st = CLAIM_LEVEL_META[level] || { label: level, tone: "" };
            return (
              <div key={`claim-${idx}-${c.id}`} className="studio-card">
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
                  <span className="tsl-chip mono">{c.section_id} · {CLAIM_TYPE_ZH[c.claim_type] || c.claim_type}</span>
                  <span className={`tsl-chip ${st.tone}`}>{st.label}</span>
                </div>
                <div style={{ fontSize: 12.5, lineHeight: 1.6 }}>{c.statement}</div>
                {c.citations && c.citations.length > 0 && (
                  <div className="studio-muted">引用标识: {c.citations.join(", ")}</div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

export function ReviewView({ bb, runtime, onRefresh, onToast, onOpenView }: SubProps) {
  const rounds = bb.review_rounds || [];
  const [selectedIdx, setSelectedIdx] = useState<number>(-1);
  const [busyComment, setBusyComment] = useState<string>("");
  const effectiveIdx = selectedIdx >= 0 && selectedIdx < rounds.length ? selectedIdx : rounds.length - 1;
  const activeRound = effectiveIdx >= 0 ? rounds[effectiveIdx] : null;
  const patchByComment = useMemo(() => {
    const m = new Map<string, string>();
    for (const p of bb.patches || []) {
      if (p.review_comment_id) m.set(p.review_comment_id, p.status);
    }
    return m;
  }, [bb.patches]);

  return (
    <div className="studio-scroll">
      <div className="studio-card" style={{ flexDirection: "row", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 10 }}>
        <div>
          <strong style={{ fontSize: 13 }}>自适应多智能体盲审与 Rebuttal 闭环</strong>
          <div className="studio-muted">
            审稿主席会结合论文阶段、原始实验材料与事实审计表动态组建 2–4 位专职审稿专家并行盲审。
            {runtime.reviewer_model ? (
              <span className="tsl-chip ok" style={{ marginLeft: 6 }}>异构审稿模型：{runtime.reviewer_model}</span>
            ) : (
              <span className="tsl-chip" style={{ marginLeft: 6 }}>审稿模型：沿用规划模型（可在模型配置中指定异构审稿模型）</span>
            )}
          </div>
        </div>
        <button
          className="tsl-btn primary"
          onClick={() => triggerStudioAction(bb.project_slug, "peer_review", {}, runtime).then(() => onToast("审稿主席已根据当前阶段与领域动态派发审稿专家"))}
        >
          动态派发新一轮审稿
        </button>
      </div>

      {rounds.length > 1 && (
        <div className="tsl-v45-progress">
          <strong style={{ fontSize: 12 }}>多轮修改演进：</strong>
          {rounds.map((r, i) => {
            const avg =
              r.reports.length > 0
                ? r.reports.reduce((s, x) => s + (x.score || 0), 0) / r.reports.length
                : 0;
            const majors = r.reports.reduce(
              (s, x) => s + (x.comments || []).filter((c) => c.severity === "major").length,
              0,
            );
            return (
              <span key={r.round} style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                {i > 0 && <span className="tsl-v45-arrow">→</span>}
                <button
                  className={`tsl-v45-step`}
                  style={
                    i === effectiveIdx
                      ? { borderColor: "var(--text-1)", background: "var(--overlay-selected)", fontWeight: 650 }
                      : undefined
                  }
                  onClick={() => setSelectedIdx(i)}
                >
                  <span>第 {r.round} 轮</span>
                  <span className="tsl-chip mono">{avg.toFixed(1)} 分</span>
                  <span className={`tsl-chip ${majors === 0 ? "ok" : "warn"}`}>{majors} Major</span>
                </button>
              </span>
            );
          })}
        </div>
      )}

      {!activeRound && <div className="studio-muted">暂无审稿记录，点击上方按钮或发送 /review 即可触发 2–4 位专职审稿专家并行评审。</div>}
      {activeRound && (
        <>
          <div className="studio-card">
            <strong style={{ fontSize: 12.5 }}>第 {activeRound.round} 轮 · Area Chair Meta-Summary</strong>
            <div style={{ fontSize: 12.5, whiteSpace: "pre-wrap", lineHeight: 1.6 }}>{activeRound.meta_summary}</div>
          </div>
          {activeRound.optional_experiment_advice && activeRound.optional_experiment_advice.length > 0 && (
            <div className="studio-card">
              <strong style={{ fontSize: 12.5 }}>可选实验改进方向（非阻塞投稿参考）</strong>
              {activeRound.optional_experiment_advice.map((adv, idx) => (
                <div key={idx} className="studio-muted">• {adv}</div>
              ))}
            </div>
          )}
          {activeRound.reports.map((rep, rIdx) => (
            <div key={`${rep.persona}-${rIdx}`} className="studio-card">
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                <strong style={{ fontSize: 12.5 }}>{rep.persona}</strong>
                <span className="tsl-chip mono">{rep.score.toFixed(1)} / 10</span>
              </div>
              <div style={{ fontSize: 12.5, lineHeight: 1.6 }}>{rep.summary}</div>
              {(rep.comments || []).map((cm) => {
                const pStatus = patchByComment.get(cm.id);
                const sevTone = cm.severity === "major" ? "err" : cm.severity === "minor" ? "warn" : "";
                return (
                  <div key={cm.id} style={{ borderTop: "1px solid var(--border)", paddingTop: 8, display: "flex", flexDirection: "column", gap: 4 }}>
                    <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
                      <span className={`tsl-chip ${sevTone}`}>{cm.severity} · {cm.section_id}</span>
                      {pStatus ? (
                        <button className="tsl-btn ghost" onClick={() => onOpenView?.("canvas")}>
                          {pStatus === "accepted" ? "✓ 已采纳补丁" : "已生成补丁 · 查看 Diff"}
                        </button>
                      ) : (
                        <button
                          className="tsl-btn"
                          disabled={busyComment === cm.id}
                          onClick={async () => {
                            setBusyComment(cm.id);
                            try {
                              await runSectionCopilot(
                                bb.project_slug,
                                cm.section_id || "intro",
                                cm.quote || "",
                                `${cm.issue} -> ${cm.actionable_fix}`,
                                runtime,
                                cm.id,
                                `Addressed reviewer ${cm.reviewer} (${cm.id}).`,
                              );
                              onRefresh();
                              onToast("已针对该审稿意见生成修订 Diff 补丁");
                            } catch (e) {
                              onToast(String(e));
                            } finally {
                              setBusyComment("");
                            }
                          }}
                        >
                          {busyComment === cm.id ? "生成中…" : "一键生成修改补丁"}
                        </button>
                      )}
                    </div>
                    <div style={{ fontSize: 12.5 }}>{cm.issue}</div>
                    <div className="studio-muted">建议：{cm.actionable_fix}</div>
                  </div>
                );
              })}
            </div>
          ))}
        </>
      )}
    </div>
  );
}

export function PublishView({ bb, runtime, onRefresh, onToast, onOpenView, readiness }: SubProps) {
  const [texTmpl, setTexTmpl] = useState("ieee");

  const sections = bb.sections || [];
  const words = sections.reduce((n, s) => n + (s.word_count || 0), 0);
  const abstractSec = sections.find((s) => s.id === "abstract" || /摘要|abstract/i.test(s.title || ""));
  const meta = bb.metadata;
  const authorCount = (meta?.authors || []).filter((a) => a.name?.trim()).length;
  const keywords = (meta?.keywords || []).filter((k) => k?.trim());
  const hasDeclarations = Boolean(
    meta?.funding?.trim() ||
      meta?.acknowledgements?.trim() ||
      meta?.competing_interests?.trim() ||
      meta?.data_availability?.trim() ||
      meta?.ethics_statement?.trim(),
  );
  const figCount = (bb.figures || []).length;
  const exportState = readiness?.export;
  const formats = exportState?.formats || [];
  const stableFormats = formats.filter((f) => f.level === "stable" && f.available);
  const betaFormats = formats.filter((f) => f.level === "beta" && f.available);
  const unavailableFormats = formats.filter((f) => f.level === "unavailable");
  const formatHref = (id: string) =>
    id === "tex" ? exportDownloadUrl(bb.project_slug, "tex", texTmpl) : exportDownloadUrl(bb.project_slug, id);

  return (
    <div className="studio-scroll">
      <div className="studio-card">
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <strong style={{ fontSize: 13 }}>导出格式与期刊样式</strong>
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
            <span className={`tsl-chip ${words > 0 ? "ok" : "warn"}`}>正文 {words.toLocaleString("en-US")} 字</span>
            <span className="tsl-chip mono">{sections.length} 章节</span>
            {figCount > 0 && <span className="tsl-chip ok">图表 {figCount} 幅</span>}
          </div>
        </div>

        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center", marginTop: 10 }}>
          {stableFormats.map((f) => (
            <a key={f.id} className="tsl-btn primary" href={formatHref(f.id)} download title={f.note || f.label}>
              {f.label}
            </a>
          ))}
          {stableFormats.length === 0 && (
            <span className="tsl-chip warn">先完成正文，再导出稳定格式</span>
          )}
          {unavailableFormats.map((f) => (
            <span
              key={f.id}
              className="tsl-btn"
              aria-disabled="true"
              title={f.note}
              style={{ opacity: 0.55, cursor: "not-allowed" }}
            >
              {f.label} · 暂不可用
            </span>
          ))}
        </div>

        {exportState?.blockers?.length ? (
          <div className="studio-muted" style={{ fontSize: 12, marginTop: 8 }}>
            导出前建议补齐：{exportState.blockers.join("、")}
          </div>
        ) : null}

        {betaFormats.length > 0 && (
          <details style={{ marginTop: 10, paddingTop: 10, borderTop: "1px solid var(--border)" }}>
            <summary style={{ cursor: "pointer", fontSize: 12.5 }}>
              实验性导出（Beta，需核对成品）
            </summary>
            <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center", marginTop: 8 }}>
              {betaFormats.map((f) => {
                const preview = f.id === "ieee_html";
                return (
                  <a
                    key={f.id}
                    className="tsl-btn"
                    href={formatHref(f.id)}
                    download={preview ? undefined : true}
                    target={preview ? "_blank" : undefined}
                    rel={preview ? "noreferrer" : undefined}
                    title={f.note || f.label}
                  >
                    {f.label} <span className="tsl-chip warn" style={{ marginLeft: 4 }}>Beta</span>
                  </a>
                );
              })}
            </div>
            {betaFormats.some((f) => f.note) && (
              <div className="studio-muted" style={{ fontSize: 12, marginTop: 8, lineHeight: 1.7 }}>
                {betaFormats.filter((f) => f.note).map((f) => (
                  <div key={f.id}>{f.label}：{f.note}</div>
                ))}
              </div>
            )}
            {betaFormats.some((f) => f.id === "tex") && (
              <div style={{ display: "flex", gap: 8, alignItems: "center", marginTop: 10, flexWrap: "wrap" }}>
                <span className="studio-muted" style={{ fontSize: 12 }}>LaTeX 期刊模板：</span>
                <select
                  className="tsl-select"
                  style={{ width: "auto", minWidth: 200 }}
                  value={texTmpl}
                  onChange={(e) => setTexTmpl(e.target.value)}
                >
                  <option value="ieee">IEEEtran (Conference/Transactions)</option>
                  <option value="acm">ACM sigconf</option>
                  <option value="chinese_thesis">中文学位论文 (ctexart)</option>
                  <option value="generic">Generic Article</option>
                </select>
              </div>
            )}
          </details>
        )}
      </div>

      <div className="studio-card">
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
          <strong style={{ fontSize: 13 }}>导出前关键信息核查</strong>
          {onOpenView && (
            <button className="tsl-btn ghost" onClick={() => onOpenView("canvas")}>
              去论文画布微调
            </button>
          )}
        </div>
        <div style={{ display: "grid", gridTemplateColumns: "110px 1fr", gap: "8px 12px", fontSize: 12.5, marginTop: 8, alignItems: "start" }}>
          <span className="studio-muted">论文标题</span>
          <div>{bb.title ? <strong>{bb.title}</strong> : <span className="tsl-chip warn">待补充标题</span>}</div>

          <span className="studio-muted">摘要</span>
          <div>
            {abstractSec && abstractSec.word_count > 0 ? (
              <span className="tsl-chip ok">已就绪 · {abstractSec.word_count} 字</span>
            ) : (
              <span className="tsl-chip warn">尚未撰写摘要</span>
            )}
          </div>

          <span className="studio-muted">关键词</span>
          <div>
            {keywords.length > 0 ? (
              <span>{keywords.join(" · ")}</span>
            ) : (
              <span className="studio-muted">未填写（可在下方出版元数据或对话中补充）</span>
            )}
          </div>

          <span className="studio-muted">章节结构</span>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
            {sections.length === 0 ? (
              <span className="tsl-chip warn">暂无章节</span>
            ) : (
              sections.map((s) => (
                <span key={s.id} className="tsl-chip mono">
                  {s.title || s.id} ({s.word_count || 0})
                </span>
              ))
            )}
          </div>

          <span className="studio-muted">作者与声明</span>
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
            <span className={`tsl-chip ${authorCount > 0 ? "ok" : "warn"}`}>
              {authorCount > 0 ? `作者 ${authorCount} 位` : "未填作者与机构"}
            </span>
            <span className={`tsl-chip ${hasDeclarations ? "ok" : "warn"}`}>
              {hasDeclarations ? "已含基金/文末声明" : "未填基金与声明"}
            </span>
          </div>
        </div>
      </div>

      <MetadataTemplatePanel
        project={bb.project_slug}
        initialMeta={bb.metadata}
        runtime={runtime}
        onRefresh={onRefresh}
        onToast={onToast}
      />
    </div>
  );
}
