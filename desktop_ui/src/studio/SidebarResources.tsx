import { useEffect, useState } from "react";
import type { StudioModel } from "./contract";
import type { Attachment, SectionDoc } from "./types";
import "./sidebar-resources.css";

const OPEN_KEY = "thesisloom:sidebar-resources-open";

const KIND_LABEL: Record<string, string> = {
  pdf: "PDF",
  docx: "Word",
  pptx: "PPT",
  xlsx: "Excel",
  md: "Markdown",
  txt: "文本",
  csv: "表格",
  tex: "LaTeX",
  json: "JSON",
  bib: "BibTeX",
  html: "HTML",
  code: "代码",
  image: "图片",
  other: "文件",
};

function formatBytes(n: number): string {
  if (!n) return "0 B";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

function sectionMeta(section: SectionDoc): string {
  if (section.word_count > 0) return `${section.word_count.toLocaleString("en-US")} 字`;
  if (section.status === "drafting") return "撰写中";
  return "待撰写";
}

function attachmentThumb(a: Attachment): string {
  const ext = (a.ext || "").replace(/^\./, "").toUpperCase();
  if (ext) return ext.slice(0, 4);
  const kind = (a.kind || "").toLowerCase();
  if (kind === "pdf") return "PDF";
  if (kind === "image") return "IMG";
  if (kind === "code") return "CODE";
  return (KIND_LABEL[kind] || "FILE").slice(0, 4).toUpperCase();
}

export function SidebarResources({ model }: { model: StudioModel }) {
  const [open, setOpen] = useState(() => {
    if (typeof window === "undefined") return true;
    try {
      const saved = localStorage.getItem(OPEN_KEY);
      return saved === null ? true : saved === "1";
    } catch {
      return true;
    }
  });
  const sections = [...(model.state.ws?.blackboard?.sections || [])].sort((a, b) => a.order - b.order);
  const attachments = model.state.attachments || [];

  useEffect(() => {
    try {
      localStorage.setItem(OPEN_KEY, open ? "1" : "0");
    } catch {
      /* ignore */
    }
  }, [open]);

  return (
    <section className={`tsl-side-res${open ? " is-open" : ""}`} aria-label="文档与附件缩略列表">
      <button
        type="button"
        className="tsl-side-res-head"
        aria-expanded={open}
        aria-controls="tsl-side-res-body"
        title={open ? "折叠文档与附件" : "展开文档与附件"}
        onClick={() => setOpen((v) => !v)}
      >
        <span className="tsl-side-res-head-title">
          <span className="tsl-side-res-head-mark" aria-hidden="true">
            <i />
            <i />
            <i />
          </span>
          <span>文档与附件</span>
        </span>
        <span className="tsl-side-res-head-meta">
          {sections.length} 文档 · {attachments.length} 附件
        </span>
        <span className={`tsl-side-res-caret${open ? " is-open" : ""}`} aria-hidden="true">
          ▸
        </span>
      </button>

      {open && (
        <div className="tsl-side-res-body" id="tsl-side-res-body">
          <div className="tsl-side-res-group">
            <div className="tsl-side-res-group-head">
              <span>文档</span>
              <span>{sections.length}</span>
            </div>
            <div className="tsl-side-res-list">
              {sections.length === 0 && <div className="tsl-side-res-empty">暂无文档章节</div>}
              {sections.map((section) => (
                <button
                  key={section.id}
                  type="button"
                  className="tsl-side-res-item"
                  title={`打开论文画布：${section.title || section.id}`}
                  onClick={() => model.actions.setView("canvas")}
                >
                  <span className="tsl-side-res-thumb tsl-side-res-thumb-doc" aria-hidden="true">
                    <i />
                    <i />
                    <i />
                  </span>
                  <span className="tsl-side-res-copy">
                    <span className="tsl-side-res-name">{section.title || section.id}</span>
                    <span className="tsl-side-res-meta">{sectionMeta(section)}</span>
                  </span>
                </button>
              ))}
            </div>
          </div>

          <div className="tsl-side-res-group">
            <div className="tsl-side-res-group-head">
              <span>附件</span>
              <span>{attachments.length}</span>
            </div>
            <div className="tsl-side-res-list">
              {attachments.length === 0 && <div className="tsl-side-res-empty">暂无附件</div>}
              {attachments.map((a) => (
                <button
                  key={a.id}
                  type="button"
                  className="tsl-side-res-item"
                  title={`打开附件库：${a.name}`}
                  onClick={() => model.actions.setView("attachments")}
                >
                  <span className={`tsl-side-res-thumb tsl-side-res-thumb-file kind-${(a.kind || "other").replace(/[^a-z0-9_-]/gi, "")}`} aria-hidden="true">
                    {attachmentThumb(a)}
                  </span>
                  <span className="tsl-side-res-copy">
                    <span className="tsl-side-res-name">{a.name}</span>
                    <span className="tsl-side-res-meta">
                      <i
                        className={`tsl-dot ${
                          a.status === "failed" ? "err" : a.status === "partial" ? "warn" : "ok"
                        }`}
                        aria-hidden="true"
                      />
                      {KIND_LABEL[a.kind] || a.kind} · {formatBytes(a.size)}
                    </span>
                  </span>
                </button>
              ))}
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
