import { useEffect, useRef, useState } from "react";
import {
  addManuscriptAnnotation,
  deleteManuscriptAnnotation,
  processManuscriptAnnotations,
  updateManuscriptAnnotation,
} from "./api";
import type { SelectionAnchorDraft } from "./PaperPreview";
import type { CitationReport, ManuscriptAnnotation, RuntimeModelSettings, SectionPatch } from "./types";

const DEPTH_ZH: Record<string, string> = {
  local: "局部章节上下文",
  neighbors: "相邻章节 + 实验上下文",
  cross_section: "跨节深度回看",
  full_manuscript: "全稿长上下文回看",
};

const STATUS_META: Record<string, { label: string; tone: string }> = {
  open: { label: "待处理", tone: "warn" },
  processing: { label: "AI 审阅中…", tone: "run" },
  addressed: { label: "已出修订补丁", tone: "ok" },
  resolved: { label: "已采纳解决", tone: "ok" },
  dismissed: { label: "已忽略", tone: "" },
};

export function AnnotationDrawer({
  project,
  runtime,
  running,
  activeTab,
  onTabChange,
  onClose,
  annotations,
  activeAnnotationId = "",
  pendingPatches,
  reports,
  draftAnchor,
  onClearDraft,
  onFocusInText,
  onDecidePatch,
  onRefresh,
  onToast,
}: {
  project: string;
  runtime: RuntimeModelSettings;
  running: boolean;
  activeTab: "annotations" | "diff";
  onTabChange: (t: "annotations" | "diff") => void;
  onClose: () => void;
  annotations: ManuscriptAnnotation[];
  activeAnnotationId?: string;
  pendingPatches: SectionPatch[];
  reports: CitationReport[];
  draftAnchor: SelectionAnchorDraft | null;
  onClearDraft: () => void;
  onFocusInText?: (id: string) => void;
  onDecidePatch: (patchId: string, decision: "accept" | "reject") => Promise<void>;
  onRefresh: () => void;
  onToast: (msg: string) => void;
}) {
  const [comment, setComment] = useState("");
  const [saving, setSaving] = useState(false);
  const [processingId, setProcessingId] = useState("");
  const inputRef = useRef<HTMLTextAreaElement | null>(null);

  useEffect(() => {
    if (draftAnchor) {
      setComment("");
      window.setTimeout(() => inputRef.current?.focus(), 40);
    }
  }, [draftAnchor]);

  useEffect(() => {
    if (!activeAnnotationId || activeTab !== "annotations") return;
    window.setTimeout(() => {
      document.getElementById(`ann-card-${activeAnnotationId}`)?.scrollIntoView({ behavior: "smooth", block: "center" });
    }, 40);
  }, [activeAnnotationId, activeTab]);

  const openAnns = annotations.filter((a) => a.status === "open");

  const handleSaveDraft = async () => {
    if (!draftAnchor || !comment.trim()) {
      onToast("请填写批注意见");
      return;
    }
    setSaving(true);
    try {
      await addManuscriptAnnotation(project, {
        ...draftAnchor,
        comment: comment.trim(),
      });
      setComment("");
      onClearDraft();
      onRefresh();
      onToast("已添加批注，可继续批注或让 AI 逐条改进");
    } catch (e) {
      onToast(String(e));
    } finally {
      setSaving(false);
    }
  };

  const handleProcess = async (ids: string[]) => {
    setProcessingId(ids.length === 1 ? ids[0] : "ALL");
    try {
      await processManuscriptAnnotations(project, ids, runtime);
      onToast(
        ids.length === 1
          ? "AI 正在结合自适应上下文审阅该条批注并生成 Diff…"
          : `AI 已开始逐条审阅 ${openAnns.length} 条批注（大改/跨节自动回看更长上下文）…`,
      );
      window.setTimeout(onRefresh, 1200);
    } catch (e) {
      onToast(String(e));
    } finally {
      setProcessingId("");
    }
  };

  return (
    <aside className="tsl-canvas2-drawer tsl-scroll">
      <div className="tsl-section-title" style={{ marginBottom: 8 }}>
        <div className="tsl-outline-tabs" style={{ marginBottom: 0, flex: 1 }}>
          <button
            type="button"
            className={`tsl-outline-tab ${activeTab === "annotations" ? "active" : ""}`}
            onClick={() => onTabChange("annotations")}
          >
            批注 ({openAnns.length}/{annotations.length})
          </button>
          <button
            type="button"
            className={`tsl-outline-tab ${activeTab === "diff" ? "active" : ""}`}
            onClick={() => onTabChange("diff")}
          >
            待审 Diff ({pendingPatches.length})
          </button>
        </div>
        <button className="tsl-btn ghost tsl-doc-tool" onClick={onClose}>
          收起
        </button>
      </div>

      {activeTab === "annotations" ? (
        <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
          {draftAnchor && (
            <div className="tsl-card tsl-ann-composer">
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 6 }}>
                <strong style={{ fontSize: 12.5 }}>新建批注 #{annotations.length + 1}</strong>
              </div>
              <textarea
                ref={inputRef}
                className="tsl-input"
                style={{ minHeight: 68, fontSize: 12.5 }}
                placeholder="输入你的修改意见（Ctrl+Enter 保存）…"
                value={comment}
                onChange={(e) => setComment(e.target.value)}
                onKeyDown={(e) => {
                  if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
                    e.preventDefault();
                    void handleSaveDraft();
                  }
                }}
              />
              <div style={{ display: "flex", justifyContent: "flex-end", gap: 6 }}>
                <button className="tsl-btn ghost tsl-doc-tool" onClick={onClearDraft}>取消</button>
                <button className="tsl-btn primary tsl-doc-tool" disabled={saving} onClick={() => void handleSaveDraft()}>
                  {saving ? "保存中…" : "保存批注"}
                </button>
              </div>
            </div>
          )}

          <div className="tsl-card" style={{ gap: 6 }}>
            <button
              className="tsl-btn primary"
              style={{ width: "100%" }}
              disabled={running || openAnns.length === 0 || processingId !== ""}
              onClick={() => void handleProcess([])}
            >
              {processingId === "ALL" ? "AI 正在逐条审阅…" : `AI 逐条处理全部待办批注 (${openAnns.length})`}
            </button>
          </div>

          {annotations.length === 0 && !draftAnchor && (
            <div className="tsl-empty">暂无批注</div>
          )}

          {annotations.map((a, idx) => {
            const num = idx + 1;
            const isActive = a.id === activeAnnotationId;
            const st = STATUS_META[a.status] || { label: a.status, tone: "" };
            const linkedPatches = pendingPatches.filter((p) => p.annotation_id === a.id);
            return (
              <div
                key={a.id}
                id={`ann-card-${a.id}`}
                className={`tsl-card tsl-ann-card${isActive ? " active" : ""}`}
                style={{ gap: 6 }}
              >
                <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 6 }}>
                  <button
                    type="button"
                    className={`tsl-ann-num-btn${isActive ? " active" : ""}`}
                    title="点击定位回正文批注处"
                    onClick={() => onFocusInText?.(a.id)}
                  >
                    #{num}
                  </button>
                  <span className={`tsl-chip ${st.tone}`}>{st.label}</span>
                </div>
                <div style={{ fontSize: 12.5, lineHeight: 1.55, color: "var(--text-1)" }}>{a.comment}</div>
                {a.context_depth && (
                  <div className="tsl-ann-ctx-badge">
                    回看深度：{DEPTH_ZH[a.context_depth] || a.context_depth}
                    {a.inspected_scopes && a.inspected_scopes.length > 0 && ` (${a.inspected_scopes.join(", ")})`}
                  </div>
                )}
                {a.ai_reply && (
                  <div className="tsl-muted" style={{ fontSize: 12, lineHeight: 1.5, background: "var(--bg-elevated)", padding: "6px 8px", borderRadius: 6 }}>
                    AI 修订：{a.ai_reply}
                  </div>
                )}
                <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
                  {a.status === "open" && (
                    <button
                      className="tsl-btn tsl-doc-tool"
                      disabled={running || processingId !== ""}
                      onClick={() => void handleProcess([a.id])}
                    >
                      {processingId === a.id ? "处理中…" : "AI 处理此条"}
                    </button>
                  )}
                  {linkedPatches.length > 0 && (
                    <button className="tsl-btn primary tsl-doc-tool" onClick={() => onTabChange("diff")}>
                      审阅 Diff ({linkedPatches.length})
                    </button>
                  )}
                  {a.status !== "resolved" && (
                    <button
                      className="tsl-btn ghost tsl-doc-tool"
                      onClick={async () => {
                        await updateManuscriptAnnotation(project, a.id, { status: "resolved" });
                        onRefresh();
                      }}
                    >
                      标为已解决
                    </button>
                  )}
                  <button
                    className="tsl-btn ghost tsl-doc-tool danger"
                    onClick={async () => {
                      await deleteManuscriptAnnotation(project, a.id);
                      onRefresh();
                    }}
                  >
                    删除
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      ) : (
        <>
          {pendingPatches.length === 0 && <div className="tsl-empty">暂无待审补丁</div>}
          {pendingPatches.map((p: SectionPatch) => (
            <div key={p.id} className="tsl-card">
              <div className="tsl-doc-diff-head">
                <div style={{ display: "flex", alignItems: "center", gap: 6, flexWrap: "wrap" }}>
                  <strong>{p.section_title}</strong>
                  {p.annotation_id && <span className="tsl-chip ok">回应批注</span>}
                </div>
                <div className="tsl-doc-diff-actions">
                  <button className="tsl-btn primary" onClick={() => void onDecidePatch(p.id, "accept")}>
                    接受
                  </button>
                  <button className="tsl-btn" onClick={() => void onDecidePatch(p.id, "reject")}>
                    拒绝
                  </button>
                </div>
              </div>
              <div className="tsl-muted">原因：{p.rationale}</div>
              {p.before && <div className="studio-diff-before">- {p.before}</div>}
              <div className="studio-diff-after">+ {p.after}</div>
            </div>
          ))}
          <div className="tsl-section-title">引用核验</div>
          {reports.length === 0 && <div className="tsl-empty">尚无核验记录</div>}
          {reports.map((r) => (
            <div key={r.section_id} className="tsl-card">
              <div className="tsl-doc-diff-head">
                <strong>{r.section_id}</strong>
                <span className={`tsl-chip ${r.passed ? "ok" : "warn"}`}>
                  {r.total_citations === 0 ? "无引用" : `引文可解析率 ${(r.grounding_rate * 100).toFixed(1)}%`}
                </span>
              </div>
              <div className="tsl-muted">
                {r.total_citations === 0
                  ? "本节未标注 [cite:key]"
                  : `${r.valid_citations}/${r.total_citations} 条引用可溯源`}
                {r.ghost_citations.length > 0 && ` · 幽灵引用: ${r.ghost_citations.join(", ")}`}
              </div>
            </div>
          ))}
        </>
      )}
    </aside>
  );
}
