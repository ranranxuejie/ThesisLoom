// 论文画布 v4：自由标题识别的文档树 + 可折叠目录 + 逐块编辑 + AI 落笔 + Diff 抽屉。
import { useEffect, useMemo, useRef, useState } from "react";
import type { StudioModel } from "./contract";
import type { DocumentBlock, SectionPatch } from "./types";

function fmtWords(n: number): string {
  if (!n) return "0 字";
  if (n >= 10000) return `${(n / 10000).toFixed(1)} 万字`;
  return `${n.toLocaleString("en-US")} 字`;
}

/** 没有后端文档树时（预览/旧项目），从章节推导一份块列表。 */
function deriveBlocks(model: StudioModel): DocumentBlock[] {
  const doc = model.state.document;
  if (doc && doc.blocks?.length) return doc.blocks;
  const secs = model.state.ws?.blackboard.sections || [];
  const out: DocumentBlock[] = [];
  secs.forEach((s, si) => {
    out.push({
      id: `b:${s.id}:h`,
      section_id: s.id,
      level: 1,
      title: s.title,
      content: "",
      order: out.length,
      status: s.status,
      word_count: 0,
    });
    const lines = (s.content || "").split("\n");
    let curTitle = "";
    let buf: string[] = [];
    const flush = () => {
      if (curTitle || buf.join("").trim()) {
        out.push({
          id: `b:${s.id}:${out.length}`,
          section_id: s.id,
          level: curTitle ? 2 : 0,
          title: curTitle,
          content: buf.join("\n").trim(),
          order: out.length,
          status: s.status,
          word_count: buf.join("").length,
        });
      }
      curTitle = "";
      buf = [];
    };
    for (const ln of lines) {
      const m = /^(#{2,6})\s+(.+)$/.exec(ln.trim());
      if (m) {
        flush();
        curTitle = m[2];
        continue;
      }
      buf.push(ln);
    }
    flush();
    if (out.length === si) {
      out.push({
        id: `b:${s.id}:0`,
        section_id: s.id,
        level: 0,
        title: "",
        content: "",
        order: out.length,
        status: s.status,
        word_count: 0,
      });
    }
  });
  return out;
}

function statusDot(status: string): string {
  if (status === "revised") return "ok";
  if (status === "drafted") return "run";
  if (status === "drafting") return "warn";
  return "";
}

/** 单个正文块的编辑区：失焦/保存时写回。 */
function BlockEditor({
  block,
  onSave,
  onAI,
  onInsert,
  onDelete,
}: {
  block: DocumentBlock;
  onSave: (content: string) => void;
  onAI: () => void;
  onInsert: () => void;
  onDelete: () => void;
}) {
  const [value, setValue] = useState(block.content);
  const [dirty, setDirty] = useState(false);
  const ref = useRef<HTMLTextAreaElement | null>(null);
  useEffect(() => {
    setValue(block.content);
    setDirty(false);
  }, [block.id, block.content]);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.max(64, el.scrollHeight)}px`;
  }, [value]);

  const commit = () => {
    if (!dirty) return;
    onSave(value);
    setDirty(false);
  };

  return (
    <div className={`tsl-doc-block ${block.level === 0 ? "is-para" : ""}`}>
      <div className="tsl-doc-block-tools">
        <span className="tsl-muted tsl-doc-block-meta">{fmtWords(block.word_count)}</span>
        <button className="tsl-btn ghost tsl-doc-tool" title="让 AI 改写这一块" onClick={onAI}>
          AI 改写
        </button>
        <button className="tsl-btn ghost tsl-doc-tool" title="在下方插入子标题" onClick={onInsert}>
          + 子标题
        </button>
        {block.level !== 1 && (
          <button className="tsl-btn ghost tsl-doc-tool danger" title="删除这一块" onClick={onDelete}>
            删除
          </button>
        )}
        {dirty && (
          <button className="tsl-btn primary tsl-doc-tool" onClick={commit}>
            保存
          </button>
        )}
      </div>
      <textarea
        ref={ref}
        className="tsl-doc-text"
        value={value}
        placeholder="这一块还没有正文。可以直接写，或在对话里让写作 agent 落笔…"
        onChange={(e) => {
          setValue(e.target.value);
          setDirty(true);
        }}
        onBlur={commit}
        onKeyDown={(e) => {
          if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
            e.preventDefault();
            commit();
          }
        }}
      />
    </div>
  );
}

export function CanvasView({ model }: { model: StudioModel }) {
  const { state, actions } = model;
  const bb = state.ws?.blackboard;
  const blocks = useMemo(() => deriveBlocks(model), [model]);
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [preview, setPreview] = useState(false);
  const [busy, setBusy] = useState(false);

  const stats = state.document?.stats || {
    words: blocks.reduce((n, b) => n + b.word_count, 0),
    blocks: blocks.length,
    sections: blocks.filter((b) => b.level === 1).length,
    drafted: blocks.filter((b) => b.level === 1 && b.status !== "empty").length,
  };

  // 折叠：隐藏 level > 折叠点 level 的后续块，直到同级或更高级
  const visible = useMemo(() => {
    const out: DocumentBlock[] = [];
    let hideBelow = 99;
    for (const b of blocks) {
      // 段落块（level 0）永远从属于最近的标题，折叠标题时必须一起隐藏
      const effective = b.level === 0 ? 99 : b.level;
      if (effective > hideBelow) continue;
      hideBelow = 99;
      out.push(b);
      if (b.level >= 1 && collapsed.has(b.id)) hideBelow = b.level;
    }
    return out;
  }, [blocks, collapsed]);

  const headings = useMemo(() => blocks.filter((b) => b.level >= 1 && b.level <= 2), [blocks]);
  const pendingPatches = (bb?.patches || []).filter((p) => p.status === "pending");
  const reports = bb?.citation_reports || [];
  const ghostTotal = reports.reduce((n, r) => n + (r.ghost_citations?.length || 0), 0);

  const toggleCollapse = (id: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  };

  const scrollTo = (id: string) => {
    const el = document.getElementById(`blk-${id}`);
    if (el) el.scrollIntoView({ behavior: "smooth", block: "start" });
  };

  const runDetect = async () => {
    if (!window.confirm("用模型重新识别标题结构？会在画布中重建章节（已有同名章节正文保留）。")) return;
    setBusy(true);
    try {
      await actions.detectStructure(true);
    } finally {
      setBusy(false);
    }
  };

  const addSection = async () => {
    const t = window.prompt("新增章节标题：");
    if (t && t.trim()) await actions.addSection(t.trim());
  };

  const writeRemaining = async () => {
    await actions.writeDocument("把画布上还没有正文的块补成完整初稿：先保证论证链完整，再补细节；数字只能来自材料与附件。");
  };

  const aiRewrite = (b: DocumentBlock) => {
    const inst = window.prompt(
      `让 AI 改写「${b.title || b.section_id}」这一块，说明你的要求：`,
      "补足论证、保持术语一致，不要改动任何实验数字",
    );
    if (!inst) return;
    void actions.sendChat(
      `改写画布中的这一块：block_id=${b.id}（所属章节 ${b.section_id}${b.title ? "，标题 " + b.title : ""}）。要求：${inst}。请用 edit_document 的 replace_block 直接落盘，不要整篇重写。`,
      "queue",
      state.activeAttachments,
    );
    actions.toast("已交给 Lead Architect，稍后在画布查看改动");
  };

  return (
    <div className="tsl-canvas2">
      <div className="tsl-canvas2-toolbar">
        <div className="tsl-canvas2-stats">
          <strong>{bb?.title || state.document?.title || "未命名论文"}</strong>
          <span className="tsl-muted">
            {stats.sections} 节 · {stats.blocks} 块 · {fmtWords(stats.words)}
          </span>
          {ghostTotal > 0 ? (
            <span className="tsl-chip warn" title="引用核验发现的不存在引用">
              幽灵引用 {ghostTotal}
            </span>
          ) : (
            <span className="tsl-chip ok">引用已核验</span>
          )}
          {pendingPatches.length > 0 && (
            <button className="tsl-chip warn" onClick={() => setDrawerOpen(true)}>
              {pendingPatches.length} 个待审 Diff
            </button>
          )}
        </div>
        <div className="tsl-canvas2-actions">
          <button className="tsl-btn ghost" onClick={() => setCollapsed(new Set())} title="展开全部标题">
            全部展开
          </button>
          <button
            className="tsl-btn ghost"
            onClick={() => setCollapsed(new Set(blocks.filter((b) => b.level >= 1).map((b) => b.id)))}
            title="折叠全部标题"
          >
            全部折叠
          </button>
          <button className="tsl-btn ghost" onClick={() => setPreview((v) => !v)}>
            {preview ? "回到编辑" : "整篇预览"}
          </button>
          <button className="tsl-btn" disabled={busy || state.running} onClick={() => void runDetect()}>
            识别标题
          </button>
          <button className="tsl-btn" onClick={() => void addSection()}>
            + 章节
          </button>
          <button className="tsl-btn primary" disabled={state.running} onClick={() => void writeRemaining()}>
            生成未完成部分
          </button>
          <button className="tsl-btn ghost" onClick={() => setDrawerOpen((v) => !v)}>
            Diff {pendingPatches.length > 0 ? `(${pendingPatches.length})` : ""}
          </button>
        </div>
      </div>

      <div className="tsl-canvas2-body">
        <aside className="tsl-canvas2-outline tsl-scroll">
          <div className="tsl-section-title">目录（自由识别）</div>
          {headings.length === 0 && <div className="tsl-empty">还没有标题，点上方「识别标题」。</div>}
          {headings.map((b) => (
            <button
              key={b.id}
              className={`tsl-outline-row lv${Math.min(b.level, 3)}`}
              onClick={() => {
                setCollapsed((prev) => {
                  const next = new Set(prev);
                  next.delete(b.id);
                  return next;
                });
                scrollTo(b.id);
              }}
              title={`${b.title} · ${fmtWords(b.word_count)}`}
            >
              <i className={`tsl-dot ${statusDot(b.status)}`} />
              <span className="tsl-outline-title">{b.title || "（无标题）"}</span>
              <span className="tsl-outline-words">{b.word_count > 0 ? b.word_count : "—"}</span>
            </button>
          ))}
        </aside>

        <div className="tsl-canvas2-main tsl-scroll">
          {blocks.length === 0 && (
            <div className="tsl-empty">
              还没有文档结构。点上方「识别标题」让模型从材料中自由识别，或先到对话里描述论文目标。
            </div>
          )}
          {preview ? (
            <pre className="tsl-canvas2-preview">
              {blocks
                .map((b) => {
                  if (b.level === 1) return `\n## ${b.title}\n`;
                  if (b.level >= 2) return `\n${"#".repeat(b.level)} ${b.title}\n`;
                  return b.content;
                })
                .join("\n")}
            </pre>
          ) : (
            visible.map((b) => {
              const isCollapsed = collapsed.has(b.id);
              if (b.level >= 1) {
                const Tag = b.level === 1 ? "h2" : b.level === 2 ? "h3" : "h4";
                return (
                  <div key={b.id} id={`blk-${b.id}`} className={`tsl-doc-head lv${Math.min(b.level, 4)}`}>
                    <button
                      className="tsl-doc-fold"
                      title={isCollapsed ? "展开" : "折叠"}
                      onClick={() => toggleCollapse(b.id)}
                    >
                      {isCollapsed ? "▸" : "▾"}
                    </button>
                    <Tag className="tsl-doc-title">{b.title || "（无标题）"}</Tag>
                    <span className={`tsl-chip ${b.status === "empty" ? "" : "ok"}`}>
                      {b.status === "empty" ? "空" : b.status === "revised" ? "已改" : "已成稿"}
                    </span>
                    <span className="tsl-muted tsl-doc-head-meta">
                      {b.level === 1 ? `章节 ${b.section_id}` : `H${b.level}`}
                      {b.word_count > 0 ? ` · ${fmtWords(b.word_count)}` : ""}
                    </span>
                    <button
                      className="tsl-btn ghost tsl-doc-tool"
                      onClick={() => {
                        const t = window.prompt("重命名标题：", b.title);
                        if (t && t.trim()) {
                          if (b.level === 1) {
                            const sec = state.ws?.blackboard.sections.find((s) => s.id === b.section_id);
                            void actions.saveSectionContent(b.section_id, t.trim(), sec?.content || "");
                          } else {
                            void actions.insertHeading(b.id, t.trim(), b.level);
                          }
                        }
                      }}
                    >
                      重命名
                    </button>
                  </div>
                );
              }
              return (
                <div key={b.id} id={`blk-${b.id}`}>
                  <BlockEditor
                    block={b}
                    onSave={(content) => void actions.saveBlock(b.id, content)}
                    onAI={() => aiRewrite(b)}
                    onInsert={() => {
                      const t = window.prompt("子标题：");
                      if (t && t.trim()) void actions.insertHeading(b.id, t.trim(), Math.max(2, (b.level || 1) + 1));
                    }}
                    onDelete={() => {
                      if (window.confirm("删除这一块？")) void actions.deleteBlock(b.id);
                    }}
                  />
                </div>
              );
            })
          )}
        </div>

        {drawerOpen && (
          <aside className="tsl-canvas2-drawer tsl-scroll">
            <div className="tsl-section-title">
              <span>待审 Diff ({pendingPatches.length})</span>
              <button className="tsl-btn ghost tsl-doc-tool" onClick={() => setDrawerOpen(false)}>
                收起
              </button>
            </div>
            {pendingPatches.length === 0 && <div className="tsl-empty">暂无待审补丁</div>}
            {pendingPatches.map((p: SectionPatch) => (
              <div key={p.id} className="tsl-card">
                <div className="tsl-doc-diff-head">
                  <strong>{p.section_title}</strong>
                  <div className="tsl-doc-diff-actions">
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
            <div className="tsl-section-title">引用核验</div>
            {reports.length === 0 && <div className="tsl-empty">尚无核验记录</div>}
            {reports.map((r) => (
              <div key={r.section_id} className="tsl-card">
                <div className="tsl-doc-diff-head">
                  <strong>{r.section_id}</strong>
                  <span className={`tsl-chip ${r.passed ? "ok" : "warn"}`}>
                    {r.total_citations === 0 ? "无引用" : `落地率 ${(r.grounding_rate * 100).toFixed(1)}%`}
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
          </aside>
        )}
      </div>
    </div>
  );
}
