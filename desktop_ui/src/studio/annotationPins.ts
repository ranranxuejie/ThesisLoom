import type { ManuscriptAnnotation } from "./types";

function isSkippableNode(node: Node): boolean {
  const el = node.parentElement;
  if (!el) return true;
  return Boolean(el.closest(".katex, .katex-display, button, .tsl-pp-ann-pin, .tsl-pp-cite, script, style"));
}

function makePin(annId: string, num: number, isActive: boolean, isCursor: boolean): HTMLButtonElement {
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = `tsl-pp-ann-pin${isActive ? " active" : ""}${isCursor ? " is-cursor" : ""}`;
  btn.setAttribute("data-ann-id", annId);
  btn.setAttribute("title", `定位到右侧批注 #${num}`);
  btn.textContent = `#${num}`;
  return btn;
}

function findTextMatch(root: Element, needle: string): { node: Text; start: number; end: number } | null {
  const clean = needle.trim();
  if (!clean) return null;
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  let cur: Node | null;
  // Pass 1: exact substring match inside a text node
  while ((cur = walker.nextNode())) {
    if (isSkippableNode(cur)) continue;
    const txt = cur.textContent || "";
    const idx = txt.indexOf(clean);
    if (idx >= 0) return { node: cur as Text, start: idx, end: idx + clean.length };
  }
  // Pass 2: shorter prefix or suffix chunk if selection spanned inline markup / KaTeX math
  if (clean.length > 10) {
    const chunks = [clean.slice(0, 22).trim(), clean.slice(-14).trim(), clean.slice(-8).trim()].filter(
      (c) => c.length >= 4,
    );
    for (const chunk of chunks) {
      const w2 = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
      while ((cur = w2.nextNode())) {
        if (isSkippableNode(cur)) continue;
        const txt = cur.textContent || "";
        const idx = txt.indexOf(chunk);
        if (idx >= 0) return { node: cur as Text, start: idx, end: idx + chunk.length };
      }
    }
  }
  return null;
}

/**
 * Safely annotates rendered PaperPreview DOM with inline highlight spans & clickable `#N` pins.
 * Never mutates KaTeX or citation buttons; cleans previous pins before re-applying.
 */
export function applyInlineAnnotationPins(
  article: HTMLElement | null,
  annotations: ManuscriptAnnotation[],
  viewLang: "original" | "zh",
  activeAnnotationId: string,
  showCrossLangFallback = true,
): void {
  if (!article) return;

  // Unwrap previous marks & remove previous pins cleanly
  article.querySelectorAll(".tsl-pp-ann-pin").forEach((el) => el.remove());
  article.querySelectorAll("mark.tsl-pp-ann-hl").forEach((mark) => {
    const parent = mark.parentNode;
    if (!parent) return;
    while (mark.firstChild) parent.insertBefore(mark.firstChild, mark);
    parent.removeChild(mark);
    parent.normalize();
  });

  if (!annotations.length) return;

  annotations.forEach((ann, idx) => {
    const num = idx + 1;
    const isActive = ann.id === activeAnnotationId;
    const secRoot =
      (ann.section_id
        ? article.querySelector(`section[data-section-id="${CSS.escape(ann.section_id)}"]`)
        : null) || article;

    const sameLang = (ann.view_lang || "original") === viewLang;
    if (!sameLang && !showCrossLangFallback) return;

    // 1. Try highlighting selected text directly in the DOM
    if (sameLang && ann.selected_text && ann.selected_text.trim().length >= 2) {
      const m = findTextMatch(secRoot, ann.selected_text);
      if (m) {
        const range = document.createRange();
        range.setStart(m.node, m.start);
        range.setEnd(m.node, m.end);
        const mark = document.createElement("mark");
        mark.className = `tsl-pp-ann-hl${isActive ? " active" : ""}`;
        mark.setAttribute("data-ann-id", ann.id);
        mark.setAttribute("title", `点击定位右侧批注 #${num}`);
        range.surroundContents(mark);
        mark.appendChild(makePin(ann.id, num, isActive, false));
        return;
      }
    }

    // 2. For cursor-point annotations (or cross-language mirror), try anchoring via context_before/context_after
    if (sameLang) {
      const ctxBefore = (ann.context_before || "").trim().slice(-24);
      const ctxAfter = (ann.context_after || "").trim().slice(0, 24);
      const m = (ctxBefore && findTextMatch(secRoot, ctxBefore)) || (ctxAfter && findTextMatch(secRoot, ctxAfter));
      if (m) {
        const range = document.createRange();
        const offset = ctxBefore && (m.node.textContent || "").slice(m.start, m.end) === ctxBefore ? m.end : m.start;
        range.setStart(m.node, offset);
        range.collapse(true);
        range.insertNode(makePin(ann.id, num, isActive, true));
        return;
      }
    }

    // 3. Clean fallback: place a numbered pin right on the target section heading (or first paragraph)
    const anchorTarget = secRoot.querySelector("h2, h3, p");
    if (anchorTarget) {
      anchorTarget.appendChild(makePin(ann.id, num, isActive, true));
    }
  });
}
