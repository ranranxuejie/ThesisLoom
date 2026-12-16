import { useState } from "react";
import { exportDownloadUrl, runSectionCopilot, triggerStudioAction } from "./api";
import type { Blackboard, RuntimeModelSettings } from "./types";

interface SubProps {
  bb: Blackboard;
  runtime: RuntimeModelSettings;
  onRefresh: () => void;
  onToast: (msg: string) => void;
}

export function EvidenceView({ bb }: { bb: Blackboard }) {
  const claims = bb.claim_graph?.claims || [];
  const evidences = bb.claim_graph?.evidences || [];
  return (
    <div className="studio-scroll">
      <div className="studio-card">
        <strong style={{ fontSize: 13 }}>论点-证据核验图谱 ({claims.length} 条声明 · {evidences.length} 条绑定证据)</strong>
        <div className="studio-muted">
          系统自动扫描各章节中的引用句与实验数值声明：已与 PaperCard 或原始实验数据核对的标为 verified；未匹配到文献卡的引用将标为 unverified。
        </div>
      </div>
      {claims.length === 0 && <div className="studio-muted">暂未检测到带引用或数值的声明，请先撰写章节。</div>}
      {claims.map((c) => (
        <div key={c.id} className="studio-card">
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 8 }}>
            <span className="studio-badge">{c.section_id} · {c.claim_type}</span>
            <span className="studio-badge">{c.status}</span>
          </div>
          <div style={{ fontSize: 12.5 }}>{c.statement}</div>
          {c.citations && c.citations.length > 0 && (
            <div className="studio-muted">引用标识: {c.citations.join(", ")}</div>
          )}
        </div>
      ))}
    </div>
  );
}

export function ReviewView({ bb, runtime, onRefresh, onToast }: SubProps) {
  const rounds = bb.review_rounds || [];
  const latest = rounds.length > 0 ? rounds[rounds.length - 1] : null;
  return (
    <div className="studio-scroll">
      <div className="studio-card" style={{ flexDirection: "row", justifyContent: "space-between", alignItems: "center" }}>
        <div>
          <strong style={{ fontSize: 13 }}>多视角盲审与 Rebuttal 闭环</strong>
          <div className="studio-muted">审稿原则：严守你的原始实验结果与论点忠实度，不以“缺实验/不够颠覆”卡稿。</div>
        </div>
        <button
          className="studio-btn primary"
          onClick={() => triggerStudioAction(bb.project_slug, "peer_review", {}, runtime).then(() => onToast("已启动 3 视角独立审稿"))}
        >
          发起新一轮审稿
        </button>
      </div>
      {!latest && <div className="studio-muted">暂无审稿记录，点击上方按钮或发送 /review 即可触发 3 位审稿人并行评审。</div>}
      {latest && (
        <>
          <div className="studio-card">
            <strong style={{ fontSize: 12.5 }}>第 {latest.round} 轮 · Area Chair Meta-Summary</strong>
            <div style={{ fontSize: 12.5, whiteSpace: "pre-wrap" }}>{latest.meta_summary}</div>
          </div>
          {latest.optional_experiment_advice && latest.optional_experiment_advice.length > 0 && (
            <div className="studio-card">
              <strong style={{ fontSize: 12.5 }}>可选实验改进方向（非阻塞投稿参考）</strong>
              {latest.optional_experiment_advice.map((adv, idx) => (
                <div key={idx} className="studio-muted">• {adv}</div>
              ))}
            </div>
          )}
          {latest.reports.map((rep) => (
            <div key={rep.persona} className="studio-card">
              <div style={{ display: "flex", justifyContent: "space-between" }}>
                <strong style={{ fontSize: 12.5 }}>{rep.persona}</strong>
                <span className="studio-badge">{rep.score.toFixed(1)} / 10</span>
              </div>
              <div style={{ fontSize: 12 }}>{rep.summary}</div>
              {(rep.comments || []).map((cm) => (
                <div key={cm.id} style={{ borderTop: "1px solid var(--line)", paddingTop: 6, display: "flex", flexDirection: "column", gap: 4 }}>
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
                    <span className="studio-badge">{cm.severity} · {cm.section_id}</span>
                    <button
                      className="studio-btn"
                      onClick={async () => {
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
                      }}
                    >
                      一键生成修改补丁
                    </button>
                  </div>
                  <div style={{ fontSize: 12 }}>{cm.issue}</div>
                  <div className="studio-muted">建议：{cm.actionable_fix}</div>
                </div>
              ))}
            </div>
          ))}
        </>
      )}
    </div>
  );
}

export function PublishView({ bb, runtime, onToast }: SubProps) {
  const [figTitle, setFigTitle] = useState("Overall Method Pipeline");
  const [figDesc, setFigDesc] = useState("Summarize core components faithfully from method and results.");
  const [figFmt, setFigFmt] = useState<"svg" | "mermaid">("svg");
  const [texTmpl, setTexTmpl] = useState("ieee");

  return (
    <div className="studio-scroll">
      <div className="studio-card">
        <strong style={{ fontSize: 13 }}>学术出版物导出</strong>
        <div style={{ display: "flex", gap: 8, flexWrap: "wrap", alignItems: "center" }}>
          <select className="studio-select" value={texTmpl} onChange={(e) => setTexTmpl(e.target.value)}>
            <option value="ieee">LaTeX: IEEEtran</option>
            <option value="acm">LaTeX: ACM sigconf</option>
            <option value="chinese_thesis">LaTeX: 中文学位论文 (ctexart)</option>
            <option value="generic">LaTeX: Generic Article</option>
          </select>
          <a className="studio-btn primary" href={exportDownloadUrl(bb.project_slug, "docx")} download>导出 Word (.docx)</a>
          <a className="studio-btn" href={exportDownloadUrl(bb.project_slug, "tex", texTmpl)} download>导出 LaTeX (.tex)</a>
          <a className="studio-btn" href={exportDownloadUrl(bb.project_slug, "bib")} download>导出 BibTeX (.bib)</a>
          <a className="studio-btn" href={exportDownloadUrl(bb.project_slug, "md")} download>导出 Markdown (.md)</a>
          <a className="studio-btn" href={exportDownloadUrl(bb.project_slug, "rebuttal")} download>导出 Rebuttal</a>
        </div>
      </div>

      <div className="studio-card">
        <strong style={{ fontSize: 13 }}>跨章节数值一致性审计 ({bb.consistency_issues?.length || 0} 项提醒)</strong>
        {(bb.consistency_issues || []).length === 0 ? (
          <div className="studio-muted">未发现明显百分比指标前后冲突。</div>
        ) : (
          bb.consistency_issues.map((is, idx) => (
            <div key={idx} style={{ borderTop: "1px solid var(--line)", paddingTop: 6 }}>
              <span className="studio-badge">{is.severity} · {is.metric_hint}</span>
              <div style={{ fontSize: 12, marginTop: 4 }}>{is.description}</div>
              <div className="studio-muted">{(is.occurrences || []).join(" | ")}</div>
            </div>
          ))
        )}
      </div>

      <div className="studio-card">
        <strong style={{ fontSize: 13 }}>学术架构图生成 (SVG / Mermaid)</strong>
        <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
          <input className="studio-input" style={{ flex: 1 }} value={figTitle} onChange={(e) => setFigTitle(e.target.value)} placeholder="图题" />
          <select className="studio-select" value={figFmt} onChange={(e) => setFigFmt(e.target.value as "svg" | "mermaid")}>
            <option value="svg">SVG 矢量图</option>
            <option value="mermaid">Mermaid 代码</option>
          </select>
          <button
            className="studio-btn primary"
            onClick={() => triggerStudioAction(bb.project_slug, "figure", { title: figTitle, description: figDesc, format: figFmt, section_id: "method" }, runtime).then(() => onToast("正在生成学术图表"))}
          >
            生成图表
          </button>
        </div>
        <input className="studio-input" value={figDesc} onChange={(e) => setFigDesc(e.target.value)} placeholder="图形内容说明" />
        {(bb.figures || []).map((f) => (
          <div key={f.id} style={{ borderTop: "1px solid var(--line)", paddingTop: 8 }}>
            <div style={{ display: "flex", justifyContent: "space-between", marginBottom: 6 }}>
              <strong style={{ fontSize: 12 }}>{f.title}</strong>
              <span className="studio-badge">{f.format}</span>
            </div>
            {f.format === "svg" ? (
              <div style={{ background: "#fff", padding: 8, borderRadius: 8, border: "1px solid var(--line)" }} dangerouslySetInnerHTML={{ __html: f.code }} />
            ) : (
              <pre className="studio-diff-before">{f.code}</pre>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}
