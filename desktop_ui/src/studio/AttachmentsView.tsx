// v3.3 附件库全屏页：上传（拖拽 / 选择 / 粘贴文本）、定位描述编辑、标签、正文预览。
// 列表与输入框 / 右栏同源（父级 state.attachments），编辑定位描述走 /api/v3/attachments/update。
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import type { DragEvent as ReactDragEvent } from "react";
import { fetchAttachmentText, importAttachmentDir, updateAttachmentMeta, uploadAttachment } from "./api";
import { fmtSize } from "./AttachmentTray";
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

const ACCEPT =
  ".pdf,.docx,.pptx,.xlsx,.md,.txt,.csv,.tex,.json,.bib,.html,.xml,.png,.jpg,.jpeg,.webp,.svg,.py,.ipynb,.yaml,.yml,.toml,.sh,.go,.ts,.tsx,.js,.cpp,.c,.h,.cu,.r,.m,.log";

type UploadStatus = "uploading" | "done" | "failed";

interface UploadRow {
  key: string;
  name: string;
  status: UploadStatus;
  progress?: number;
  message?: string;
}

interface PreviewState {
  status: "loading" | "ready" | "missing";
  text: string;
}

function errText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}

function statusChip(a: Attachment): { tone: string; label: string } {
  if (a.status === "failed") return { tone: "err", label: "解析失败" };
  if (a.status === "partial") return { tone: "warn", label: "部分解析" };
  return { tone: "ok", label: "就绪" };
}

function fmtTime(iso: string): string {
  const t = Date.parse(iso);
  if (!Number.isFinite(t)) return iso || "—";
  return new Date(t).toLocaleString("zh-CN", {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  });
}

/** 读取文件为 base64（去掉 data URL 前缀）。 */
function fileToBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const raw = String(reader.result || "");
      const idx = raw.indexOf(",");
      resolve(idx >= 0 ? raw.slice(idx + 1) : raw);
    };
    reader.onerror = () => reject(new Error("读取文件失败"));
    reader.readAsDataURL(file);
  });
}

export function AttachmentsView({ model }: { model: StudioModel }) {
  const { state, actions } = model;
  const project = state.project || state.ws?.blackboard.project_slug || "";
  // 与输入框 / 右栏共用一份数据，避免两套列表打架
  const items = state.attachments;
  const isPreview = useMemo(
    () =>
      typeof window === "undefined"
        ? false
        : new URLSearchParams(window.location.search).get("preview") === "1",
    [],
  );

  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [dragging, setDragging] = useState(false);
  const [uploads, setUploads] = useState<UploadRow[]>([]);
  const [openID, setOpenID] = useState("");
  const [busyID, setBusyID] = useState("");
  const [previews, setPreviews] = useState<Record<string, PreviewState>>({});
  const [pasteOpen, setPasteOpen] = useState(false);
  const [pasteName, setPasteName] = useState("");
  const [pasteText, setPasteText] = useState("");
  const [pasteBusy, setPasteBusy] = useState(false);

  // 展开项的编辑草稿（summary + tags）
  const [editSummary, setEditSummary] = useState("");
  const [editTags, setEditTags] = useState<string[]>([]);
  const [tagInput, setTagInput] = useState("");
  const [savingMeta, setSavingMeta] = useState(false);
  const [metaError, setMetaError] = useState("");
  const dragDepth = useRef(0);
  const pollTimer = useRef<number | null>(null);
  const fileRef = useRef<HTMLInputElement | null>(null);

  const reload = useCallback(async () => {
    setLoading(true);
    try {
      await actions.refresh();
    } finally {
      setLoading(false);
    }
  }, [actions]);

  useEffect(
    () => () => {
      if (pollTimer.current) window.clearTimeout(pollTimer.current);
    },
    [],
  );

  // 上传后后端异步生成定位描述，3 秒后再刷一次
  const schedulePoll = useCallback(() => {
    if (pollTimer.current) window.clearTimeout(pollTimer.current);
    pollTimer.current = window.setTimeout(() => {
      void actions.refresh();
    }, 3000);
  }, [actions]);

  const uploadFiles = useCallback(
    async (files: File[]) => {
      if (!files.length) return;
      if (!project) {
        setError("未选择项目：请先在左栏选择或新建项目");
        return;
      }
      if (isPreview) {
        setError("预览模式：附件不会真正上传；接上后端（127.0.0.1:18765）后可实测。");
        actions.toast("预览模式：附件不会真正上传");
        return;
      }
      const rows: UploadRow[] = files.map((f, i) => ({
        key: `${Date.now()}-${i}-${f.name}`,
        name: f.name,
        status: "uploading",
        progress: 5,
      }));
      setUploads((prev) => [...prev, ...rows]);
      setError("");
      let ok = 0;
      for (let i = 0; i < files.length; i += 1) {
        const file = files[i];
        const row = rows[i];
        try {
          const b64 = await fileToBase64(file);
          const res = await uploadAttachment(project, file.name, b64, (pct) => {
            setUploads((prev) => prev.map((r) => (r.key === row.key ? { ...r, progress: pct } : r)));
          });
          if (res.ok) {
            ok += 1;
            setUploads((prev) => prev.map((r) => (r.key === row.key ? { ...r, status: "done", progress: 100 } : r)));
          } else {
            setUploads((prev) =>
              prev.map((r) =>
                r.key === row.key ? { ...r, status: "failed", message: res.message || "上传失败" } : r,
              ),
            );
          }
        } catch (e) {
          setUploads((prev) =>
            prev.map((r) => (r.key === row.key ? { ...r, status: "failed", message: errText(e) } : r)),
          );
        }
      }
      await actions.refresh();
      if (ok > 0) {
        schedulePoll();
        actions.toast(`已上传 ${ok} 个附件${ok < files.length ? `，${files.length - ok} 个失败` : ""}`);
      }
    },
    [project, isPreview, schedulePoll, actions],
  );

  const submitPaste = useCallback(async () => {
    const name = pasteName.trim();
    const text = pasteText.trim();
    if (!text) {
      setError("粘贴的正文不能为空");
      return;
    }
    if (!project) {
      setError("未选择项目：请先在左栏选择或新建项目");
      return;
    }
    const fileName = (name || "粘贴文本") + (/\.[a-z0-9]+$/i.test(name) ? "" : ".md");
    setPasteBusy(true);
    try {
      const file = new File([text], fileName, { type: "text/markdown" });
      await uploadFiles([file]);
      setPasteOpen(false);
      setPasteName("");
      setPasteText("");
    } finally {
      setPasteBusy(false);
    }
  }, [pasteName, pasteText, project, uploadFiles]);

  const openItem = (a: Attachment) => {
    if (openID === a.id) {
      setOpenID("");
      return;
    }
    setOpenID(a.id);
    setEditSummary(a.positioning?.summary || a.summary || "");
    setEditTags(a.tags && a.tags.length ? a.tags : a.positioning?.tags || []);
    setTagInput("");
    setMetaError("");
    // 正文预览：列表里带 text/preview 就直接用，否则拉一次（接口待接入时降级提示）
    const inline = a.text || a.preview || "";
    if (inline) {
      setPreviews((prev) => ({ ...prev, [a.id]: { status: "ready", text: inline } }));
      return;
    }
    if (previews[a.id]?.status === "ready") return;
    setPreviews((prev) => ({ ...prev, [a.id]: { status: "loading", text: "" } }));
    fetchAttachmentText(project, a.id)
      .then((res) => {
        const text = (res?.text || "").trim();
        setPreviews((prev) => ({
          ...prev,
          [a.id]: text ? { status: "ready", text } : { status: "missing", text: "" },
        }));
      })
      .catch(() => {
        setPreviews((prev) => ({ ...prev, [a.id]: { status: "missing", text: "" } }));
      });
  };

  const saveMeta = async (a: Attachment) => {
    setSavingMeta(true);
    setMetaError("");
    try {
      const res = await updateAttachmentMeta(project, a.id, {
        locatorSummary: editSummary.trim(),
        tags: editTags,
      });
      if (res.ok) {
        actions.toast("定位描述已保存");
        await actions.refresh();
      } else {
        setMetaError(res.message || "保存失败");
      }
    } catch (e) {
      setMetaError(`保存失败：${errText(e)}`);
    } finally {
      setSavingMeta(false);
    }
  };

  const reanalyze = async (a: Attachment) => {
    setBusyID(a.id);
    try {
      await actions.describeAttachment(a.id);
      await actions.refresh();
    } finally {
      setBusyID("");
    }
  };

  const remove = async (a: Attachment) => {
    if (!window.confirm(`删除附件「${a.name}」？文件与解析文本都会从项目里移除。`)) return;
    setBusyID(a.id);
    try {
      await actions.deleteAttachment(a.id);
      if (openID === a.id) setOpenID("");
      await actions.refresh();
    } finally {
      setBusyID("");
    }
  };

  const onDrop = (e: ReactDragEvent<HTMLDivElement>) => {
    e.preventDefault();
    e.stopPropagation();
    dragDepth.current = 0;
    setDragging(false);
    const files = Array.from(e.dataTransfer.files || []);
    if (files.length) void uploadFiles(files);
  };

  const ready = items.filter((a) => a.status === "ready").length;
  const [dirPath, setDirPath] = useState("");
  const [importingDir, setImportingDir] = useState(false);

  const importDir = async () => {
    const p = dirPath.trim();
    if (!p) return;
    setImportingDir(true);
    try {
      const res = await importAttachmentDir(project, p);
      if (res.ok) {
        actions.toast(`已从目录导入 ${res.imported ?? 0} 个代码/实验文件`);
        setDirPath("");
        await actions.refresh();
      } else {
        actions.toast(res.message || "目录导入失败");
      }
    } catch (e) {
      actions.toast(`目录导入失败：${errText(e)}`);
    } finally {
      setImportingDir(false);
    }
  };
  const failed = items.filter((a) => a.status === "failed").length;
  const totalChars = items.reduce((n, a) => n + (a.chars || 0), 0);
  const banner = error || state.error;

  return (
    <div className="tsl-page tsl-attach-page">
      <header className="tsl-page-head">
        <div>
          <h1 className="tsl-page-title">附件库</h1>
          <p className="tsl-page-sub">
            解析参考材料并生成章节定位；开启「本轮启用」的材料会纳入当前对话与审稿上下文。
          </p>
        </div>
        <div className="tsl-page-actions">
          <button className="tsl-btn ghost" onClick={() => void reload()} disabled={loading}>
            {loading ? "刷新中…" : "重新加载"}
          </button>
          <button className="tsl-btn ghost" onClick={() => setPasteOpen((v) => !v)}>
            粘贴文本
          </button>
          <button className="tsl-btn primary" onClick={() => fileRef.current?.click()}>
            选择文件
          </button>
          <input
            ref={fileRef}
            type="file"
            multiple
            accept={ACCEPT}
            style={{ display: "none" }}
            onChange={(e) => {
              const files = Array.from(e.target.files || []);
              e.currentTarget.value = "";
              if (files.length) void uploadFiles(files);
            }}
          />
        </div>
      </header>

      {banner && (
        <div className="tsl-attach-error" role="alert">
          <span>{banner}</span>
          <button className="tsl-btn ghost" onClick={() => void reload()}>
            重试
          </button>
        </div>
      )}

      {!model.publicMode && (
        <div className="tsl-settings-row" style={{ marginBottom: 12, gap: 8 }}>
          <input
            className="tsl-input"
            style={{ flex: 1 }}
            placeholder="输入本地代码仓库或实验结果目录路径（如 /path/to/experiments_or_code），一键扫描导入…"
            value={dirPath}
            onChange={(e) => setDirPath(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") void importDir();
            }}
          />
          <button className="tsl-btn" disabled={importingDir || !dirPath.trim()} onClick={() => void importDir()}>
            {importingDir ? "扫描导入中…" : "导入目录"}
          </button>
        </div>
      )}

      <div
        className={`tsl-drop-zone ${dragging ? "is-dragging" : ""}`}
        onDragEnter={(e) => {
          e.preventDefault();
          dragDepth.current += 1;
          setDragging(true);
        }}
        onDragOver={(e) => {
          e.preventDefault();
          if (e.dataTransfer) e.dataTransfer.dropEffect = "copy";
        }}
        onDragLeave={(e) => {
          e.preventDefault();
          dragDepth.current = Math.max(0, dragDepth.current - 1);
          if (dragDepth.current === 0) setDragging(false);
        }}
        onDrop={onDrop}
        onClick={() => fileRef.current?.click()}
        role="button"
        tabIndex={0}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") fileRef.current?.click();
        }}
      >
        <span className="tsl-drop-glyph" aria-hidden>
          ⧉
        </span>
        <div className="tsl-drop-main">
          <div className="tsl-drop-title">{dragging ? "松手即可上传" : "把文件拖到这里，或点击选择"}</div>
          <div className="tsl-drop-hint">
            支持 PDF / Word / PPT / Excel / Markdown / LaTeX / BibTeX（自动入文献库）/ 图片（PNG/JPG/SVG），单文件 ≤ 25 MB。
          </div>
        </div>
        <span className="tsl-chip mono tsl-drop-count">
          共 {items.length} 个 · 已启用 {state.activeAttachments.length} · 就绪 {ready}
          {failed > 0 ? ` · 失败 ${failed}` : ""} · {totalChars.toLocaleString("en-US")} 字
        </span>
      </div>

      {pasteOpen && (
        <div className="tsl-attach-paste">
          <div className="tsl-attach-paste-head">
            <strong>粘贴文本作为附件</strong>
          </div>
          <input
            className="tsl-input"
            value={pasteName}
            onChange={(e) => setPasteName(e.target.value)}
            placeholder="附件名（可留空，默认「粘贴文本」）"
          />
          <textarea
            className="tsl-input tsl-attach-paste-text"
            value={pasteText}
            onChange={(e) => setPasteText(e.target.value)}
            placeholder="把正文粘贴到这里…"
          />
          <div className="tsl-attach-paste-actions">
            <button className="tsl-btn ghost" onClick={() => setPasteOpen(false)}>
              取消
            </button>
            <button className="tsl-btn primary" disabled={pasteBusy} onClick={() => void submitPaste()}>
              {pasteBusy ? "上传中…" : "加入附件库"}
            </button>
          </div>
        </div>
      )}

      {uploads.length > 0 && (
        <div className="tsl-attach-uploads">
          {uploads.map((u) => (
            <span
              key={u.key}
              className={`tsl-chip ${u.status === "failed" ? "err" : u.status === "done" ? "ok" : "run"}`}
              title={u.message || ""}
            >
              {u.status === "uploading" && <i className="tsl-spinner sm" />}
              {u.status === "done"
                ? "已加入附件库"
                : u.status === "failed"
                  ? "失败"
                  : `上传中 ${u.progress ?? 0}%`}
              ：{u.name}
            </span>
          ))}
          <button className="tsl-btn ghost tsl-attach-uploads-clear" onClick={() => setUploads([])}>
            清空
          </button>
        </div>
      )}

      {items.length === 0 && (
        <div className="tsl-empty tsl-attach-empty">
          {project
            ? "这个项目还没有附件。上传 PDF / Word / Markdown，或把材料直接拖进上面的区域。"
            : "请先在左栏选择或新建项目。"}
        </div>
      )}

      <div className="tsl-attach-list">
        {items.map((a) => {
          const open = openID === a.id;
          const chip = statusChip(a);
          const preview = previews[a.id];
          const isActive = state.activeAttachments.includes(a.id);
          return (
            <section key={a.id} className={`tsl-attach-row ${open ? "is-open" : ""}`}>
              <div className="tsl-attach-rowhead">
                <div
                  className="tsl-attach-toggle"
                  title={isActive ? "已启用：本轮对话与审稿会自动纳入该材料" : "未启用：开启后纳入本轮上下文"}
                  onClick={(e) => e.stopPropagation()}
                >
                  <label className="tsl-switch">
                    <input
                      type="checkbox"
                      checked={isActive}
                      disabled={a.status === "failed"}
                      aria-label={`本轮启用 ${a.name}`}
                      onChange={() => void actions.toggleActiveAttachment(a.id)}
                    />
                    <span />
                  </label>
                  <span>本轮启用</span>
                </div>
                <button className="tsl-attach-name" onClick={() => openItem(a)} title="展开 / 收起详情">
                  <span className="tsl-attach-caret">{open ? "▾" : "▸"}</span>
                  <span className="tsl-attach-filename">{a.name}</span>
                </button>
                <span className="tsl-chip mono">{KIND_LABEL[a.kind] || a.ext || a.kind}</span>
                <span className={`tsl-chip ${chip.tone}`}>{chip.label}</span>
                <span className="tsl-muted tsl-attach-meta">
                  {fmtSize(a.size)} · {(a.chars || 0).toLocaleString("en-US")} 字
                  {a.pages ? ` · ${a.pages} 页` : ""} · {fmtTime(a.added_at)}
                </span>
                <div className="tsl-attach-rowactions">
                  <button className="tsl-btn ghost" onClick={() => openItem(a)}>
                    {open ? "收起" : "展开"}
                  </button>
                  <button className="tsl-btn ghost" disabled={busyID === a.id} onClick={() => void reanalyze(a)}>
                    {busyID === a.id ? "分析中…" : "重新分析"}
                  </button>
                  <button className="tsl-btn ghost danger" disabled={busyID === a.id} onClick={() => void remove(a)}>
                    删除
                  </button>
                </div>
              </div>

              {open && (
                <div className="tsl-attach-detail">
                  {a.error && <div className="tsl-attach-error">{a.error}</div>}

                  <div className="tsl-attach-field">
                    <label className="tsl-attach-label">定位描述（这份材料该用在哪些章节 / 任务）</label>
                    <textarea
                      className="tsl-input tsl-attach-textarea"
                      value={editSummary}
                      onChange={(e) => setEditSummary(e.target.value)}
                      placeholder="例如：方法部分——给出 SemiGNN 的图构建与标签传播细节，可支撑 3.2 节。"
                    />
                  </div>

                  <div className="tsl-attach-field">
                    <label className="tsl-attach-label">标签</label>
                    <div className="tsl-attach-tags">
                      {editTags.map((t) => (
                        <span key={t} className="tsl-chip">
                          {t}
                          <button
                            className="tsl-attach-tagdel"
                            title="移除标签"
                            onClick={() => setEditTags((prev) => prev.filter((x) => x !== t))}
                          >
                            ✕
                          </button>
                        </span>
                      ))}
                      <input
                        className="tsl-input tsl-attach-taginput"
                        value={tagInput}
                        placeholder="新增标签后回车"
                        onChange={(e) => setTagInput(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key !== "Enter") return;
                          e.preventDefault();
                          const t = tagInput.trim();
                          if (!t || editTags.includes(t)) return;
                          setEditTags((prev) => [...prev, t]);
                          setTagInput("");
                        }}
                      />
                    </div>
                  </div>

                  <div className="tsl-attach-field">
                    <label className="tsl-attach-label">模型识别到的定位点</label>
                    <div className="tsl-attach-locators">
                      {(a.positioning?.locators || []).map((l, i) => (
                        <span key={`${l.label}-${i}`} className="tsl-attach-locator" title={l.quote || ""}>
                          {l.label}
                          {l.quote ? ` · ${l.quote}` : ""}
                        </span>
                      ))}
                      {(!a.positioning?.locators || a.positioning.locators.length === 0) && (
                        <span className="tsl-muted">暂无（可点「重新分析」生成）</span>
                      )}
                    </div>
                  </div>

                  {a.positioning && (a.positioning.use_for || []).length > 0 && (
                    <div className="tsl-attach-field">
                      <label className="tsl-attach-label">可用于</label>
                      <div className="tsl-attach-tags">
                        {(a.positioning.use_for || []).map((u) => (
                          <span key={u} className="tsl-chip">
                            {u}
                          </span>
                        ))}
                      </div>
                    </div>
                  )}

                  {(a.used_by || []).length > 0 && (
                    <div className="tsl-attach-field">
                      <label className="tsl-attach-label">用于任务</label>
                      <div className="tsl-attach-tags">
                        {(a.used_by || []).map((u) => (
                          <span key={u} className="tsl-chip mono">
                            {u}
                          </span>
                        ))}
                      </div>
                    </div>
                  )}

                  <div className="tsl-attach-field">
                    <label className="tsl-attach-label">正文预览（前 800 字）</label>
                    {preview?.status === "ready" && (
                      <pre className="tsl-attach-preview">{preview.text.slice(0, 800)}</pre>
                    )}
                    {preview?.status === "loading" && <div className="tsl-muted">正在读取正文…</div>}
                    {preview?.status === "missing" && (
                      <div className="tsl-muted">
                        该附件没有可抽取的正文（扫描版 PDF / 图片常见）。当前只能看到解析摘要：
                        <div className="tsl-attach-summary">{a.summary || "（无摘要）"}</div>
                      </div>
                    )}
                    {!preview && <div className="tsl-muted">展开后自动读取。</div>}
                  </div>

                  {metaError && <div className="tsl-attach-error">{metaError}</div>}

                  <div className="tsl-attach-detailfoot">
                    <span className="tsl-muted">
                      置信度 {Math.round((a.positioning?.confidence || 0) * 100)}% ·{" "}
                      {a.positioning?.model || "启发式"} · 解析方式 {a.extraction || "—"}
                    </span>
                    <div className="tsl-attach-rowactions">
                      <button
                        className="tsl-btn"
                        disabled={savingMeta}
                        onClick={() => void saveMeta(a)}
                        title="保存定位描述与标签"
                      >
                        {savingMeta ? "保存中…" : "保存描述"}
                      </button>
                    </div>
                  </div>
                </div>
              )}
            </section>
          );
        })}
      </div>
    </div>
  );
}
