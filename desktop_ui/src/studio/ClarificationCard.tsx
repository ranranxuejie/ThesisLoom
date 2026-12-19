import { useEffect, useState } from "react";
import { skipClarification, submitClarification } from "./api";
import type { ClarificationRequest, RuntimeModelSettings } from "./types";

interface Props {
  project: string;
  request: ClarificationRequest;
  runtime: RuntimeModelSettings;
  onSubmitted: () => void;
  onToast: (msg: string) => void;
}

type AnswerMap = Record<string, { selected: string[]; custom: string }>;

function initAnswers(req: ClarificationRequest): AnswerMap {
  const out: AnswerMap = {};
  for (const q of req.questions || []) {
    const defs = Array.isArray(q.default_values) && q.default_values.length > 0
      ? q.default_values
      : q.type === "single" && q.options?.[0]?.label
        ? [q.options[0].label]
        : [];
    out[q.id] = { selected: defs, custom: "" };
  }
  return out;
}

export function ClarificationCard({ project, request, runtime, onSubmitted, onToast }: Props) {
  const [answers, setAnswers] = useState<AnswerMap>(() => initAnswers(request));
  const [busy, setBusy] = useState<"" | "submit" | "skip">("");

  useEffect(() => {
    setAnswers(initAnswers(request));
  }, [request.id]);

  const toggleOption = (qid: string, type: "single" | "multi", label: string) => {
    setAnswers((prev) => {
      const cur = prev[qid] || { selected: [], custom: "" };
      if (type === "single") {
        return { ...prev, [qid]: { ...cur, selected: [label] } };
      }
      const has = cur.selected.includes(label);
      const nextSel = has ? cur.selected.filter((x) => x !== label) : [...cur.selected, label];
      return { ...prev, [qid]: { ...cur, selected: nextSel } };
    });
  };

  const setCustom = (qid: string, text: string) => {
    setAnswers((prev) => ({
      ...prev,
      [qid]: { ...(prev[qid] || { selected: [], custom: "" }), custom: text },
    }));
  };

  const handleSubmit = async () => {
    setBusy("submit");
    try {
      const res = await submitClarification(project, answers, runtime);
      if (res.template_status) onToast(res.template_status);
      else onToast("已确认写作设定，正在启动撰写…");
      onSubmitted();
    } catch (e) {
      onToast(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy("");
    }
  };

  const handleSkip = async () => {
    setBusy("skip");
    try {
      await skipClarification(project, runtime);
      onToast("已按默认方案开始生成");
      onSubmitted();
    } catch (e) {
      onToast(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy("");
    }
  };

  return (
    <div
      style={{
        margin: "12px 0",
        padding: 18,
        borderRadius: 12,
        border: "1px solid var(--line)",
        background: "var(--surface)",
        boxShadow: "0 8px 28px rgba(0, 0, 0, 0.08)",
        display: "flex",
        flexDirection: "column",
        gap: 14,
      }}
    >
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8 }}>
        <strong style={{ fontSize: 14 }}>写作前关键设定确认</strong>
        <span className="tsl-chip mono">{request.questions.length} 项</span>
      </div>
      {request.intro && (
        <div className="tsl-muted" style={{ fontSize: 12.5, lineHeight: 1.55 }}>
          {request.intro}
        </div>
      )}

      <div style={{ display: "flex", flexDirection: "column", gap: 14 }}>
        {request.questions.map((q, qi) => {
          const cur = answers[q.id] || { selected: [], custom: "" };
          const isMulti = q.type === "multi";
          return (
            <div key={q.id} style={{ borderTop: "1px solid var(--line)", paddingTop: 12, display: "flex", flexDirection: "column", gap: 8 }}>
              <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                <strong style={{ fontSize: 13 }}>
                  {qi + 1}. {q.title}
                </strong>
                <span className="tsl-chip" style={{ fontSize: 10.5 }}>
                  {isMulti ? "多选" : "单选"}
                </span>
              </div>
              <div style={{ display: "flex", flexWrap: "wrap", gap: 7 }}>
                {(q.options || []).map((opt) => {
                  const active = cur.selected.includes(opt.label) || cur.selected.includes(opt.value);
                  return (
                    <button
                      key={opt.value + opt.label}
                      type="button"
                      disabled={busy !== ""}
                      onClick={() => toggleOption(q.id, q.type, opt.label)}
                      style={{
                        padding: "6px 11px",
                        borderRadius: 8,
                        border: active ? "1px solid var(--ink)" : "1px solid var(--line)",
                        background: active ? "var(--ink)" : "var(--bg)",
                        color: active ? "var(--surface)" : "var(--ink)",
                        fontSize: 12.5,
                        cursor: "pointer",
                        textAlign: "left",
                        transition: "all 0.14s ease",
                      }}
                    >
                      <span>{opt.label}</span>
                      {opt.desc && (
                        <span style={{ display: "block", fontSize: 11, opacity: active ? 0.8 : 0.62, marginTop: 2 }}>
                          {opt.desc}
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>
              <input
                className="tsl-input"
                style={{ fontSize: 12.5, padding: "6px 10px" }}
                disabled={busy !== ""}
                value={cur.custom}
                placeholder={q.custom_placeholder || "其他 / 手写补充要求…"}
                onChange={(e) => setCustom(q.id, e.target.value)}
              />
            </div>
          );
        })}
      </div>

      <div style={{ display: "flex", justifyContent: "flex-end", gap: 8, paddingTop: 6, borderTop: "1px solid var(--line)" }}>
        <button type="button" className="tsl-btn ghost" disabled={busy !== ""} onClick={() => void handleSkip()}>
          {busy === "skip" && <span className="tsl-spinner sm" />}
          跳过并按默认开始
        </button>
        <button
          type="button"
          className="tsl-btn primary"
          disabled={busy !== ""}
          onClick={() => void handleSubmit()}
          style={{ display: "inline-flex", alignItems: "center", gap: 6 }}
        >
          {busy === "submit" && <span className="tsl-spinner sm" />}
          {busy === "submit" ? "正在启动…" : "确认并开始生成"}
        </button>
      </div>
    </div>
  );
}
