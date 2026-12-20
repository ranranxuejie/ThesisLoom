// 写作规范大页面：规范库（可导入 skill / 写作套路）+ 长期记忆 + 导入。
import { useEffect, useMemo, useRef, useState } from "react";
import { extractPersonalStyle } from "./api";
import type { StudioModel } from "./contract";
import type { MemoryRule, Standard } from "./types";

const CATEGORIES: Array<{ id: string; label: string; hint: string }> = [
  { id: "writing", label: "写作套路", hint: "论证骨架、章节写法、摘要/引言模板" },
  { id: "revision", label: "审稿修改", hint: "导师审稿视角、改稿流程、常见退稿原因" },
  { id: "style", label: "语言规范", hint: "术语一致性、禁用套话、句式与语气" },
  { id: "venue", label: "投稿要求", hint: "目标期刊格式、字数、图表与引用红线" },
];

const CAT_LABEL: Record<string, string> = Object.fromEntries(CATEGORIES.map((c) => [c.id, c.label]));

function catLabel(id: string): string {
  return CAT_LABEL[id] || id || "未分类";
}

export function StandardsView({ model }: { model: StudioModel }) {
  const { state, actions } = model;
  const [tab, setTab] = useState<"library" | "memory" | "import" | "style">("library");
  const [styleLabel, setStyleLabel] = useState("我的代表作风格");
  const [styleSample, setStyleSample] = useState("");
  const [styleResult, setStyleResult] = useState("");
  const [extractingStyle, setExtractingStyle] = useState(false);
  const [openId, setOpenId] = useState("");
  const [editing, setEditing] = useState<Standard | null>(null);
  const [draft, setDraft] = useState<{ name: string; category: string; content: string }>({
    name: "",
    category: "writing",
    content: "",
  });
  const [importName, setImportName] = useState("");
  const [importCategory, setImportCategory] = useState("writing");
  const [importContent, setImportContent] = useState("");
  const [ruleText, setRuleText] = useState("");
  const [ruleCategory, setRuleCategory] = useState("semantic_preference");
  const [filter, setFilter] = useState("");
  const fileRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (state.standards.length === 0) void actions.loadStandards();
  }, [actions, state.standards.length]);

  const standards = state.standards;
  const enabled = standards.filter((s) => s.enabled);
  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return standards;
    return standards.filter((s) => `${s.name} ${s.summary} ${s.category}`.toLowerCase().includes(q));
  }, [standards, filter]);

  const grouped = useMemo(() => {
    const map = new Map<string, Standard[]>();
    for (const s of filtered) {
      const key = s.category || "writing";
      map.set(key, [...(map.get(key) || []), s]);
    }
    return Array.from(map.entries());
  }, [filtered]);

  const startNew = () => {
    setEditing(null);
    setDraft({ name: "", category: "writing", content: "" });
    setImportName("");
    setImportContent("");
    setTab("import");
  };

  const startEdit = (s: Standard) => {
    setEditing(s);
    setDraft({ name: s.name, category: s.category, content: s.content });
    setTab("import");
  };

  const saveDraft = async () => {
    if (!draft.name.trim() || !draft.content.trim()) {
      actions.toast("规范名称与内容都不能为空");
      return;
    }
    await actions.saveStandard({
      id: editing?.id,
      name: draft.name.trim(),
      category: draft.category,
      content: draft.content,
      enabled: true,
    });
    setEditing(null);
    setDraft({ name: "", category: "writing", content: "" });
    setTab("library");
  };

  const importFile = (file: File) => {
    const reader = new FileReader();
    reader.onload = () => {
      setImportContent(String(reader.result || ""));
      if (!importName) setImportName(file.name.replace(/\.[^.]+$/, ""));
    };
    reader.readAsText(file);
  };

  const memoryByCat = useMemo(() => {
    const map = new Map<string, MemoryRule[]>();
    for (const r of state.memory) {
      map.set(r.category, [...(map.get(r.category) || []), r]);
    }
    return Array.from(map.entries());
  }, [state.memory]);

  const MEM_CAT_ZH: Record<string, string> = {
    semantic_preference: "语义与表达偏好",
    programmatic_preference: "格式与程序化偏好",
    pitfall_rule: "避坑红线规则",
  };
  const cleanSummary = (summary: string, content: string): string => {
    const raw = (summary || "").trim();
    if (raw && !/^name:|---|\bdescription:/i.test(raw)) return raw;
    const stripped = (content || "").replace(/^---[\s\S]*?---\s*/, "").replace(/^#+\s*/gm, "").trim();
    return stripped.slice(0, 140) || "（无摘要）";
  };
  const usedBudget = Math.round(enabled.reduce((n, s) => n + s.chars, 0) / 2);
  const maxBudget = model.settings.standards_tokens || 32000;
  const budgetPct = Math.min(100, Math.round((usedBudget / Math.max(1, maxBudget)) * 100));
  const viewingStandard = standards.find((s) => s.id === openId) || null;

  return (
    <div className="tsl-page">
      <header className="tsl-page-head">
        <div>
          <h1 className="tsl-page-title">写作规范</h1>
          <p className="tsl-page-sub">
            启用的规范会注入每一次写作与审稿请求；长期记忆自动沉淀零散偏好。
            当前已启用 <strong>{enabled.length}</strong> 条，约{" "}
            <strong>{usedBudget.toLocaleString("en-US")}</strong> / {maxBudget.toLocaleString("en-US")} tokens（{budgetPct}%）。
          </p>
        </div>
        <div className="tsl-page-actions">
          <button className={`tsl-tab ${tab === "library" ? "active" : ""}`} onClick={() => setTab("library")}>
            规范库 ({standards.length})
          </button>
          <button className={`tsl-tab ${tab === "memory" ? "active" : ""}`} onClick={() => setTab("memory")}>
            长期记忆 ({state.memory.length})
          </button>
          <button className={`tsl-tab ${tab === "import" ? "active" : ""}`} onClick={() => setTab("import")}>
            新建 / 导入
          </button>
          <button className={`tsl-tab ${tab === "style" ? "active" : ""}`} onClick={() => setTab("style")}>
            提取个人风格
          </button>
        </div>
      </header>

      {tab === "library" && (
        <>
          <div className="tsl-page-toolbar">
            <input
              className="tsl-input tsl-page-search"
              placeholder="搜索规范名称 / 摘要 / 分类…"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
            />
            <button className="tsl-btn" onClick={startNew}>
              新建规范
            </button>
            <label className="tsl-btn primary tsl-att-upload">
              导入文件（.md/.txt）
              <input
                type="file"
                accept=".md,.markdown,.txt,.skill"
                onChange={(e) => {
                  const f = e.target.files?.[0];
                  if (f) importFile(f);
                  setTab("import");
                  e.currentTarget.value = "";
                }}
              />
            </label>
          </div>

          {grouped.length === 0 && <div className="tsl-empty">还没有规范。点「新建规范」或导入一份 skill。</div>}

          {grouped.map(([cat, items]) => (
            <section key={cat} className="tsl-standards-group">
              <div className="tsl-standards-grouphead">
                <h2>{catLabel(cat)}</h2>
                <span className="tsl-muted">{CATEGORIES.find((c) => c.id === cat)?.hint || ""}</span>
              </div>
              <div className="tsl-standards-grid">
                {items.map((s) => {
                  const open = openId === s.id;
                  return (
                    <article key={s.id} className={`tsl-standard-card ${s.enabled ? "" : "is-off"}`}>
                      <div className="tsl-standard-head">
                        <label className="tsl-switch" title={s.enabled ? "停用" : "启用"}>
                          <input
                            type="checkbox"
                            checked={s.enabled}
                            onChange={(e) => void actions.toggleStandard(s.id, e.target.checked)}
                          />
                          <span />
                        </label>
                        <button className="tsl-standard-name" onClick={() => setOpenId(open ? "" : s.id)}>
                          {s.name}
                        </button>
                        <span className="tsl-chip mono">{s.chars.toLocaleString("en-US")} 字</span>
                        {s.builtin && <span className="tsl-chip">内置</span>}
                      </div>
                      <p className="tsl-standard-summary">{cleanSummary(s.summary, s.content)}</p>
                      <div className="tsl-standard-actions">
                        <button className="tsl-btn ghost" onClick={() => setOpenId(open ? "" : s.id)}>
                          查看全文
                        </button>
                        <button className="tsl-btn ghost" onClick={() => startEdit(s)}>
                          编辑
                        </button>
                        {!s.builtin && (
                          <button
                            className="tsl-btn ghost danger"
                            onClick={() => {
                              if (window.confirm(`删除规范「${s.name}」？`)) void actions.deleteStandard(s.id);
                            }}
                          >
                            删除
                          </button>
                        )}
                      </div>
                    </article>
                  );
                })}
              </div>
            </section>
          ))}
        </>
      )}

      {tab === "memory" && (
        <div className="tsl-memory-page">
          <div className="tsl-memory-form">
            <h2>新增一条长期记忆</h2>
            <p className="tsl-muted">
              对话里说「记住…」时，系统会自动把它写进这里（可在设置里关闭）。这里也用于手工补录或纠正。
            </p>
            <textarea
              className="tsl-input"
              rows={3}
              placeholder="例：方法章节必须给出符号表；不要使用「显著提升」这类未经验证的措辞"
              value={ruleText}
              onChange={(e) => setRuleText(e.target.value)}
            />
            <div className="tsl-memory-formrow">
              <select className="tsl-input" value={ruleCategory} onChange={(e) => setRuleCategory(e.target.value)}>
                <option value="semantic_preference">语义偏好</option>
                <option value="programmatic_preference">程序化偏好</option>
                <option value="pitfall_rule">避坑规则</option>
              </select>
              <button
                className="tsl-btn primary"
                onClick={() => {
                  if (ruleText.trim().length < 4) {
                    actions.toast("规则太短");
                    return;
                  }
                  void actions.saveRule(ruleText.trim(), ruleCategory, "general");
                  setRuleText("");
                }}
              >
                写入长期记忆
              </button>
            </div>
          </div>
          {memoryByCat.length === 0 && <div className="tsl-empty">还没有长期记忆。</div>}
          {memoryByCat.map(([cat, rules]) => (
            <section key={cat} className="tsl-standards-group">
              <div className="tsl-standards-grouphead">
                <h2>{MEM_CAT_ZH[cat] || cat}</h2>
                <span className="tsl-muted">{rules.length} 条</span>
              </div>
              <div className="tsl-memory-list">
                {rules.map((r) => (
                  <div key={r.rule_id} className="tsl-memory-row">
                    <span className="tsl-memory-text">{r.rule_text}</span>
                    <span className="tsl-muted tsl-memory-src">
                      {r.topic_key || "general"} · {r.updated_at?.slice(0, 10) || ""}
                    </span>
                    <button className="tsl-btn ghost danger" onClick={() => void actions.removeRule(r.rule_id)}>
                      删除
                    </button>
                  </div>
                ))}
              </div>
            </section>
          ))}
        </div>
      )}

      {(tab === "import" || editing) && (
        <div className="tsl-import-page">
          <div className="tsl-import-form">
            <h2>{editing ? `编辑：${editing.name}` : "新建 / 导入写作规范"}</h2>
            <p className="tsl-muted">
              把一份 skill、导师审稿要求或固定写作套路粘进来，保存后即成为永久记忆，写作与审稿 agent 每轮都会遵守。
            </p>
            <label className="tsl-field">
              <span>名称</span>
              <input
                className="tsl-input"
                placeholder="例：王教授论文修改审稿框架"
                value={editing ? draft.name : importName}
                onChange={(e) => (editing ? setDraft((d) => ({ ...d, name: e.target.value })) : setImportName(e.target.value))}
              />
            </label>
            <label className="tsl-field">
              <span>分类</span>
              <select
                className="tsl-input"
                value={editing ? draft.category : importCategory}
                onChange={(e) =>
                  editing
                    ? setDraft((d) => ({ ...d, category: e.target.value }))
                    : setImportCategory(e.target.value)
                }
              >
                {CATEGORIES.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.label}
                  </option>
                ))}
              </select>
            </label>
            <label className="tsl-field">
              <span>内容（Markdown）</span>
              <textarea
                className="tsl-input tsl-import-text"
                rows={14}
                placeholder="粘贴 skill 正文 / 写作套路 / 审稿要求…"
                value={editing ? draft.content : importContent}
                onChange={(e) =>
                  editing ? setDraft((d) => ({ ...d, content: e.target.value })) : setImportContent(e.target.value)
                }
              />
            </label>
            <div className="tsl-import-actions">
              <label className="tsl-btn tsl-att-upload">
                从文件读取
                <input
                  type="file"
                  accept=".md,.markdown,.txt,.skill"
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    if (f) {
                      const reader = new FileReader();
                      reader.onload = () => {
                        const text = String(reader.result || "");
                        if (editing) setDraft((d) => ({ ...d, content: text }));
                        else setImportContent(text);
                        if (!editing && !importName) setImportName(f.name.replace(/\.[^.]+$/, ""));
                      };
                      reader.readAsText(f);
                    }
                    e.currentTarget.value = "";
                  }}
                />
              </label>
              <button className="tsl-btn primary" onClick={() => void (editing ? saveDraft() : saveImport())}>
                {editing ? "保存修改" : "导入并启用"}
              </button>
              {editing && (
                <button className="tsl-btn" onClick={() => setEditing(null)}>
                  取消编辑
                </button>
              )}
            </div>
          </div>
        </div>
      )}

      {tab === "style" && (
        <div className="tsl-card" style={{ display: "flex", flexDirection: "column", gap: 10 }}>
          <div>
            <strong style={{ fontSize: 14 }}>从代表作提取个人写作风格指纹（跨项目永久复用）</strong>
            <div className="tsl-muted" style={{ fontSize: 12.5, marginTop: 4 }}>
              粘贴 1–3 段你过往发表的论文正文（至少 120 字），AI 会分析你的句式节奏、术语习惯与学术克制尺度，自动沉淀为一条已启用的写作规范（绝不照抄原实验结论）。
            </div>
          </div>
          <input
            className="tsl-input"
            placeholder="作者 / 课题组风格名称（如：课题组 IEEE 风格 / 张伟代表作风格）"
            value={styleLabel}
            onChange={(e) => setStyleLabel(e.target.value)}
          />
          <textarea
            className="tsl-input"
            style={{ minHeight: 160 }}
            placeholder="在此粘贴你的 1–3 段代表作引言、方法或实验分析正文…"
            value={styleSample}
            onChange={(e) => setStyleSample(e.target.value)}
          />
          <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
            <button
              className="tsl-btn primary"
              disabled={extractingStyle}
              onClick={async () => {
                if (styleSample.trim().length < 120) {
                  actions.toast("请至少粘贴 120 字的代表作正文");
                  return;
                }
                setExtractingStyle(true);
                try {
                  const res = await extractPersonalStyle(
                    state.project || "",
                    styleSample,
                    styleLabel.trim() || "个人代表作风格",
                    model.runtime,
                    true,
                  );
                  if (!res.ok) {
                    actions.toast(`提取失败：${res.message || "未知错误"}`);
                    return;
                  }
                  setStyleResult(res.style_markdown || "");
                  await actions.loadStandards();
                  actions.toast("已提炼个人风格指纹并自动启用至写作规范库");
                } catch (e) {
                  actions.toast(String(e));
                } finally {
                  setExtractingStyle(false);
                }
              }}
            >
              {extractingStyle ? "AI 分析文体特征中…" : "AI 提取个人风格并存入规范库"}
            </button>
            <span className="tsl-muted" style={{ fontSize: 12 }}>当前已输入 {styleSample.trim().length} 字</span>
          </div>
          {styleResult && (
            <pre className="tsl-standard-modal-body" style={{ border: "1px solid var(--border)", borderRadius: 8, maxHeight: 300 }}>
              {styleResult}
            </pre>
          )}
        </div>
      )}

      {viewingStandard && (
        <div className="tsl-modal-backdrop" onMouseDown={() => setOpenId("")}>
          <div className="tsl-modal tsl-standard-modal" onMouseDown={(e) => e.stopPropagation()}>
            <div className="tsl-modal-head">
              <div>
                <strong>{viewingStandard.name}</strong>
                <span className="tsl-chip mono" style={{ marginLeft: 8 }}>
                  {viewingStandard.chars.toLocaleString("en-US")} 字
                </span>
              </div>
              <div style={{ display: "flex", gap: 6 }}>
                <button
                  className="tsl-btn ghost"
                  onClick={() => {
                    const target = viewingStandard;
                    setOpenId("");
                    startEdit(target);
                  }}
                >
                  编辑
                </button>
                <button className="tsl-btn" onClick={() => setOpenId("")}>
                  关闭
                </button>
              </div>
            </div>
            <pre className="tsl-standard-modal-body tsl-scroll">{viewingStandard.content}</pre>
          </div>
        </div>
      )}
    </div>
  );

  async function saveImport() {
    if (!importName.trim() || !importContent.trim()) {
      actions.toast("名称与内容都不能为空");
      return;
    }
    await actions.importStandard(importName.trim(), importCategory, importContent);
    setImportName("");
    setImportContent("");
    setTab("library");
  }
}
