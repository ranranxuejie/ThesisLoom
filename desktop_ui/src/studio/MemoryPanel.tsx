// 右栏 · 记忆面板：长期规则（跨项目确认）+ 情景记忆
import { useState } from "react";
import type { StudioModel } from "./contract";

const CATEGORY_LABEL: Record<string, string> = {
  programmatic_preference: "程序化偏好",
  semantic_preference: "语义偏好",
  pitfall_rule: "避坑规则",
};

const CATEGORY_TONE: Record<string, string> = {
  programmatic_preference: "run",
  semantic_preference: "",
  pitfall_rule: "warn",
};

const CATEGORY_OPTIONS = [
  { value: "programmatic_preference", label: "程序化偏好" },
  { value: "semantic_preference", label: "语义偏好" },
  { value: "pitfall_rule", label: "避坑规则" },
];

const EPISODIC_LABEL: Record<string, string> = {
  patch_accepted: "采纳",
  patch_rejected: "拒绝",
  review_round: "审稿轮次",
  milestone: "里程碑",
};

const EPISODIC_TONE: Record<string, string> = {
  patch_accepted: "ok",
  patch_rejected: "err",
  review_round: "run",
  milestone: "",
};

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

export function MemoryPanel({ model }: { model: StudioModel }) {
  const rules = model.state.memory;
  const episodic = model.state.episodic;
  const [formOpen, setFormOpen] = useState(false);
  const [text, setText] = useState("");
  const [category, setCategory] = useState("semantic_preference");
  const [topic, setTopic] = useState("");

  const submit = () => {
    const body = text.trim();
    if (body.length < 4) {
      model.actions.toast("规则正文至少 4 个字");
      return;
    }
    void model.actions.saveRule(body, category, topic.trim());
    setText("");
    setTopic("");
    setFormOpen(false);
  };

  const remove = (ruleId: string) => {
    if (!window.confirm("确认删除这条长期记忆规则？删除后不再影响后续生成。")) return;
    void model.actions.removeRule(ruleId);
  };

  return (
    <div className="tsl-scroll tsl-console-panel">
      <div className="tsl-mem-head">
        <span className="tsl-mem-head-title">长期记忆</span>
        <span className="tsl-mem-head-sub">跨项目确认规则</span>
        <span className="tsl-mem-count tsl-mono">{rules.length}</span>
      </div>

      <div className="tsl-mem-add">
        <button
          className="tsl-btn ghost tsl-mem-add-btn"
          onClick={() => setFormOpen((v) => !v)}
        >
          ＋ 新增规则
        </button>
      </div>

      {formOpen && (
        <div className="tsl-mem-form">
          <textarea
            className="tsl-textarea"
            rows={2}
            placeholder="规则正文，例如「方法章节必须给出符号表」"
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          <div className="tsl-mem-form-row">
            <select
              className="tsl-select"
              value={category}
              onChange={(e) => setCategory(e.target.value)}
            >
              {CATEGORY_OPTIONS.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </select>
            <input
              className="tsl-input"
              placeholder="topic_key"
              value={topic}
              onChange={(e) => setTopic(e.target.value)}
            />
          </div>
          <div className="tsl-mem-form-hint">正文至少 4 个字；写入后跨项目生效</div>
          <div className="tsl-mem-form-actions">
            <button className="tsl-btn ghost" onClick={() => setFormOpen(false)}>
              取消
            </button>
            <button className="tsl-btn primary" onClick={submit}>
              写入记忆
            </button>
          </div>
        </div>
      )}

      {rules.length === 0 ? (
        <div className="tsl-empty">
          暂无长期记忆。记忆只在你说「记住…」或确认后才写入，草稿猜测不会入库。
        </div>
      ) : (
        <div className="tsl-mem-list">
          {rules.map((rule) => (
            <div key={rule.rule_id} className="tsl-mem-card">
              <div className="tsl-mem-card-top">
                <span className={`tsl-chip ${CATEGORY_TONE[rule.category] || ""}`}>
                  {CATEGORY_LABEL[rule.category] || rule.category}
                </span>
                {rule.topic_key && <span className="tsl-mem-topic">{rule.topic_key}</span>}
                <button
                  className="tsl-btn ghost icon tsl-mem-del"
                  title="删除规则"
                  onClick={() => remove(rule.rule_id)}
                >
                  ✕
                </button>
              </div>
              <div className="tsl-mem-text">{rule.rule_text}</div>
              <div className="tsl-mem-meta">
                <span>{fmtRelative(rule.updated_at)}</span>
                {rule.source_project && <span className="tsl-mono">{rule.source_project}</span>}
              </div>
            </div>
          ))}
        </div>
      )}

      <div className="tsl-section-title">
        <span>情景记忆</span>
        <span className="tsl-mono">{episodic.length}</span>
      </div>

      {episodic.length === 0 ? (
        <div className="tsl-empty">
          暂无情景记忆。采纳/拒绝补丁、审稿轮次与里程碑会自动记入。
        </div>
      ) : (
        <div className="tsl-mem-epi">
          {episodic.map((entry) => (
            <div key={entry.id} className="tsl-mem-epi-row">
              <div className="tsl-mem-epi-top">
                <span className={`tsl-chip ${EPISODIC_TONE[entry.kind] || ""}`}>
                  {EPISODIC_LABEL[entry.kind] || entry.kind}
                </span>
                <span className="tsl-mem-epi-time">{fmtRelative(entry.timestamp)}</span>
              </div>
              <div className="tsl-mem-epi-summary">{entry.summary}</div>
              {entry.feedback && <div className="tsl-mem-epi-feedback">{entry.feedback}</div>}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
