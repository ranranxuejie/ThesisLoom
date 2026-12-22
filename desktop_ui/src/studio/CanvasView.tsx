// 论文画布 v4：自由标题识别的文档树 + 可折叠目录 + 逐块编辑 + AI 落笔 + Diff 抽屉。
import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { AnnotationDrawer } from "./AnnotationDrawer";
import { addManuscriptAnnotation, translateManuscript } from "./api";
import type { StudioModel } from "./contract";
import { extractAcademicArtifacts, PaperPreview, type SelectionAnchorDraft } from "./PaperPreview";
import type { DocumentBlock } from "./types";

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

function statusMeta(status: string): { glyph: string; tone: string; label: string } {
  if (status === "revised") return { glyph: "✓", tone: "ok", label: "已修订" };
  if (status === "drafted") return { glyph: "✓", tone: "ok", label: "已成稿" };
  if (status === "drafting") return { glyph: "…", tone: "warn", label: "待补全" };
  return { glyph: "○", tone: "", label: "未开始" };
}

/** 单个正文块的编辑区：失焦/保存时写回。 */
function BlockEditor({
  block,
  sectionTitle,
  onSave,
  onAI,
  onAnnotate,
  onInsert,
  onDelete,
}: {
  block: DocumentBlock;
  sectionTitle: string;
  onSave: (content: string) => void;
  onAI: () => void;
  onAnnotate: (anchor: SelectionAnchorDraft) => void;
  onInsert: () => void;
  onDelete: () => void;
}) {
  const [value, setValue] = useState(block.content);
  const [dirty, setDirty] = useState(false);
  const [selBubble, setSelBubble] = useState<{ x: number; y: number } | null>(null);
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

  const captureCursorOrSelection = () => {
    const el = ref.current;
    const start = el ? el.selectionStart ?? 0 : 0;
    const end = el ? el.selectionEnd ?? start : start;
    const hasSel = end > start;
    const selected = hasSel ? value.slice(start, end).trim() : "";
    onAnnotate({
      section_id: block.section_id,
      section_title: sectionTitle,
      block_id: block.id,
      anchor_kind: hasSel && selected ? "selection" : "cursor",
      view_lang: "original",
      selected_text: selected,
      context_before: value.slice(Math.max(0, start - 75), start),
      context_after: value.slice(end, Math.min(value.length, end + 75)),
    });
  };

  return (
    <div className={`tsl-doc-block ${block.level === 0 ? "is-para" : ""}`}>
      <div className="tsl-doc-block-tools">
        <span className="tsl-muted tsl-doc-block-meta">{fmtWords(block.word_count)}</span>
        <button className="tsl-btn ghost tsl-doc-tool" title="在当前光标或选中文字处发起交互式批注 (Alt+M)" onClick={captureCursorOrSelection}>
          批注
        </button>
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
          setSelBubble(null);
        }}
        onMouseUp={(e) => {
          const el = ref.current;
          if (!el || el.selectionEnd <= el.selectionStart + 1) {
            setSelBubble(null);
            return;
          }
          setSelBubble({
            x: Math.max(16, Math.min(window.innerWidth - 140, e.clientX - 36)),
            y: Math.max(54, e.clientY - 44),
          });
        }}
        onBlur={() => {
          commit();
          window.setTimeout(() => setSelBubble(null), 160);
        }}
        onKeyDown={(e) => {
          if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
            e.preventDefault();
            commit();
          } else if (e.altKey && (e.key === "m" || e.key === "M")) {
            e.preventDefault();
            captureCursorOrSelection();
          }
        }}
      />
      {selBubble &&
        createPortal(
          <div
            className="tsl-float-bubble"
            style={{ top: selBubble.y, left: selBubble.x }}
            onMouseDown={(e) => e.preventDefault()}
          >
            <button
              type="button"
              className="tsl-pp-selbtn"
              onClick={() => {
                setSelBubble(null);
                captureCursorOrSelection();
              }}
            >
              批注
            </button>
          </div>,
          document.body,
        )}
    </div>
  );
}

export function CanvasView({ model }: { model: StudioModel }) {
  const { state, actions } = model;
  const bb = state.ws?.blackboard;
  const blocks = useMemo(() => deriveBlocks(model), [model]);
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerTab, setDrawerTab] = useState<"annotations" | "diff">("annotations");
  const [draftAnchor, setDraftAnchor] = useState<SelectionAnchorDraft | null>(null);
  const [activeAnnotationId, setActiveAnnotationId] = useState("");
  const [preview, setPreview] = useState(true);
  const [viewLang, setViewLang] = useState<"original" | "zh" | "bilingual">("original");
  const [translating, setTranslating] = useState(false);
  const [showGlossary, setShowGlossary] = useState(false);
  const [outlineTab, setOutlineTab] = useState<"sections" | "artifacts">("sections");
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

  // 聚合每个标题块下属所有段落块字数，解决目录字数长期显示 "—" 的问题
  const headingWords = useMemo(() => {
    const map: Record<string, number> = {};
    for (let i = 0; i < blocks.length; i++) {
      const h = blocks[i];
      if (h.level < 1) continue;
      let total = h.word_count || 0;
      for (let j = i + 1; j < blocks.length; j++) {
        const cur = blocks[j];
        if (cur.level >= 1 && cur.level <= h.level) break;
        if (cur.level === 0) total += cur.word_count || cur.content.trim().length;
      }
      map[h.id] = total;
    }
    return map;
  }, [blocks]);

  const pendingPatches = (bb?.patches || []).filter((p) => p.status === "pending");
  const annotations = bb?.annotations || [];
  const openAnnCount = annotations.filter((a) => a.status === "open").length;
  const zhMirror = bb?.translations?.zh;
  const hasZh = Boolean(zhMirror && Object.keys(zhMirror.sections || {}).length > 0);
  const glossaryEntries = useMemo(() => Object.entries(zhMirror?.glossary || {}), [zhMirror]);
  const sectionTitleMap = useMemo(() => {
    const m: Record<string, string> = {};
    for (const s of bb?.sections || []) m[s.id] = s.title;
    return m;
  }, [bb?.sections]);
  const reports = bb?.citation_reports || [];
  const ghostTotal = reports.reduce((n, r) => n + (r.ghost_citations?.length || 0), 0);
  const citedReports = reports.filter((r) => (r.total_citations || 0) > 0);
  const groundingPct =
    citedReports.length > 0
      ? Math.round(
          (citedReports.reduce((acc, r) => acc + (r.grounding_rate || 0), 0) / citedReports.length) * 100,
        )
      : null;

  const previewMarkdown = useMemo(
    () =>
      blocks
        .map((b) => {
          if (b.level === 1) return `\n<!--sec:${b.section_id}|${b.title}-->\n<!--blk:${b.id}-->\n## ${b.title}\n`;
          if (b.level >= 2) return `\n<!--blk:${b.id}-->\n${"#".repeat(Math.min(4, b.level + 1))} ${b.title}\n`;
          return b.content;
        })
        .join("\n"),
    [blocks],
  );

  const zhMarkdown = useMemo(() => {
    if (!zhMirror || !bb?.sections) return "";
    return bb.sections
      .map((s) => {
        const tr = zhMirror.sections?.[s.id];
        if (!tr || !tr.content.trim()) return "";
        const headingBlk = blocks.find((b) => b.level === 1 && b.section_id === s.id);
        const blkTag = headingBlk ? `\n<!--blk:${headingBlk.id}-->` : "";
        return `\n<!--sec:${s.id}|${tr.title || s.title}-->${blkTag}\n## ${tr.title || s.title}\n\n${tr.content}\n`;
      })
      .filter(Boolean)
      .join("\n");
  }, [zhMirror, bb?.sections, blocks]);

  const openAnnotationDraft = (anchor: SelectionAnchorDraft) => {
    setDraftAnchor(anchor);
    setDrawerTab("annotations");
    setDrawerOpen(true);
  };

  const handleQuickSaveAnnotation = async (anchor: SelectionAnchorDraft, commentText: string) => {
    const res = await addManuscriptAnnotation(state.project, { ...anchor, comment: commentText });
    await actions.refreshAnnotations();
    if (res.annotation?.id) setActiveAnnotationId(res.annotation.id);
    setDrawerTab("annotations");
    setDrawerOpen(true);
    actions.toast("已在正文标出批注角标，点击角标可随时定位");
  };

  const handleSelectAnnotationFromText = (id: string) => {
    setActiveAnnotationId(id);
    setDrawerTab("annotations");
    setDrawerOpen(true);
  };

  const handleFocusAnnotationInText = (id: string) => {
    setActiveAnnotationId(id);
    if (!preview) setPreview(true);
    window.setTimeout(() => {
      const target = document.querySelector(`.tsl-paper-preview [data-ann-id="${CSS.escape(id)}"]`);
      target?.scrollIntoView({ behavior: "smooth", block: "center" });
    }, 40);
  };

  const handleTranslate = async (force = false) => {
    if (!state.project) return;
    setTranslating(true);
    try {
      await translateManuscript(state.project, { target_lang: "zh", force }, model.runtime);
      actions.toast(force ? "已启动全篇上下文感知重译（锁定专业术语表）…" : "已启动全篇上下文感知中文对照翻译…");
      setPreview(true);
    } catch (e) {
      actions.toast(`翻译失败：${String(e)}`);
    } finally {
      setTranslating(false);
    }
  };

  const artifacts = useMemo(() => extractAcademicArtifacts(previewMarkdown), [previewMarkdown]);
  const figCount = artifacts.filter((a) => a.kind === "figure").length;
  const tblCount = artifacts.filter((a) => a.kind === "table").length;
  const eqCount = artifacts.filter((a) => a.kind === "equation").length;
  const maxSectionWords = useMemo(
    () => Math.max(1, ...headings.filter((h) => h.level === 1).map((h) => headingWords[h.id] || 0)),
    [headings, headingWords],
  );
  const abstractWords = useMemo(() => {
    const abs = headings.find((h) => /abstract|摘要/i.test(`${h.section_id} ${h.title}`));
    return abs ? headingWords[abs.id] || 0 : 0;
  }, [headings, headingWords]);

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
    actions.toast("已交给 Thesis Architect，稍后在画布查看改动");
  };

  const showOutline = !drawerOpen || (typeof window !== "undefined" && window.innerWidth >= 1520);

  return (
    <div className="tsl-canvas2">
      <div className="tsl-canvas2-toolbar">
        <div className="tsl-canvas2-stats">
          <span className="tsl-muted">
            {stats.sections} 节 · {fmtWords(stats.words)}
          </span>
          {abstractWords > 0 && (
            <span className="tsl-chip" title="摘要当前字数">
              摘要 {abstractWords} 字
            </span>
          )}
          {(figCount > 0 || tblCount > 0 || eqCount > 0) && (
            <button
              className="tsl-chip"
              title="查看论文中的图表与公式导航"
              onClick={() => setOutlineTab("artifacts")}
            >
              图 {figCount} · 表 {tblCount} · 式 {eqCount}
            </button>
          )}
          {stats.words === 0 ? (
            <span className="tsl-chip">待撰写</span>
          ) : ghostTotal > 0 ? (
            <button className="tsl-chip warn" title="点击去证据页修复幽灵引用" onClick={() => actions.setView("evidence")}>
              幽灵引用 {ghostTotal}
            </button>
          ) : groundingPct === null ? (
            <button className="tsl-chip" title="尚未执行引用核验" onClick={() => actions.setView("evidence")}>
              待核验引用
            </button>
          ) : groundingPct < 100 ? (
            <button className="tsl-chip warn" title="部分引用未能完全落地，点击查看详情" onClick={() => actions.setView("evidence")}>
               引文可解析 {groundingPct}%
            </button>
          ) : (
            <span className="tsl-chip ok">引文可解析 100%</span>
          )}
          {pendingPatches.length > 0 && (
            <button
              className="tsl-chip warn"
              onClick={() => {
                setDrawerTab("diff");
                setDrawerOpen(true);
              }}
            >
              Diff ({pendingPatches.length})
            </button>
          )}
        </div>
        <div className="tsl-canvas2-actions">
          {!preview && (
            <>
              <button className="tsl-btn ghost" onClick={() => setCollapsed(new Set())} title="展开全部标题">
                展开
              </button>
              <button
                className="tsl-btn ghost"
                onClick={() => setCollapsed(new Set(blocks.filter((b) => b.level >= 1).map((b) => b.id)))}
                title="折叠全部标题"
              >
                折叠
              </button>
            </>
          )}
          <div className="tsl-seg-mini" role="group" aria-label="中英文对照视图切换">
            <button
              type="button"
              className={viewLang === "original" ? "active" : ""}
              onClick={() => setViewLang("original")}
            >
              原文
            </button>
            <button
              type="button"
              className={viewLang === "zh" ? "active" : ""}
              disabled={!hasZh}
              title={hasZh ? "切换查看上下文感知中文对照本" : "请先点击右侧「译为中文」生成中文对照本"}
              onClick={() => {
                setPreview(true);
                setViewLang("zh");
              }}
            >
              中文译本
            </button>
            <button
              type="button"
              className={viewLang === "bilingual" ? "active" : ""}
              disabled={!hasZh}
              title={hasZh ? "左右双栏中英对照审阅" : "请先生成中文对照本"}
              onClick={() => {
                setPreview(true);
                setViewLang("bilingual");
              }}
            >
              双栏对照
            </button>
          </div>
          <button
            className="tsl-btn ghost"
            disabled={translating || state.running || stats.words === 0}
            title="利用全稿结构、术语表、原始实验材料与参考文献上下文一键生成高精度中文对照本"
            onClick={() => void handleTranslate(false)}
          >
            {translating ? "翻译中…" : hasZh ? "增量重译" : "译为中文"}
          </button>
          <button
            className="tsl-btn"
            onClick={() => {
              if (preview) setViewLang("original");
              setPreview((v) => !v);
            }}
          >
            {preview ? "分块编辑" : "学术预览"}
          </button>
          <button className="tsl-btn ghost" disabled={busy || state.running} onClick={() => void runDetect()}>
            识别标题
          </button>
          <button className="tsl-btn ghost" onClick={() => void addSection()}>
            + 章节
          </button>
          <button className="tsl-btn primary" disabled={state.running} onClick={() => void writeRemaining()}>
            生成未完成部分
          </button>
          <button
            className={`tsl-btn ${drawerOpen && drawerTab === "annotations" ? "primary" : "ghost"}`}
            onClick={() => {
              if (drawerOpen && drawerTab === "annotations") setDrawerOpen(false);
              else {
                setDrawerTab("annotations");
                setDrawerOpen(true);
              }
            }}
          >
            批注 {openAnnCount > 0 ? `(${openAnnCount})` : annotations.length > 0 ? `(${annotations.length})` : ""}
          </button>
          <button
            className={`tsl-btn ${drawerOpen && drawerTab === "diff" ? "primary" : "ghost"}`}
            onClick={() => {
              if (drawerOpen && drawerTab === "diff") setDrawerOpen(false);
              else {
                setDrawerTab("diff");
                setDrawerOpen(true);
              }
            }}
          >
            Diff {pendingPatches.length > 0 ? `(${pendingPatches.length})` : ""}
          </button>
        </div>
      </div>

      <div className={`tsl-canvas2-body ${drawerOpen ? "has-diff" : ""} ${showOutline ? "" : "no-outline"}`}>
        {showOutline && (
          <aside className="tsl-canvas2-outline tsl-scroll">
            <div className="tsl-outline-tabs">
              <button
                type="button"
                className={`tsl-outline-tab ${outlineTab === "sections" ? "active" : ""}`}
                onClick={() => setOutlineTab("sections")}
              >
                章节 ({headings.length})
              </button>
              <button
                type="button"
                className={`tsl-outline-tab ${outlineTab === "artifacts" ? "active" : ""}`}
                onClick={() => setOutlineTab("artifacts")}
              >
                图·表·式 ({artifacts.length})
              </button>
            </div>
            {outlineTab === "sections" ? (
              <>
                {headings.length === 0 && <div className="tsl-empty">还没有标题，点上方「识别标题」。</div>}
                {headings.map((b) => {
                  const wc = headingWords[b.id] || 0;
                  const pct = b.level === 1 && wc > 0 ? Math.min(100, Math.round((wc / maxSectionWords) * 100)) : 0;
                  const sm = statusMeta(b.status);
                  return (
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
                      title={`${b.title} · ${fmtWords(wc)} · ${sm.label}`}
                    >
                      <span className={`tsl-outline-state ${sm.tone}`} aria-hidden="true">
                        {sm.glyph}
                      </span>
                      <span className="tsl-outline-title-wrap">
                        <span className="tsl-outline-title">{b.title || "（无标题）"}</span>
                        {pct > 0 && (
                          <span className="tsl-outline-bar">
                            <span style={{ width: `${pct}%` }} />
                          </span>
                        )}
                      </span>
                      <span className="tsl-outline-words">{wc > 0 ? wc.toLocaleString("en-US") : "—"}</span>
                    </button>
                  );
                })}
              </>
            ) : (
              <>
                {artifacts.length === 0 && (
                  <div className="tsl-empty">正文里还没有识别到图片、三线表或独立公式。</div>
                )}
                {artifacts.map((art) => (
                  <button
                    key={art.id}
                    className="tsl-outline-row lv2"
                    onClick={() => {
                      if (!preview) setPreview(true);
                      window.setTimeout(() => {
                        document.getElementById(art.id)?.scrollIntoView({ behavior: "smooth", block: "center" });
                      }, 40);
                    }}
                    title={art.label}
                  >
                    <span className={`tsl-art-badge kind-${art.kind}`}>
                      {art.kind === "figure" ? "图" : art.kind === "table" ? "表" : "式"}
                    </span>
                    <span className="tsl-outline-title">{art.label}</span>
                  </button>
                ))}
              </>
            )}
          </aside>
        )}

        <div className="tsl-canvas2-main tsl-scroll">
          {blocks.length === 0 && (
            <div className="tsl-empty">
              还没有文档结构。点上方「识别标题」让模型从材料中自由识别，或先到对话里描述论文目标。
            </div>
          )}
          {preview ? (
            <>
              {viewLang !== "original" && hasZh && (
                <div className="tsl-zh-banner">
                  <div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
                    <span className="tsl-chip ok">上下文感知中文对照本</span>
                    {zhMirror?.context_notes && (
                      <span className="tsl-muted" style={{ fontSize: 12 }}>
                        已融合：{zhMirror.context_notes}
                      </span>
                    )}
                  </div>
                  <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
                    {glossaryEntries.length > 0 && (
                      <button className="tsl-btn ghost tsl-doc-tool" onClick={() => setShowGlossary((v) => !v)}>
                        {showGlossary ? "收起术语表" : `锁定术语表 (${glossaryEntries.length})`}
                      </button>
                    )}
                    <button className="tsl-btn ghost tsl-doc-tool" disabled={translating || state.running} onClick={() => void handleTranslate(true)}>
                      全篇重译
                    </button>
                  </div>
                </div>
              )}
              {showGlossary && viewLang !== "original" && glossaryEntries.length > 0 && (
                <div className="tsl-glossary-box">
                  {glossaryEntries.map(([en, zh]) => (
                    <span key={en} className="tsl-glossary-pill">
                      <strong>{en}</strong> → {zh}
                    </span>
                  ))}
                </div>
              )}
              {viewLang === "bilingual" && hasZh ? (
                <div className="tsl-bilingual-grid">
                  <div className="tsl-bilingual-col">
                    <div className="tsl-bilingual-head">英文原文（可划词批注）</div>
                    <PaperPreview
                      title={bb?.title || state.document?.title || ""}
                      paperCards={bb?.paper_cards || []}
                      metadata={bb?.metadata}
                      viewLang="original"
                      annotations={annotations}
                      activeAnnotationId={activeAnnotationId}
                      showCrossLangPins={false}
                      onOpenEvidence={() => actions.setView("evidence")}
                      onAnnotateSelection={openAnnotationDraft}
                      onQuickSaveAnnotation={handleQuickSaveAnnotation}
                      onSelectAnnotation={handleSelectAnnotationFromText}
                      onCopyPrompt={(txt) => {
                        void navigator.clipboard?.writeText(txt);
                        actions.toast("已复制 AI 绘图提示词");
                      }}
                      markdown={previewMarkdown}
                    />
                  </div>
                  <div className="tsl-bilingual-col">
                    <div className="tsl-bilingual-head">中文对照本（划词可在光标旁批注，AI 自动映射回英文）</div>
                    <PaperPreview
                      title={zhMirror?.title || bb?.title || ""}
                      paperCards={bb?.paper_cards || []}
                      metadata={bb?.metadata}
                      viewLang="zh"
                      annotations={annotations}
                      activeAnnotationId={activeAnnotationId}
                      showCrossLangPins={false}
                      onOpenEvidence={() => actions.setView("evidence")}
                      onAnnotateSelection={openAnnotationDraft}
                      onQuickSaveAnnotation={handleQuickSaveAnnotation}
                      onSelectAnnotation={handleSelectAnnotationFromText}
                      markdown={zhMarkdown}
                    />
                  </div>
                </div>
              ) : viewLang === "zh" && hasZh ? (
                <PaperPreview
                  title={zhMirror?.title || bb?.title || ""}
                  paperCards={bb?.paper_cards || []}
                  metadata={bb?.metadata}
                  viewLang="zh"
                  annotations={annotations}
                  activeAnnotationId={activeAnnotationId}
                  onOpenEvidence={() => actions.setView("evidence")}
                  onAnnotateSelection={openAnnotationDraft}
                  onQuickSaveAnnotation={handleQuickSaveAnnotation}
                  onSelectAnnotation={handleSelectAnnotationFromText}
                  markdown={zhMarkdown}
                />
              ) : (
                <PaperPreview
                  title={bb?.title || state.document?.title || ""}
                  paperCards={bb?.paper_cards || []}
                  metadata={bb?.metadata}
                  viewLang="original"
                  annotations={annotations}
                  activeAnnotationId={activeAnnotationId}
                  onOpenEvidence={() => actions.setView("evidence")}
                  onAnnotateSelection={openAnnotationDraft}
                  onQuickSaveAnnotation={handleQuickSaveAnnotation}
                  onSelectAnnotation={handleSelectAnnotationFromText}
                  onCopyPrompt={(txt) => {
                    void navigator.clipboard?.writeText(txt);
                    actions.toast("已复制 AI 绘图提示词");
                  }}
                  markdown={previewMarkdown}
                />
              )}
            </>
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
                    sectionTitle={sectionTitleMap[b.section_id] || b.title || b.section_id}
                    onSave={(content) => void actions.saveBlock(b.id, content)}
                    onAI={() => aiRewrite(b)}
                    onAnnotate={openAnnotationDraft}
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
          <AnnotationDrawer
            project={state.project}
            runtime={model.runtime}
            running={state.running}
            activeTab={drawerTab}
            onTabChange={setDrawerTab}
            onClose={() => setDrawerOpen(false)}
            annotations={annotations}
            activeAnnotationId={activeAnnotationId}
            pendingPatches={pendingPatches}
            reports={reports}
            draftAnchor={draftAnchor}
            onClearDraft={() => setDraftAnchor(null)}
            onFocusInText={handleFocusAnnotationInText}
            onDecidePatch={actions.decidePatch}
            onRefresh={() => void actions.refreshAnnotations()}
            onToast={actions.toast}
          />
        )}
      </div>
    </div>
  );
}
