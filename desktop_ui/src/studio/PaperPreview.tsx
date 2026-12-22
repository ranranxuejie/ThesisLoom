// 学术论文排版预览：支持论文出版头信息、Markdown 标题/三线表/Python 实景图/占位符卡片、KaTeX 公式、以及可点击 [cite:key] 文献悬浮卡片。
import { useEffect, useMemo, useRef, useState, type MouseEvent as ReactMouseEvent } from "react";
import { createPortal } from "react-dom";
import katex from "katex";
import "katex/dist/katex.min.css";
import { applyInlineAnnotationPins } from "./annotationPins";
import { API_BASE_URL } from "./api";
import {
  extractEquationTag,
  findPlainDisplayBlock,
  findPlainMathIsland,
  plainMathToLatex,
  type PlainDisplayBlock,
} from "./mathText";
import type { ManuscriptAnnotation, PaperCard, PaperMetadata } from "./types";

export interface SelectionAnchorDraft {
  section_id: string;
  section_title: string;
  block_id?: string;
  anchor_kind: "selection" | "cursor";
  view_lang: "original" | "zh";
  selected_text: string;
  context_before: string;
  context_after: string;
}

export interface AcademicArtifactItem {
  id: string;
  kind: "figure" | "table" | "equation";
  label: string;
}

/** 从论文 Markdown 中提取所有图、表、独立公式，用于画布左侧「图·表·式」学术大纲导航。 */
export function extractAcademicArtifacts(md: string): AcademicArtifactItem[] {
  const out: AcademicArtifactItem[] = [];
  const lines = md.replace(/\r\n/g, "\n").split("\n");
  let figN = 0;
  let tblN = 0;
  let eqN = 0;
  for (let i = 0; i < lines.length; i++) {
    const t = lines[i].trim();
    if (!t) continue;
    const imgM = /^!\[([^\]]*)\]\(([^)]+)\)$/.exec(t);
    if (imgM) {
      figN++;
      out.push({ id: `fig-${figN}`, kind: "figure", label: (imgM[1] || `Figure ${figN}`).slice(0, 48) });
      continue;
    }
    if (t.startsWith(">") && t.includes("图片占位符")) {
      figN++;
      const clean = t.replace(/^>\s*/, "").replace(/\*\*/g, "").slice(0, 48);
      out.push({ id: `fig-${figN}`, kind: "figure", label: clean || `Figure ${figN}` });
      while (i + 1 < lines.length && lines[i + 1].trim().startsWith(">")) i++;
      continue;
    }
    if (t.includes("|") && i + 1 < lines.length && isTableSep(lines[i + 1])) {
      tblN++;
      const prev = i > 0 ? lines[i - 1].trim().replace(/[*#_]/g, "") : "";
      const lbl = /^(Table|表)\s*\d+/i.test(prev) ? prev.slice(0, 48) : `Table ${tblN} (${splitTableRow(t).slice(0, 2).join(" / ")})`;
      out.push({ id: `tbl-${tblN}`, kind: "table", label: lbl.slice(0, 48) });
      i += 2;
      while (i < lines.length && lines[i].trim().includes("|") && lines[i].trim() !== "") i++;
      i--;
      continue;
    }
    if (t.startsWith("$$") || t.startsWith("\\[")) {
      eqN++;
      const closeTok = t.startsWith("\\[") ? "\\]" : "$$";
      const rest = t.slice(2);
      let rawTex = rest.includes(closeTok) ? rest.slice(0, rest.indexOf(closeTok)) : rest;
      if (!rest.includes(closeTok)) {
        while (i + 1 < lines.length && !lines[i + 1].includes(closeTok)) {
          i++;
          rawTex += " " + lines[i].trim();
        }
        if (i + 1 < lines.length) i++;
      }
      const tagged = extractEquationTag(rawTex);
      out.push({
        id: `eq-${eqN}`,
        kind: "equation",
        label: `Eq. (${tagged.tag || eqN}) ${tagged.tex.replace(/\s+/g, " ").slice(0, 32)}`,
      });
      continue;
    }
    const plainBlock = findPlainDisplayBlock(lines, i);
    if (plainBlock) {
      eqN++;
      out.push({
        id: `eq-${eqN}`,
        kind: "equation",
        label: `${plainBlock.tag ? `Eq. (${plainBlock.tag})` : `Eq. ${eqN}`} ${plainBlock.tex.replace(/\s+/g, " ").slice(0, 32)}`,
      });
      i = plainBlock.endLine;
    }
  }
  return out;
}

function resolveImgSrc(src: string): string {
  const s = src.trim();
  if (s.startsWith("/api/")) return `${API_BASE_URL}${s}`;
  return s;
}

function escHtml(s: string): string {
  return s
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function renderKatex(tex: string, displayMode: boolean): string {
  try {
    return katex.renderToString(tex.trim(), {
      displayMode,
      throwOnError: false,
      strict: "ignore",
      trust: false,
    });
  } catch {
    return `<code>${escHtml(tex)}</code>`;
  }
}

function tryRenderKatex(tex: string, displayMode: boolean): string | null {
  try {
    return katex.renderToString(tex.trim(), {
      displayMode,
      throwOnError: true,
      strict: "ignore",
      trust: false,
    });
  } catch {
    return null;
  }
}

function renderDisplayMath(
  tex: string,
  eqNo: number,
  tag?: string,
  note?: string,
): string | null {
  const rendered = tryRenderKatex(tex, true);
  if (!rendered) return null;
  const number = tag ? `<span class="tsl-pp-eq-num">(${escHtml(tag)})</span>` : "";
  const noteHtml = note ? `<span class="tsl-pp-math-note">（${escHtml(note)}）</span>` : "";
  return `<div id="eq-${eqNo}" class="tsl-pp-math-block"><div class="tsl-pp-math-inner">${rendered}${noteHtml}</div>${number}</div>`;
}

function renderPlainDisplayBlock(block: PlainDisplayBlock, eqNo: number): string | null {
  const converted = block.tex
    .split("\n")
    .map((line) => plainMathToLatex(line))
    .filter(Boolean);
  if (!converted.length) return null;
  const body =
    converted.length > 1
      ? `\\begin{gathered}${converted.join(" \\\\ ")}\\end{gathered}`
      : converted[0];
  return renderDisplayMath(body, eqNo, block.tag, block.note);
}

function renderExplicitDisplayBlock(tex: string, eqNo: number): string {
  const tagged = extractEquationTag(tex);
  const number = tagged.tag || String(eqNo);
  return `<div id="eq-${eqNo}" class="tsl-pp-math-block"><div class="tsl-pp-math-inner">${renderKatex(tagged.tex, true)}</div><span class="tsl-pp-eq-num">(${escHtml(number)})</span></div>`;
}

/** 行内渲染：先提取行内公式 $...$ / \(...\) 与行内代码 `...`，再处理加粗、斜体与可点击 [cite:...]。 */
function renderInline(raw: string, knownCiteKeys?: Set<string>): string {
  const stash: string[] = [];
  const hold = (html: string) => {
    const idx = stash.length;
    stash.push(html);
    return `\uE000${idx}\uE001`;
  };

  let s = raw;
  s = s.replace(/`([^`\n]+)`/g, (_, code: string) => hold(`<code>${escHtml(code)}</code>`));
  s = s.replace(/\\\((.+?)\\\)/g, (_, tex: string) => hold(renderKatex(tex, false)));
  s = s.replace(/\$([^$\n]+?)\$/g, (_, tex: string) => hold(renderKatex(tex, false)));
  s = s.replace(/\[cite:([^\]]+)\]/g, (_, key: string) => {
    const k = key.trim();
    const cls = knownCiteKeys && !knownCiteKeys.has(k.toLowerCase()) ? "tsl-pp-cite is-missing" : "tsl-pp-cite";
    return hold(
      `<button type="button" class="${cls}" data-cite-key="${escHtml(k)}" title="点击查看文献卡片">[${escHtml(k)}]</button>`,
    );
  });
  // 保护 URL，避免其中的下划线、等号被历史纯文本公式兼容层误识别。
  s = s.replace(/https?:\/\/[^\s<>)]+/g, (url: string) => hold(escHtml(url)));

  let withMath = "";
  let cursor = 0;
  while (cursor < s.length) {
    const island = findPlainMathIsland(s, cursor);
    if (island) {
      const rendered = tryRenderKatex(plainMathToLatex(island.text), false);
      if (rendered) {
        withMath += s.slice(cursor, island.start) + hold(rendered);
        cursor = island.end;
        continue;
      }
    }
    withMath += s[cursor];
    cursor++;
  }
  s = escHtml(withMath);
  s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
  s = s.replace(/(^|[^*])\*([^*]+)\*(?!\*)/g, "$1<em>$2</em>");

  return s.replace(/\uE000(\d+)\uE001/g, (_, i: string) => stash[Number(i)] ?? "");
}

function isTableSep(line: string): boolean {
  return /^\|?(\s*:?-{2,}:?\s*\|)+\s*:?-{2,}:?\s*\|?$/.test(line.trim());
}

function splitTableRow(line: string): string[] {
  return line
    .trim()
    .replace(/^\|/, "")
    .replace(/\|$/, "")
    .split("|")
    .map((c) => c.trim());
}

function markdownToAcademicHtml(
  title: string,
  md: string,
  knownCiteKeys?: Set<string>,
  metadata?: PaperMetadata,
): string {
  const out: string[] = [];
  if (metadata?.target_venue?.trim()) {
    out.push(`<div class="tsl-pp-venue-banner">${escHtml(metadata.target_venue.trim())}</div>`);
  }
  if (title.trim()) {
    out.push(`<h1 class="tsl-pp-title">${renderInline(title, knownCiteKeys)}</h1>`);
  }
  if (metadata?.authors?.length) {
    const au = metadata.authors
      .map(
        (a) =>
          `${escHtml(a.name)}${a.affiliation_id ? `<sup>${escHtml(a.affiliation_id)}</sup>` : ""}${a.corresponding ? "<sup>*</sup>" : ""}`,
      )
      .join(", ");
    out.push(`<div class="tsl-pp-authors">${au}</div>`);
  }
  if (metadata?.affiliations?.length) {
    const af = metadata.affiliations
      .map((a) => `<span><sup>${escHtml(a.id)}</sup> ${escHtml([a.department, a.institution, a.city].filter(Boolean).join(", "))}</span>`)
      .join(" &nbsp;·&nbsp; ");
    out.push(`<div class="tsl-pp-affs">${af}</div>`);
  }
  if (metadata?.keywords?.length) {
    out.push(`<div class="tsl-pp-keywords"><strong>Keywords:</strong> ${escHtml(metadata.keywords.join(" · "))}</div>`);
  }
  const lines = md.replace(/\r\n/g, "\n").split("\n");
  let i = 0;
  let figN = 0;
  let tblN = 0;
  let eqN = 0;
  let openSec = false;

  while (i < lines.length) {
    const line = lines[i];
    const trimmed = line.trim();

    if (!trimmed) {
      i++;
      continue;
    }

    // 章节容器注释 <!--sec:id|title-->，供划词批注精准定位所属章节
    const sm = /^<!--sec:([^|>]+)\|([^>]*)-->$/.exec(trimmed);
    if (sm) {
      if (openSec) out.push("</section>");
      out.push(`<section class="tsl-pp-sec" data-section-id="${escHtml(sm[1].trim())}" data-section-title="${escHtml(sm[2].trim())}">`);
      openSec = true;
      i++;
      continue;
    }

    // Markdown 真实科研图片 ![caption](url)
    const imgM = /^!\[([^\]]*)\]\(([^)]+)\)$/.exec(trimmed);
    if (imgM) {
      figN++;
      const cap = imgM[1] || `Figure ${figN}`;
      const src = resolveImgSrc(imgM[2]);
      out.push(
        `<figure id="fig-${figN}" class="tsl-pp-figure"><img src="${escHtml(src)}" alt="${escHtml(cap)}" loading="lazy" /><figcaption>${renderInline(cap, knownCiteKeys)}</figcaption></figure>`,
      );
      i++;
      continue;
    }

    // 块级公式 $$ ... $$ 或 \[ ... \]
    if (trimmed.startsWith("$$") || trimmed.startsWith("\\[")) {
      eqN++;
      const isBracket = trimmed.startsWith("\\[");
      const closeTok = isBracket ? "\\]" : "$$";
      const rest = trimmed.slice(2);
      if (rest.includes(closeTok)) {
        const tex = rest.slice(0, rest.indexOf(closeTok));
        out.push(renderExplicitDisplayBlock(tex, eqN));
        i++;
        continue;
      }
      const buf: string[] = [rest];
      i++;
      while (i < lines.length && !lines[i].includes(closeTok)) {
        buf.push(lines[i]);
        i++;
      }
      if (i < lines.length) {
        buf.push(lines[i].slice(0, lines[i].indexOf(closeTok)));
        i++;
      }
      out.push(renderExplicitDisplayBlock(buf.join("\n"), eqN));
      continue;
    }

    // 块锚点注释（由 CanvasView 注入，供预览模式下左侧目录平滑跳转）
    const am = /^<!--blk:([^>]+)-->$/.exec(trimmed);
    if (am) {
      const anchorId = escHtml(am[1].trim());
      i++;
      while (i < lines.length && lines[i].trim() === "") i++;
      if (i < lines.length) {
        const hm2 = /^(#{1,8})\s+(.+)$/.exec(lines[i].trim());
        if (hm2) {
          const lv = Math.min(4, Math.max(2, hm2[1].length));
          const cleanHeading = hm2[2].replace(/^#+\s*/, "");
          out.push(`<h${lv} id="blk-${anchorId}">${renderInline(cleanHeading, knownCiteKeys)}</h${lv}>`);
          i++;
          continue;
        }
      }
      out.push(`<div id="blk-${anchorId}"></div>`);
      continue;
    }

    // 标题（兼容误生成的 5–8 级井号标题，统一收敛为 h2–h4）
    const hm = /^(#{1,8})\s+(.+)$/.exec(trimmed);
    if (hm) {
      const lv = Math.min(4, Math.max(2, hm[1].length));
      const cleanHeading = hm[2].replace(/^#+\s*/, "");
      out.push(`<h${lv}>${renderInline(cleanHeading, knownCiteKeys)}</h${lv}>`);
      i++;
      continue;
    }

    // 引用块 / 图片占位符卡片
    if (trimmed.startsWith(">")) {
      const qLines: string[] = [];
      while (i < lines.length && lines[i].trim().startsWith(">")) {
        qLines.push(lines[i].trim().replace(/^>\s?/, ""));
        i++;
      }
      const joined = qLines.join("\n");
      const isFig = joined.includes("图片占位符");
      let copyBtn = "";
      if (isFig) {
        figN++;
        const pm = /`([^`]+)`/.exec(joined);
        const promptRaw = pm ? pm[1] : joined;
        copyBtn = `<button type="button" class="tsl-btn ghost tsl-fig-copy" data-copy-prompt="${escHtml(promptRaw)}">⧉ 复制绘图提示词</button>`;
      }
      const body = qLines
        .filter((l) => l.trim() !== "")
        .map((l) => `<p style="margin:0 0 6px">${renderInline(l.replace(/^[-*]\s+/, "• "), knownCiteKeys)}</p>`)
        .join("");
      out.push(`<blockquote ${isFig ? `id="fig-${figN}" ` : ""}class="${isFig ? "tsl-pp-figbox" : ""}">${body}${copyBtn}</blockquote>`);
      continue;
    }

    // GFM 三线表
    if (trimmed.includes("|") && i + 1 < lines.length && isTableSep(lines[i + 1])) {
      tblN++;
      const headers = splitTableRow(lines[i]);
      i += 2;
      const rows: string[][] = [];
      while (i < lines.length && lines[i].trim().includes("|") && lines[i].trim() !== "") {
        rows.push(splitTableRow(lines[i]));
        i++;
      }
      const thead = `<thead><tr>${headers.map((h) => `<th>${renderInline(h, knownCiteKeys)}</th>`).join("")}</tr></thead>`;
      const tbody = `<tbody>${rows
        .map((r) => `<tr>${r.map((c) => `<td>${renderInline(c, knownCiteKeys)}</td>`).join("")}</tr>`)
        .join("")}</tbody>`;
      out.push(`<table id="tbl-${tblN}" class="tsl-pp-table">${thead}${tbody}</table>`);
      continue;
    }

    // 无序列表
    if (/^[-*+]\s+/.test(trimmed)) {
      const items: string[] = [];
      while (i < lines.length && /^[-*+]\s+/.test(lines[i].trim())) {
        items.push(`<li>${renderInline(lines[i].trim().replace(/^[-*+]\s+/, ""), knownCiteKeys)}</li>`);
        i++;
      }
      out.push(`<ul>${items.join("")}</ul>`);
      continue;
    }

    // 历史稿件中未带 $$ 定界符的独立公式（含以 (11) 结尾的多行公式）
    const plainBlock = findPlainDisplayBlock(lines, i);
    if (plainBlock) {
      const blockNo = eqN + 1;
      const rendered = renderPlainDisplayBlock(plainBlock, blockNo);
      if (rendered) {
        eqN = blockNo;
        out.push(rendered);
        i = plainBlock.endLine + 1;
        continue;
      }
    }

    // 普通段落
    const pLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== "" &&
      !/^(<!--blk:|<!--sec:|#{1,8}\s|\$\$|\\\[|>|[-*+]\s|!\[)/.test(lines[i].trim()) &&
      !(lines[i].trim().includes("|") && i + 1 < lines.length && isTableSep(lines[i + 1]))
    ) {
      pLines.push(lines[i].trim());
      i++;
    }
    out.push(`<p>${renderInline(pLines.join(" "), knownCiteKeys)}</p>`);
  }
  if (openSec) out.push("</section>");

  return out.join("\n");
}

export function PaperPreview({
  title,
  markdown,
  paperCards = [],
  metadata,
  viewLang = "original",
  annotations = [],
  activeAnnotationId = "",
  showCrossLangPins = true,
  onCopyPrompt,
  onOpenEvidence,
  onAnnotateSelection,
  onQuickSaveAnnotation,
  onSelectAnnotation,
}: {
  title: string;
  markdown: string;
  paperCards?: PaperCard[];
  metadata?: PaperMetadata;
  viewLang?: "original" | "zh";
  annotations?: ManuscriptAnnotation[];
  activeAnnotationId?: string;
  showCrossLangPins?: boolean;
  onCopyPrompt?: (prompt: string) => void;
  onOpenEvidence?: () => void;
  onAnnotateSelection?: (anchor: SelectionAnchorDraft) => void;
  onQuickSaveAnnotation?: (anchor: SelectionAnchorDraft, comment: string) => Promise<void>;
  onSelectAnnotation?: (id: string) => void;
}) {
  const [activeCite, setActiveCite] = useState<string | null>(null);
  const [floatSel, setFloatSel] = useState<{
    x: number;
    y: number;
    editing: boolean;
    comment: string;
    saving: boolean;
    anchor: SelectionAnchorDraft;
  } | null>(null);
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const articleRef = useRef<HTMLElement | null>(null);
  const bubbleInputRef = useRef<HTMLTextAreaElement | null>(null);
  const cardByKey = useMemo(() => {
    const map = new Map<string, PaperCard>();
    for (const c of paperCards) {
      if (c.cite_key) map.set(c.cite_key.toLowerCase().trim(), c);
    }
    return map;
  }, [paperCards]);
  const knownKeys = useMemo(() => new Set(cardByKey.keys()), [cardByKey]);
  const html = useMemo(
    () => markdownToAcademicHtml(title, markdown, paperCards.length ? knownKeys : undefined, metadata),
    [title, markdown, knownKeys, paperCards.length, metadata],
  );
  const selectedCard = activeCite ? cardByKey.get(activeCite.toLowerCase()) || null : null;

  useEffect(() => {
    applyInlineAnnotationPins(articleRef.current, annotations, viewLang, activeAnnotationId, showCrossLangPins);
  }, [html, annotations, viewLang, activeAnnotationId, showCrossLangPins]);

  useEffect(() => {
    if (!floatSel) return;
    const onDown = (ev: MouseEvent) => {
      const target = ev.target as HTMLElement | null;
      if (target?.closest(".tsl-float-bubble")) return;
      setFloatSel(null);
    };
    window.addEventListener("mousedown", onDown);
    return () => window.removeEventListener("mousedown", onDown);
  }, [Boolean(floatSel)]);

  const handleMouseUp = (e: ReactMouseEvent<HTMLElement>) => {
    if ((!onAnnotateSelection && !onQuickSaveAnnotation) || !wrapRef.current) return;
    const sel = window.getSelection();
    if (!sel || sel.isCollapsed || sel.rangeCount === 0) return;
    const text = sel.toString().trim();
    if (text.length < 2) return;
    const range = sel.getRangeAt(0);
    if (!wrapRef.current.contains(range.commonAncestorContainer)) return;
    const el =
      range.startContainer.nodeType === Node.ELEMENT_NODE
        ? (range.startContainer as HTMLElement)
        : range.startContainer.parentElement;
    const secEl = el?.closest("[data-section-id]") as HTMLElement | null;
    const blockEl = el?.closest("p, li, td, th, h2, h3, h4, blockquote") as HTMLElement | null;
    const fullText = (blockEl?.textContent || "").trim();
    const pos = fullText.indexOf(text);
    const contextBefore = pos > 0 ? fullText.slice(Math.max(0, pos - 70), pos) : "";
    const contextAfter = pos >= 0 ? fullText.slice(pos + text.length, pos + text.length + 70) : "";

    const rect = range.getBoundingClientRect();
    const rawX = e.clientX > 0 ? e.clientX : rect.right;
    const rawY = e.clientY > 0 ? e.clientY : rect.top;
    const x = Math.max(16, Math.min(window.innerWidth - 280, rawX - 38));
    const y = Math.max(54, Math.min(window.innerHeight - 160, rawY - 46));
    setFloatSel({
      x,
      y,
      editing: false,
      comment: "",
      saving: false,
      anchor: {
        section_id: secEl?.getAttribute("data-section-id") || "",
        section_title: secEl?.getAttribute("data-section-title") || "",
        anchor_kind: "selection",
        view_lang: viewLang,
        selected_text: text,
        context_before: contextBefore,
        context_after: contextAfter,
      },
    });
  };

  const submitQuickBubble = async () => {
    if (!floatSel || !floatSel.comment.trim() || !onQuickSaveAnnotation) return;
    setFloatSel((prev) => (prev ? { ...prev, saving: true } : null));
    try {
      await onQuickSaveAnnotation(floatSel.anchor, floatSel.comment.trim());
      setFloatSel(null);
      window.getSelection()?.removeAllRanges();
    } catch {
      setFloatSel((prev) => (prev ? { ...prev, saving: false } : null));
    }
  };

  return (
    <div className="tsl-pp-wrap" ref={wrapRef}>
      {floatSel &&
        createPortal(
          <div
            className={`tsl-float-bubble${floatSel.editing ? " is-open" : ""}`}
            style={{ top: floatSel.y, left: floatSel.x }}
            onMouseDown={(e) => e.stopPropagation()}
          >
            {!floatSel.editing ? (
              <button
                type="button"
                className="tsl-pp-selbtn"
                onMouseDown={(e) => e.preventDefault()}
                onClick={() => {
                  if (onQuickSaveAnnotation) {
                    setFloatSel((prev) => (prev ? { ...prev, editing: true } : null));
                    window.setTimeout(() => bubbleInputRef.current?.focus(), 30);
                  } else if (onAnnotateSelection) {
                    onAnnotateSelection(floatSel.anchor);
                    setFloatSel(null);
                    window.getSelection()?.removeAllRanges();
                  }
                }}
              >
                批注
              </button>
            ) : (
              <div className="tsl-float-pop">
                <textarea
                  ref={bubbleInputRef}
                  className="tsl-input tsl-float-input"
                  placeholder="输入修改意见（Ctrl+Enter 保存）…"
                  value={floatSel.comment}
                  onChange={(e) => setFloatSel((prev) => (prev ? { ...prev, comment: e.target.value } : null))}
                  onKeyDown={(e) => {
                    if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
                      e.preventDefault();
                      void submitQuickBubble();
                    } else if (e.key === "Escape") {
                      setFloatSel(null);
                    }
                  }}
                />
                <div className="tsl-float-actions">
                  <button type="button" className="tsl-btn ghost tsl-doc-tool" onClick={() => setFloatSel(null)}>
                    取消
                  </button>
                  <button
                    type="button"
                    className="tsl-btn primary tsl-doc-tool"
                    disabled={floatSel.saving || !floatSel.comment.trim()}
                    onClick={() => void submitQuickBubble()}
                  >
                    {floatSel.saving ? "保存…" : "保存批注"}
                  </button>
                </div>
              </div>
            )}
          </div>,
          document.body,
        )}
      {activeCite && (
        <div className="tsl-pp-cite-popover" role="dialog" aria-label="文献引用详情">
          <div className="tsl-pp-cite-pop-head">
            <span className={`tsl-chip ${selectedCard ? "ok" : "warn"}`}>
              [{activeCite}] {selectedCard ? "文献库条目" : "未在文献库中找到"}
            </span>
            <button type="button" className="tsl-btn ghost tsl-doc-tool" onClick={() => setActiveCite(null)}>
              ✕
            </button>
          </div>
          {selectedCard ? (
            <>
              <div className="tsl-pp-cite-pop-title">{selectedCard.title}</div>
              <div className="tsl-muted" style={{ fontSize: 12 }}>
                {selectedCard.authors} {selectedCard.year ? `(${selectedCard.year})` : ""}
                {selectedCard.venue ? ` · ${selectedCard.venue}` : ""}
              </div>
              {selectedCard.key_findings && (
                <div className="tsl-pp-cite-pop-body">{selectedCard.key_findings}</div>
              )}
              <div className="tsl-pp-cite-pop-actions">
                {selectedCard.url && (
                  <a className="tsl-btn ghost tsl-doc-tool" href={selectedCard.url} target="_blank" rel="noreferrer">
                    查看原文 ↗
                  </a>
                )}
                {onOpenEvidence && (
                  <button type="button" className="tsl-btn ghost tsl-doc-tool" onClick={onOpenEvidence}>
                    在证据库打开
                  </button>
                )}
              </div>
            </>
          ) : (
            <div className="tsl-pp-cite-pop-body">
              当前项目文献卡片中未查到 <code>{activeCite}</code>（潜在幽灵引用）。
              {onOpenEvidence && (
                <button type="button" className="tsl-btn primary tsl-doc-tool" style={{ marginLeft: 8 }} onClick={onOpenEvidence}>
                  去证据库补录或核验
                </button>
              )}
            </div>
          )}
        </div>
      )}
      <article
        ref={articleRef}
        className="tsl-paper-preview"
        dangerouslySetInnerHTML={{ __html: html }}
        onMouseUp={handleMouseUp}
        onClick={(e) => {
          const annEl = (e.target as HTMLElement).closest("[data-ann-id]") as HTMLElement | null;
          if (annEl && onSelectAnnotation) {
            const aid = annEl.getAttribute("data-ann-id") || "";
            if (aid) {
              onSelectAnnotation(aid);
              return;
            }
          }
          const citeEl = (e.target as HTMLElement).closest("[data-cite-key]") as HTMLElement | null;
          if (citeEl) {
            const k = citeEl.getAttribute("data-cite-key") || "";
            if (k) setActiveCite((prev) => (prev === k ? null : k));
            return;
          }
          const btn = (e.target as HTMLElement).closest("[data-copy-prompt]") as HTMLElement | null;
          if (!btn) return;
          const txt = btn.getAttribute("data-copy-prompt") || "";
          if (!txt) return;
          if (onCopyPrompt) onCopyPrompt(txt);
          else void navigator.clipboard?.writeText(txt);
        }}
      />
    </div>
  );
}
