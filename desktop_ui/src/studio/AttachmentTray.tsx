// v4 附件：输入区 chip、可展开的「模型定位描述」卡片、右栏附件库。
import { useState } from "react";
import type { StudioModel } from "./contract";
import type { Attachment } from "./types";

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

export function fmtSize(n: number): string {
  if (!n) return "0 B";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

function statusTone(a: Attachment): string {
  if (a.status === "failed") return "err";
  if (a.status === "partial") return "warn";
  return "ok";
}

export function AttachmentChip({
  a,
  active,
  onToggle,
  onExpand,
  expanded,
  onDelete,
}: {
  a: Attachment;
  active: boolean;
  onToggle: () => void;
  onExpand: () => void;
  expanded: boolean;
  onDelete: () => void;
}) {
  return (
    <span className={`tsl-att-chip ${active ? "is-active" : ""}`} title={a.positioning?.summary || a.summary || a.name}>
      <button
        type="button"
        className="tsl-att-chip-main"
        onClick={onToggle}
        title={active ? "本轮会带上这个附件（点击移除）" : "点击把附件带进本轮任务"}
      >
        <i className={`tsl-dot ${active ? "ok" : ""}`} />
        <span className="tsl-att-name">{a.name}</span>
        <span className="tsl-att-meta">
          {KIND_LABEL[a.kind] || a.kind}
          {a.pages ? ` · ${a.pages}p` : ""}
          {a.chars ? ` · ${a.chars.toLocaleString("en-US")} 字` : ""}
        </span>
      </button>
      <button type="button" className="tsl-att-chip-btn" title="展开模型定位描述" onClick={onExpand}>
        {expanded ? "▴" : "▾"}
      </button>
      <button type="button" className="tsl-att-chip-btn danger" title="移除附件" onClick={onDelete}>
        ✕
      </button>
    </span>
  );
}

/** 可展开的「模型对这份文件的定位描述」。 */
export function AttachmentDetail({
  a,
  onDescribe,
  onDelete,
  busy,
}: {
  a: Attachment;
  onDescribe: () => void;
  onDelete: () => void;
  busy?: boolean;
}) {
  const p = a.positioning;
  return (
    <div className="tsl-att-detail">
      <div className="tsl-att-detail-head">
        <strong>{a.name}</strong>
        <span className={`tsl-chip ${statusTone(a)}`}>
          {KIND_LABEL[a.kind] || a.kind} · {a.status === "failed" ? "解析失败" : a.status === "partial" ? "部分解析" : "就绪"}
        </span>
        <span className="tsl-muted">
          {fmtSize(a.size)}
          {a.chars ? ` · ${a.chars.toLocaleString("en-US")} 字 · ≈${a.tokens.toLocaleString("en-US")} tokens` : ""}
          {a.pages ? ` · ${a.pages} 页` : ""}
        </span>
      </div>
      {a.error && <div className="tsl-att-error">{a.error}</div>}
      {!p && a.status !== "failed" && (
        <div className="tsl-muted tsl-att-pending">正在生成定位描述…（也可点右侧「刷新定位」手动生成）</div>
      )}
      {p && (
        <>
          <div className="tsl-att-summary">{p.summary}</div>
          <div className="tsl-att-grid">
            <div>
              <div className="tsl-att-label">可用于</div>
              <div className="tsl-att-tags">
                {(p.use_for || []).map((u) => (
                  <span key={u} className="tsl-chip">
                    {u}
                  </span>
                ))}
                {(!p.use_for || p.use_for.length === 0) && <span className="tsl-muted">未标注</span>}
              </div>
            </div>
            <div>
              <div className="tsl-att-label">定位点</div>
              <div className="tsl-att-locators">
                {(p.locators || []).slice(0, 6).map((l, i) => (
                  <span key={`${l.label}-${i}`} className="tsl-att-locator" title={l.quote || ""}>
                    {l.label}
                  </span>
                ))}
                {(!p.locators || p.locators.length === 0) && <span className="tsl-muted">无</span>}
              </div>
            </div>
          </div>
          {(p.key_facts || []).length > 0 && (
            <div>
              <div className="tsl-att-label">关键事实</div>
              <ul className="tsl-att-facts">
                {p.key_facts.map((f, i) => (
                  <li key={i}>{f}</li>
                ))}
              </ul>
            </div>
          )}
          <div className="tsl-att-foot">
            <span className="tsl-muted">
              置信度 {Math.round((p.confidence || 0) * 100)}% · {p.model || "启发式"}
            </span>
            <div className="tsl-att-actions">
              <button className="tsl-btn ghost" disabled={busy} onClick={onDescribe}>
                刷新定位
              </button>
              <button className="tsl-btn ghost danger" onClick={onDelete}>
                移除
              </button>
            </div>
          </div>
        </>
      )}
    </div>
  );
}

/** 右栏附件库：全部附件的显式展示与整理。 */
export function AttachmentLibrary({ model }: { model: StudioModel }) {
  const { state, actions } = model;
  const [openID, setOpenID] = useState("");
  const items = state.attachments;
  return (
    <div className="tsl-panel">
      <div className="tsl-panel-head" style={{ flexWrap: "wrap", gap: 8 }}>
        <div style={{ minWidth: 0, flex: "1 1 180px" }}>
          <div className="tsl-panel-title">参考附件 · {items.length}</div>
          <div className="tsl-muted tsl-panel-sub">
            勾选的附件会进入本轮上下文，子智能体按任务自行读取。
          </div>
        </div>
        <label className="tsl-btn primary tsl-att-upload" style={{ flexShrink: 0 }}>
          上传文件
          <input
            type="file"
            multiple
            accept=".pdf,.docx,.pptx,.xlsx,.md,.txt,.csv,.tex,.json,.bib,.html,.xml,.png,.jpg,.jpeg,.webp,.svg,.py,.ts,.go"
            onChange={(e) => {
              const files = Array.from(e.target.files || []);
              if (files.length) void actions.uploadFiles(files);
              e.currentTarget.value = "";
            }}
          />
        </label>
      </div>
      {state.uploading.length > 0 && (
        <div className="tsl-att-uploading">
          {state.uploading.map((n) => (
            <span key={n} className="tsl-chip run">
              <i className="tsl-spinner" /> 解析中：{n}
            </span>
          ))}
        </div>
      )}
      {items.length === 0 && (
        <div className="tsl-empty">
          还没有参考附件。把 PDF / Word / Markdown 拖进对话框，或点上方「上传文件」。
        </div>
      )}
      <div className="tsl-att-list">
        {items.map((a) => {
          const active = state.activeAttachments.includes(a.id);
          const open = openID === a.id;
          return (
            <div key={a.id} className={`tsl-att-item ${active ? "is-active" : ""}`}>
              <div className="tsl-att-item-head">
                <button
                  className={`tsl-att-toggle ${active ? "on" : ""}`}
                  title={active ? "本轮已选中（点击取消）" : "加入本轮上下文"}
                  onClick={() => void actions.toggleActiveAttachment(a.id)}
                >
                  {active ? "✓" : "○"}
                </button>
                <button className="tsl-att-item-name" onClick={() => setOpenID(open ? "" : a.id)}>
                  {a.name}
                </button>
                <span className="tsl-chip mono">{KIND_LABEL[a.kind] || a.kind}</span>
                <span className="tsl-muted tsl-att-item-chars">{a.chars.toLocaleString("en-US")} 字</span>
                <button className="tsl-btn ghost icon" onClick={() => setOpenID(open ? "" : a.id)}>
                  {open ? "▴" : "▾"}
                </button>
              </div>
              {open && (
                <AttachmentDetail
                  a={a}
                  busy={state.running}
                  onDescribe={() => void actions.describeAttachment(a.id)}
                  onDelete={() => void actions.deleteAttachment(a.id)}
                />
              )}
            </div>
          );
        })}
      </div>
    </div>
  );
}
