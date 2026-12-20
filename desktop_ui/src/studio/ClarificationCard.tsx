import { useEffect, useRef, useState } from "react";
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
    const defs =
      Array.isArray(q.default_values) && q.default_values.length > 0
        ? q.default_values
        : q.type === "single" && q.options?.[0]?.label
          ? [q.options[0].label]
          : [];
    out[q.id] = { selected: defs, custom: "" };
  }
  return out;
}

export function ClarificationCard({ project, request, runtime, onSubmitted, onToast }: Props) {
  const questions = request.questions || [];
  const [step, setStep] = useState(0);
  const [answers, setAnswers] = useState<AnswerMap>(() => initAnswers(request));
  const [focusedRow, setFocusedRow] = useState(0);
  const [infoTip, setInfoTip] = useState("");
  const [busy, setBusy] = useState<"" | "submit" | "skip">("");
  const customInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    setAnswers(initAnswers(request));
    setStep(0);
    setFocusedRow(0);
    setInfoTip("");
  }, [request.id]);

  const q = questions[Math.min(step, Math.max(0, questions.length - 1))];
  const cur = q ? answers[q.id] || { selected: [], custom: "" } : { selected: [], custom: "" };
  const opts = q?.options || [];
  const totalRows = opts.length + 1; // last row = custom write-in
  const isLast = step >= questions.length - 1;

  const toggleOption = (label: string) => {
    if (!q) return;
    setAnswers((prev) => {
      const c = prev[q.id] || { selected: [], custom: "" };
      if (q.type === "single") {
        return { ...prev, [q.id]: { ...c, selected: [label] } };
      }
      const has = c.selected.includes(label);
      const nextSel = has ? c.selected.filter((x) => x !== label) : [...c.selected, label];
      return { ...prev, [q.id]: { ...c, selected: nextSel } };
    });
  };

  const setCustom = (text: string) => {
    if (!q) return;
    setAnswers((prev) => ({
      ...prev,
      [q.id]: { ...(prev[q.id] || { selected: [], custom: "" }), custom: text },
    }));
  };

  const handleSubmit = async () => {
    setBusy("submit");
    try {
      const res = await submitClarification(project, answers, runtime);
      if (res.template_status) onToast(res.template_status);
      else onToast("已确认设定，正在开始执行…");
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
      onToast("已忽略并按默认方案开始");
      onSubmitted();
    } catch (e) {
      onToast(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy("");
    }
  };

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (busy || !q) return;
      const inInput = document.activeElement === customInputRef.current;
      if (e.key === "Escape") {
        e.preventDefault();
        void handleSkip();
        return;
      }
      if (inInput) {
        if (e.key === "Enter" && !e.shiftKey) {
          e.preventDefault();
          if (isLast) void handleSubmit();
          else {
            setStep((s) => Math.min(questions.length - 1, s + 1));
            setFocusedRow(0);
          }
        }
        return;
      }
      if (e.key === "ArrowDown") {
        e.preventDefault();
        const next = (focusedRow + 1) % totalRows;
        setFocusedRow(next);
        if (next < opts.length && q.type === "single") toggleOption(opts[next].label);
      } else if (e.key === "ArrowUp") {
        e.preventDefault();
        const next = (focusedRow - 1 + totalRows) % totalRows;
        setFocusedRow(next);
        if (next < opts.length && q.type === "single") toggleOption(opts[next].label);
      } else if (e.key === "Enter") {
        e.preventDefault();
        if (focusedRow === opts.length) {
          customInputRef.current?.focus();
          return;
        }
        if (isLast) void handleSubmit();
        else {
          setStep((s) => Math.min(questions.length - 1, s + 1));
          setFocusedRow(0);
        }
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  });

  if (!q) return null;

  return (
    <div
      style={{
        borderRadius: 16,
        border: "1px solid var(--line)",
        background: "var(--surface)",
        boxShadow: "0 8px 28px rgba(0, 0, 0, 0.08)",
        padding: "14px 16px 12px",
        display: "flex",
        flexDirection: "column",
        gap: 6,
      }}
    >
      {/* Header: Question title + < step of total > */}
      <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12, paddingBottom: 6 }}>
        <div style={{ display: "flex", alignItems: "center", gap: 8, minWidth: 0 }}>
          <strong style={{ fontSize: 13.5, fontWeight: 600, color: "var(--ink)" }}>{q.title}</strong>
          {q.type === "multi" && (
            <span className="tsl-chip" style={{ fontSize: 10.5, padding: "1px 6px" }}>多选</span>
          )}
        </div>
        {questions.length > 1 && (
          <div style={{ display: "inline-flex", alignItems: "center", gap: 6, flexShrink: 0, fontSize: 12, color: "var(--ink-muted)" }}>
            <button
              type="button"
              className="tsl-btn ghost"
              style={{ padding: "2px 6px", fontSize: 12 }}
              disabled={step <= 0 || busy !== ""}
              onClick={() => { setStep((s) => Math.max(0, s - 1)); setFocusedRow(0); setInfoTip(""); }}
            >
              ‹
            </button>
            <span className="tsl-mono">{step + 1} of {questions.length}</span>
            <button
              type="button"
              className="tsl-btn ghost"
              style={{ padding: "2px 6px", fontSize: 12 }}
              disabled={step >= questions.length - 1 || busy !== ""}
              onClick={() => { setStep((s) => Math.min(questions.length - 1, s + 1)); setFocusedRow(0); setInfoTip(""); }}
            >
              ›
            </button>
          </div>
        )}
      </div>

      {/* Numbered Option Rows (Codex Style) */}
      <div style={{ display: "flex", flexDirection: "column", gap: 2 }}>
        {opts.map((opt, idx) => {
          const isSelected = cur.selected.includes(opt.label) || cur.selected.includes(opt.value);
          const isFocused = focusedRow === idx;
          const isRec = idx === 0 && (q.default_values?.includes(opt.label) || q.default_values?.includes(opt.value));
          return (
            <div
              key={opt.value + opt.label}
              role="button"
              tabIndex={0}
              onClick={() => {
                setFocusedRow(idx);
                toggleOption(opt.label);
              }}
              onMouseEnter={() => setFocusedRow(idx)}
              style={{
                display: "flex",
                alignItems: "center",
                justifyContent: "space-between",
                gap: 10,
                padding: "9px 12px",
                borderRadius: 10,
                cursor: busy ? "wait" : "pointer",
                background: isSelected || isFocused ? "var(--surface-subtle, rgba(127,127,127,0.10))" : "transparent",
                color: "var(--ink)",
                fontSize: 13.5,
                fontWeight: isSelected ? 600 : 400,
                transition: "background 0.12s ease",
              }}
            >
              <div style={{ display: "flex", alignItems: "center", gap: 10, minWidth: 0 }}>
                <span className="tsl-mono" style={{ opacity: isSelected ? 0.9 : 0.45, fontSize: 12.5, minWidth: 18 }}>
                  {idx + 1}.
                </span>
                <span>
                  {opt.label}
                  {isRec ? " (Recommended)" : ""}
                </span>
                {opt.desc && (
                  <button
                    type="button"
                    title={opt.desc}
                    onClick={(e) => {
                      e.stopPropagation();
                      setInfoTip((prev) => (prev === opt.desc ? "" : opt.desc || ""));
                    }}
                    style={{
                      border: "none",
                      background: "transparent",
                      color: "var(--ink-muted)",
                      cursor: "pointer",
                      fontSize: 12,
                      padding: "0 2px",
                    }}
                  >
                    ⓘ
                  </button>
                )}
              </div>
              <div style={{ display: "inline-flex", alignItems: "center", gap: 6, flexShrink: 0, fontSize: 11.5, color: "var(--ink-muted)" }}>
                {q.type === "multi" && isSelected && <span style={{ color: "var(--ink)", fontWeight: 700 }}>✓</span>}
                {isFocused && <span style={{ opacity: 0.65 }}>↑ ↓</span>}
              </div>
            </div>
          );
        })}

        {infoTip && (
          <div className="tsl-muted" style={{ fontSize: 12, padding: "4px 12px 4px 40px", lineHeight: 1.5 }}>
            {infoTip}
          </div>
        )}

        {/* Last numbered row: custom write-in input (Codex style) */}
        <div
          onClick={() => {
            setFocusedRow(opts.length);
            customInputRef.current?.focus();
          }}
          style={{
            display: "flex",
            alignItems: "center",
            gap: 10,
            padding: "8px 12px",
            borderRadius: 10,
            background: focusedRow === opts.length ? "var(--surface-subtle, rgba(127,127,127,0.10))" : "transparent",
          }}
        >
          <span className="tsl-mono" style={{ opacity: 0.45, fontSize: 12.5, minWidth: 18 }}>
            {opts.length + 1}.
          </span>
          <input
            ref={customInputRef}
            disabled={busy !== ""}
            value={cur.custom}
            placeholder={q.custom_placeholder || "否，请告知 ThesisLoom 如何调整"}
            onFocus={() => setFocusedRow(opts.length)}
            onChange={(e) => setCustom(e.target.value)}
            style={{
              flex: 1,
              border: "none",
              outline: "none",
              background: "transparent",
              color: "var(--ink)",
              fontSize: 13.5,
            }}
          />
        </div>
      </div>

      {/* Footer: 忽略 ESC + 下一题 / 提交 ↵ */}
      <div style={{ display: "flex", alignItems: "center", justifyContent: "flex-end", gap: 10, paddingTop: 6 }}>
        <button
          type="button"
          className="tsl-btn ghost"
          disabled={busy !== ""}
          onClick={() => void handleSkip()}
          style={{ display: "inline-flex", alignItems: "center", gap: 6, fontSize: 12.5, padding: "5px 10px" }}
        >
          <span>忽略</span>
          <kbd style={{ fontSize: 10.5, padding: "1px 5px", borderRadius: 4, border: "1px solid var(--line)", opacity: 0.75 }}>ESC</kbd>
        </button>
        {isLast ? (
          <button
            type="button"
            className="tsl-btn primary"
            disabled={busy !== ""}
            onClick={() => void handleSubmit()}
            style={{ borderRadius: 999, padding: "6px 16px", fontSize: 13, display: "inline-flex", alignItems: "center", gap: 6 }}
          >
            {busy === "submit" && <span className="tsl-spinner sm" />}
            <span>{busy === "submit" ? "提交中…" : "提交 ↵"}</span>
          </button>
        ) : (
          <button
            type="button"
            className="tsl-btn primary"
            disabled={busy !== ""}
            onClick={() => { setStep((s) => Math.min(questions.length - 1, s + 1)); setFocusedRow(0); setInfoTip(""); }}
            style={{ borderRadius: 999, padding: "6px 16px", fontSize: 13 }}
          >
            下一题 ↵
          </button>
        )}
      </div>
    </div>
  );
}
