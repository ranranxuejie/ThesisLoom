import { useEffect, useMemo, useRef, useState } from "react";
import { startModelMeeting } from "./api";
import type { StudioModel } from "./contract";
import {
  collectMeetingCandidates,
  resolveParticipantPayload,
  type MeetingModelEntry,
} from "./meetingPool";
import type { StudioView } from "./types";

interface MeetingModalProps {
  model: StudioModel;
  initialTopic: string;
  allowSingleFallback?: boolean;
  onSendSingle?: (text: string) => void;
  onOpenView: (view: StudioView) => void;
  onClose: () => void;
}

export function MeetingModal({
  model,
  initialTopic,
  allowSingleFallback,
  onSendSingle,
  onOpenView,
  onClose,
}: MeetingModalProps) {
  const candidates = useMemo(() => collectMeetingCandidates(model.runtime), [model.runtime]);
  const [topic, setTopic] = useState(() => initialTopic.replace(/^\/meeting\s*/i, "").trim());
  const [selectedIds, setSelectedIds] = useState<string[]>(() =>
    candidates.slice(0, Math.min(3, candidates.length)).map((c) => c.id),
  );
  const [rounds, setRounds] = useState<1 | 2>(2);
  const [vote, setVote] = useState(true);
  const [includeContext, setIncludeContext] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const topicRef = useRef<HTMLTextAreaElement | null>(null);

  useEffect(() => {
    const t = window.setTimeout(() => topicRef.current?.focus(), 30);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !busy) {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.clearTimeout(t);
      window.removeEventListener("keydown", onKey);
    };
  }, [busy, onClose]);

  const toggle = (id: string) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const launch = async () => {
    const trimmed = topic.trim();
    if (!trimmed) {
      setError("请填写需要大家讨论的会议议题");
      return;
    }
    const picked: MeetingModelEntry[] = candidates.filter((c) => selectedIds.includes(c.id));
    if (picked.length < 2) {
      setError("请至少勾选 2 个参会模型（可去「设置 → 模型与接入」拉取并加入更多模型）");
      return;
    }
    const participants = picked.map((c) => resolveParticipantPayload(c, model.runtime));
    if (model.publicMode && participants.some((p) => !p.api_key)) {
      setError("部分所选模型缺少本地 API Key，请先在「设置 → 模型与接入」中为对应配置保存 Key");
      return;
    }
    setBusy(true);
    setError("");
    try {
      const res = await startModelMeeting({
        project: model.state.project || model.state.ws?.blackboard.project_slug || "",
        topic: trimmed,
        participants,
        rounds,
        vote,
        include_context: includeContext,
        runtime: model.runtime,
      });
      if (!res.ok) {
        setError(res.message || "启动会议失败");
        setBusy(false);
        return;
      }
      model.actions.toast(`已召集 ${picked.length} 个模型进入圆桌讨论`);
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
      setBusy(false);
    }
  };

  return (
    <div
      className="studio-modal-backdrop"
      role="presentation"
      onClick={(e) => {
        if (e.target === e.currentTarget && !busy) onClose();
      }}
    >
      <div
        className="studio-modal tsl-feedback-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="tsl-meeting-title"
        style={{ width: 560, maxWidth: "94vw" }}
        onClick={(e) => e.stopPropagation()}
      >
        <div className="tsl-feedback-head">
          <div>
            <strong id="tsl-meeting-title" style={{ fontSize: 14.5 }}>
              多模型圆桌会议
            </strong>
            <div className="tsl-feedback-hint" style={{ marginTop: 3 }}>
              自动携带完整附件、论文草稿与对话上下文，让多个模型依次提案、交叉讨论并投票定案（也可由 AI 在需要时自主发起）。
            </div>
          </div>
          <button className="tsl-btn ghost icon" type="button" aria-label="关闭" onClick={onClose} disabled={busy}>
            ✕
          </button>
        </div>

        <div className="tsl-feedback-body">
          <div className="tsl-feedback-label">
            <span>会议议题</span>
          </div>
          <textarea
            ref={topicRef}
            className="tsl-textarea tsl-feedback-textarea"
            style={{ minHeight: 74 }}
            value={topic}
            placeholder="例如：实验部分应该重点做哪两组消融实验？请比较方案优劣并表决…"
            onChange={(e) => setTopic(e.target.value)}
          />

          <div className="tsl-feedback-label" style={{ marginTop: 4 }}>
            <span>选择参会模型（已选 {selectedIds.length} / 至少 2 个）</span>
            <button
              type="button"
              className="tsl-btn ghost"
              style={{ padding: "2px 6px", fontSize: 11.5 }}
              onClick={() => {
                onClose();
                onOpenView("settings");
              }}
            >
              去设置拉取更多模型
            </button>
          </div>

          {candidates.length === 0 ? (
            <div className="tsl-empty" style={{ padding: "14px 10px" }}>
              暂未发现可用模型，请先到「设置 → 模型与接入」拉取并加入会议候选池。
            </div>
          ) : (
            <div style={{ display: "flex", flexDirection: "column", gap: 4, maxHeight: 190, overflowY: "auto", scrollbarGutter: "stable" }}>
              {candidates.map((c) => {
                const checked = selectedIds.includes(c.id);
                return (
                  <label
                    key={c.id}
                    style={{
                      display: "flex",
                      alignItems: "center",
                      gap: 9,
                      padding: "7px 10px",
                      borderRadius: 6,
                      border: checked ? "1px solid var(--border-strong)" : "1px solid var(--border)",
                      background: checked ? "var(--bg-surface)" : "transparent",
                      backgroundImage: checked
                        ? "linear-gradient(var(--overlay-selected), var(--overlay-selected))"
                        : "none",
                      cursor: "pointer",
                      fontSize: 12.5,
                    }}
                  >
                    <input type="checkbox" checked={checked} onChange={() => toggle(c.id)} />
                    <span style={{ fontWeight: checked ? 600 : 400, flex: 1, minWidth: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                      {c.model}
                    </span>
                    <span className="tsl-chip">{c.profileName}</span>
                  </label>
                );
              })}
            </div>
          )}

          <div style={{ display: "flex", flexWrap: "wrap", gap: 14, alignItems: "center", paddingTop: 6, borderTop: "1px solid var(--border)" }}>
            <div style={{ display: "inline-flex", gap: 4 }}>
              <button type="button" className={`tsl-tab ${rounds === 2 ? "active" : ""}`} onClick={() => setRounds(2)}>
                2 轮（提案 + 交叉讨论）
              </button>
              <button type="button" className={`tsl-tab ${rounds === 1 ? "active" : ""}`} onClick={() => setRounds(1)}>
                1 轮（仅提案）
              </button>
            </div>
            <label className="tsl-attach-toggle">
              <span className="tsl-switch">
                <input type="checkbox" checked={vote} onChange={(e) => setVote(e.target.checked)} />
                <span />
              </span>
              <span>投票表决</span>
            </label>
            <label className="tsl-attach-toggle">
              <span className="tsl-switch">
                <input type="checkbox" checked={includeContext} onChange={(e) => setIncludeContext(e.target.checked)} />
                <span />
              </span>
              <span>携带完整论文与附件上下文</span>
            </label>
          </div>

          {error && (
            <div className="tsl-feedback-error" role="alert">
              {error}
            </div>
          )}
        </div>

        <div className="tsl-feedback-footer">
          {allowSingleFallback && onSendSingle ? (
            <button
              type="button"
              className="tsl-btn ghost"
              disabled={busy}
              onClick={() => {
                onClose();
                onSendSingle(initialTopic);
              }}
            >
              改用单模型直接发送
            </button>
          ) : (
            <span className="tsl-feedback-hint">讨论记录与投票决议将直接写入当前对话。</span>
          )}
          <div style={{ display: "flex", gap: 8 }}>
            <button type="button" className="tsl-btn ghost" onClick={onClose} disabled={busy}>
              取消
            </button>
            <button
              type="button"
              className="tsl-btn primary"
              disabled={busy || selectedIds.length < 2 || !topic.trim()}
              onClick={() => void launch()}
            >
              {busy ? "正在召集…" : `开始开会 (${selectedIds.length})`}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
