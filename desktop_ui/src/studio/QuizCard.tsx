import { useEffect, useRef, useState } from "react";
import type { CSSProperties, KeyboardEvent as ReactKeyboardEvent } from "react";
import { submitQuiz } from "./api";
import type { QuizRequest } from "./types";

const LETTERS = "ABCDEF";
const optionLetter = (index: number) => LETTERS[index] || String(index + 1);

interface QuizCardProps {
  project: string;
  quiz: QuizRequest;
  disabled?: boolean;
  onSubmitted: () => void;
  onToast: (msg: string) => void;
}

type QuizStyle = CSSProperties & { "--tsl-quiz-pct"?: string };

export function QuizCard({ project, quiz, disabled = false, onSubmitted, onToast }: QuizCardProps) {
  const [answers, setAnswers] = useState<Record<string, string>>(() => quiz.answers || {});
  const [index, setIndex] = useState(0);
  const [busy, setBusy] = useState(false);
  const [override, setOverride] = useState<QuizRequest | null>(null);
  const optionRefs = useRef<Array<HTMLButtonElement | null>>([]);
  const pendingFocusRef = useRef(false);

  useEffect(() => {
    setAnswers(quiz.answers || {});
    setIndex(0);
    setBusy(false);
    setOverride(null);
  }, [quiz.id]);

  useEffect(() => {
    if (quiz.status !== "pending") {
      setAnswers(quiz.answers || {});
      setOverride(null);
    }
  }, [quiz.id, quiz.status]);

  const effectiveQuiz = override && quiz.status === "pending" ? override : quiz;
  const questions = effectiveQuiz.questions || [];
  const total = questions.length;
  const safeIndex = Math.min(index, Math.max(0, total - 1));
  const q = questions[safeIndex];
  if (!q) return null;

  const answered = effectiveQuiz.status === "answered";
  const skipped = effectiveQuiz.status === "skipped";
  const canInteract = !answered && !skipped && !disabled && !busy;
  const selected = answers[q.id] || "";
  const isCorrect = answered && selected === q.answer;
  const answeredCount = questions.reduce((count, item) => count + (answers[item.id] ? 1 : 0), 0);
  const allAnswered = total > 0 && answeredCount === total;
  const score = effectiveQuiz.score ?? 0;
  const pct = total > 0 ? Math.round((score / total) * 100) : 0;
  const correctIndex = q.options.findIndex((opt) => opt.value === q.answer);
  const selectedIndex = q.options.findIndex((opt) => opt.value === selected);
  const correctOpt = correctIndex >= 0 ? q.options[correctIndex] : undefined;
  const quizTitle = effectiveQuiz.title?.trim() || "随堂自测";
  const questionId = `quiz-${effectiveQuiz.id}-q-${safeIndex}`;

  useEffect(() => {
    if (!pendingFocusRef.current) return;
    pendingFocusRef.current = false;
    const target = optionRefs.current[selectedIndex] || optionRefs.current[0];
    target?.focus({ preventScroll: true });
  }, [safeIndex, selectedIndex]);

  const goTo = (next: number) => {
    if (next >= 0 && next < total) {
      pendingFocusRef.current = true;
      setIndex(next);
    }
  };

  const choose = (value: string) => {
    if (!canInteract) return;
    setAnswers((prev) => ({ ...prev, [q.id]: value }));
  };

  const handleKeyDown = (event: ReactKeyboardEvent<HTMLElement>) => {
    if (event.ctrlKey || event.metaKey || event.altKey) return;
    if (event.key === "ArrowLeft") {
      if (safeIndex > 0) {
        event.preventDefault();
        goTo(safeIndex - 1);
      }
      return;
    }
    if (event.key === "ArrowRight") {
      if (safeIndex < total - 1) {
        event.preventDefault();
        goTo(safeIndex + 1);
      }
      return;
    }
    if (!canInteract) return;
    const key = event.key.length === 1 ? event.key.toUpperCase() : "";
    let optIndex = LETTERS.indexOf(key);
    if (optIndex < 0) {
      const n = Number(event.key);
      if (Number.isInteger(n) && n >= 1 && n <= q.options.length) optIndex = n - 1;
    }
    if (optIndex >= 0 && optIndex < q.options.length) {
      event.preventDefault();
      choose(q.options[optIndex].value);
    }
  };

  const handleSubmit = async () => {
    if (!allAnswered || busy || answered || skipped || disabled) return;
    setBusy(true);
    try {
      const res = await submitQuiz(project, effectiveQuiz.id, answers);
      const updated: QuizRequest = res.quiz || {
        ...effectiveQuiz,
        status: "answered",
        answers,
        score: res.score,
        total: res.total,
      };
      setOverride(updated);
      setAnswers(updated.answers || answers);
      const firstWrong = questions.findIndex(
        (item) => (updated.answers?.[item.id] || answers[item.id]) !== item.answer,
      );
      pendingFocusRef.current = true;
      setIndex(firstWrong >= 0 ? firstWrong : 0);
      onSubmitted();
      onToast(`已完成判分：答对 ${updated.score ?? res.score} / ${updated.total ?? res.total} 题`);
    } catch (e) {
      onToast(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  const style: QuizStyle = { "--tsl-quiz-pct": `${pct}%` };

  return (
    <section
      className={`tsl-quiz tsl-quiz--${effectiveQuiz.status}`}
      aria-label={`随堂自测：${quizTitle}`}
      onKeyDown={handleKeyDown}
      style={style}
    >
      <header className="tsl-quiz-head">
        <div className="tsl-quiz-head-main">
          <div className="tsl-quiz-eyebrow">
            <span className="tsl-quiz-eyebrow-mark" aria-hidden="true">Q</span>
            <span>INTERACTIVE QUIZ</span>
          </div>
          <h3 className="tsl-quiz-title">{quizTitle}</h3>
          <div className="tsl-quiz-meta">
            <span className="tsl-quiz-pill">单选</span>
            <span>共 {total} 题</span>
            {answered && (
              <>
                <span className="tsl-quiz-sep">·</span>
                <span>答对 {score} 题</span>
              </>
            )}
            {skipped && (
              <>
                <span className="tsl-quiz-sep">·</span>
                <span>已跳过</span>
              </>
            )}
          </div>
        </div>
        {answered ? (
          <div
            className="tsl-quiz-score"
            role="img"
            aria-label={`答对 ${score} 题，共 ${total} 题`}
          >
            <div className="tsl-quiz-score-inner">
              <strong>{score}</strong>
              <span>/ {total}</span>
            </div>
          </div>
        ) : (
          <div
            className="tsl-quiz-mark"
            role="img"
            aria-label={`已答 ${answeredCount} 题，共 ${total} 题`}
            title="已答题目数"
          >
            <strong>{answeredCount}</strong>
            <span>/{total}</span>
          </div>
        )}
      </header>

      <nav className="tsl-quiz-progress" aria-label="题目导航">
        {questions.map((item, i) => {
          const itemCorrect = answered && answers[item.id] === item.answer;
          const cls = ["tsl-quiz-dot"];
          if (i === safeIndex) cls.push("is-current");
          if (answered) cls.push(itemCorrect ? "is-correct" : "is-wrong");
          else if (answers[item.id]) cls.push("is-answered");
          return (
            <button
              key={item.id}
              type="button"
              className={cls.join(" ")}
              aria-label={`第 ${i + 1} 题${
                answered ? (itemCorrect ? "，正确" : "，错误") : answers[item.id] ? "，已作答" : "，未作答"
              }`}
              aria-current={i === safeIndex ? "step" : undefined}
              onClick={() => goTo(i)}
            >
              {answered ? (itemCorrect ? "✓" : "✕") : i + 1}
            </button>
          );
        })}
      </nav>

      <div className="tsl-quiz-stage">
        <div className="tsl-quiz-qhead">
          <span className="tsl-quiz-qindex">Q{safeIndex + 1}</span>
          <span className="tsl-quiz-qtype">单选</span>
          {answered && (
            <span className={`tsl-quiz-verdict ${isCorrect ? "is-ok" : "is-bad"}`}>
              {isCorrect ? "✓ 回答正确" : "✕ 回答有误"}
            </span>
          )}
          {skipped && <span className="tsl-quiz-verdict">已跳过</span>}
        </div>
        <h4 className="tsl-quiz-question" id={questionId}>{q.title}</h4>
        <div className="tsl-quiz-options" role="radiogroup" aria-labelledby={questionId}>
          {q.options.map((opt, oi) => {
            const isSelected = selected === opt.value;
            const isCorrectOpt = answered && opt.value === q.answer;
            const isWrongPick = answered && isSelected && !isCorrect;
            const cls = ["tsl-quiz-option"];
            if (isSelected) cls.push("is-selected");
            if (isCorrectOpt) cls.push("is-correct");
            if (isWrongPick) cls.push("is-wrong");
            const stateText = isCorrectOpt ? "正确答案" : isWrongPick ? "你的选择" : isSelected ? "已选" : "";
            return (
              <button
                key={`${q.id}-${opt.value}`}
                ref={(el) => {
                  optionRefs.current[oi] = el;
                }}
                type="button"
                role="radio"
                aria-checked={isSelected}
                disabled={!canInteract}
                className={cls.join(" ")}
                onClick={() => choose(opt.value)}
              >
                <span className="tsl-quiz-letter">{optionLetter(oi)}</span>
                <span className="tsl-quiz-opt-copy">
                  <span className="tsl-quiz-opt-label">{opt.label}</span>
                  {opt.desc && <span className="tsl-quiz-opt-desc">{opt.desc}</span>}
                </span>
                {stateText && <span className="tsl-quiz-opt-state">{stateText}</span>}
              </button>
            );
          })}
        </div>

        {answered && (
          <div className={`tsl-quiz-explain${isCorrect ? "" : " is-bad"}`}>
            <div className="tsl-quiz-explain-head">
              <span className="tsl-quiz-explain-label">解析</span>
              <span className="tsl-quiz-answerline">
                正确答案{" "}
                <strong>
                  {correctOpt ? `${optionLetter(correctIndex)}. ${correctOpt.label}` : q.answer}
                </strong>
                {!isCorrect && selectedIndex >= 0 ? ` · 你选了 ${optionLetter(selectedIndex)}` : ""}
              </span>
            </div>
            <p>{q.explanation?.trim() || "暂无解析。"}</p>
          </div>
        )}
      </div>

      <footer className="tsl-quiz-foot">
        <div className="tsl-quiz-foot-left">
          <button
            type="button"
            className="tsl-quiz-nav"
            disabled={safeIndex === 0}
            onClick={() => goTo(safeIndex - 1)}
          >
            ← 上一题
          </button>
          {!answered && !skipped && (
            <span className="tsl-quiz-hint">{disabled ? "当前不可作答" : "A–D 选择 · ← → 切题"}</span>
          )}
        </div>
        <div className="tsl-quiz-foot-right">
          {skipped ? (
            <span className="tsl-quiz-done">已跳过这组题</span>
          ) : answered ? (
            safeIndex < total - 1 ? (
              <button type="button" className="tsl-quiz-primary" onClick={() => goTo(safeIndex + 1)}>
                下一题 →
              </button>
            ) : (
              <button type="button" className="tsl-quiz-nav" onClick={() => goTo(0)}>
                回到第 1 题
              </button>
            )
          ) : safeIndex < total - 1 ? (
            <button type="button" className="tsl-quiz-primary" onClick={() => goTo(safeIndex + 1)}>
              下一题 →
            </button>
          ) : (
            <button
              type="button"
              className="tsl-quiz-primary"
              disabled={!allAnswered || busy || disabled}
              onClick={() => void handleSubmit()}
            >
              {busy ? "判分中…" : allAnswered ? "提交答案" : `还有 ${total - answeredCount} 题未答`}
            </button>
          )}
        </div>
      </footer>

      {skipped && <div className="tsl-quiz-skipnote">这组题已跳过。直接在下方输入新问题即可。</div>}
    </section>
  );
}
