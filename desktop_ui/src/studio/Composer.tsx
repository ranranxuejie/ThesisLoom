// 中栏底部输入区：附件拖拽/粘贴上传、逐轮附件选择、斜杠命令、三档插话语义。
import { useCallback, useEffect, useLayoutEffect, useRef, useState } from "react";
import type { DragEvent as ReactDragEvent, RefObject } from "react";
import { ComposerModelMenu } from "./ComposerModelMenu";
import type { ModelChoice } from "./modelCache";
import type { Attachment, InboxMode, RuntimeModelSettings, ThinkingDepth } from "./types";

export interface ComposerProps {
  draft: string;
  onDraftChange: (value: string) => void;
  /** 空闲时 mode 为 undefined（后端直接开新轮）；运行中为三档插话语义 */
  onSubmit: (text: string, mode?: InboxMode, attachmentIds?: string[]) => void;
  onCancel: () => void;
  /** 运行中（state.running 或流式活跃）：Enter 走插话，不抢跑 */
  running?: boolean;
  disabled: boolean;
  disabledNote?: string;
  project?: string;
  runtime?: RuntimeModelSettings;
  publicMode?: boolean;
  modelName: string;
  thinkingDepth?: ThinkingDepth;
  onThinkingDepthChange?: (depth: ThinkingDepth) => void;
  onSelectModel?: (choice: ModelChoice) => void;
  onOpenSettings?: () => void;
  onToast?: (msg: string) => void;
  placeholder?: string;
  textareaRef?: RefObject<HTMLTextAreaElement>;
  attachments: Attachment[];
  activeIds: string[];
  uploading: string[];
  uploadProgress?: Record<string, number>;
  onUpload: (files: File[]) => void;
  onToggleActive: (id: string) => void;
  onDescribe: (id: string) => void;
  onDelete: (id: string) => void;
  /** v3.3：上传成功后点击 chip 跳到「附件库」页面 */
  onOpenAttachments?: () => void;
}

type UploadChipStatus = "uploading" | "done" | "failed";

interface UploadChip {
  name: string;
  status: UploadChipStatus;
}

/** 默认三行起步，随输入平滑增高至约九行 */
const MIN_HEIGHT = 76;
const MAX_HEIGHT = 220;

const MODE_LABEL: Record<InboxMode, string> = {
  steer: "插话（下一步生效）",
  queue: "排队（下一轮）",
  interrupt: "打断并发送",
};

const ACCEPT =
  ".pdf,.docx,.pptx,.xlsx,.md,.txt,.csv,.tex,.json,.bib,.html,.xml,.png,.jpg,.jpeg,.webp,.svg,.py,.ts,.go";

const SLASH_META: Array<{ cmd: string; tip: string }> = [
  { cmd: "/research", tip: "深度文献调研与引文滚雪球" },
  { cmd: "/draft", tip: "按材料撰写完整初稿" },
  { cmd: "/review", tip: "多视角盲审与 Rebuttal" },
  { cmd: "/audit", tip: "数值一致性与方向逻辑审计" },
  { cmd: "/figure", tip: "生成学术插图或占位提示词" },
  { cmd: "/meeting", tip: "召集多个模型开会讨论并投票表决" },
];

/** Enter=steer / Ctrl(⌘)+Enter=queue / Ctrl(⌘)+Shift+Enter=interrupt */
export function resolveMode(ctrl: boolean, shift: boolean): InboxMode {
  if (ctrl && shift) return "interrupt";
  if (ctrl) return "queue";
  return "steer";
}

export function Composer(props: ComposerProps) {
  const {
    draft,
    onDraftChange,
    onSubmit,
    onCancel,
    running = false,
    disabled,
    disabledNote,
    project = "",
    runtime,
    publicMode,
    modelName,
    thinkingDepth = "medium",
    onThinkingDepthChange,
    onSelectModel,
    onOpenSettings,
    onToast,
    placeholder,
    textareaRef,
    attachments,
    activeIds,
    uploading,
    uploadProgress,
    onUpload,
    onToggleActive,
    onOpenAttachments,
  } = props;
  const localRef = useRef<HTMLTextAreaElement | null>(null);
  const taRef: RefObject<HTMLTextAreaElement> = textareaRef ?? localRef;
  const fileRef = useRef<HTMLInputElement | null>(null);
  const [mods, setMods] = useState({ ctrl: false, shift: false });
  const [dragging, setDragging] = useState(false);
  const [uploadChips, setUploadChips] = useState<UploadChip[]>([]);
  const seenUploading = useRef<Set<string>>(new Set());
  const dragDepth = useRef(0);

  // textarea 自适应高度（3–9 行）
  useLayoutEffect(() => {
    const el = taRef.current;
    if (!el) return;
    el.style.height = "auto";
    const next = Math.max(MIN_HEIGHT, Math.min(el.scrollHeight, MAX_HEIGHT));
    el.style.height = `${next}px`;
    el.style.overflowY = el.scrollHeight > MAX_HEIGHT ? "auto" : "hidden";
  }, [draft, taRef]);

  const [attPopOpen, setAttPopOpen] = useState(false);

  // 运行中跟踪修饰键，让发送按钮文案实时反映「此刻按 Enter 会发生什么」
  useEffect(() => {
    if (!running) {
      setMods((m) => (m.ctrl || m.shift ? { ctrl: false, shift: false } : m));
      return;
    }
    const sync = (e: KeyboardEvent) => setMods({ ctrl: e.ctrlKey || e.metaKey, shift: e.shiftKey });
    const reset = () => setMods({ ctrl: false, shift: false });
    window.addEventListener("keydown", sync);
    window.addEventListener("keyup", sync);
    window.addEventListener("blur", reset);
    return () => {
      window.removeEventListener("keydown", sync);
      window.removeEventListener("keyup", sync);
      window.removeEventListener("blur", reset);
    };
  }, [running]);

  /** 统一入口：先占位一条「上传中」chip，再由父级状态推进到成功 / 失败。 */
  const startUpload = useCallback(
    (files: File[]) => {
      if (!files.length) return;
      const names = files.map((f) => f.name);
      setUploadChips((prev) => [
        ...prev.filter((c) => !names.includes(c.name)),
        ...names.map((name) => ({ name, status: "uploading" as UploadChipStatus })),
      ]);
      onUpload(files);
      // 父级从未进入 uploading（预览模式 / 上传被禁用）时别让 chip 一直转圈
      names.forEach((name) => {
        window.setTimeout(() => {
          if (seenUploading.current.has(name)) return;
          setUploadChips((prev) =>
            prev.map((c) =>
              c.name === name && c.status === "uploading" ? { ...c, status: "failed" as UploadChipStatus } : c,
            ),
          );
        }, 1200);
      });
    },
    [onUpload],
  );

  // 父级确实开始上传的文件记一笔，供上面兜底判断
  useEffect(() => {
    uploading.forEach((n) => seenUploading.current.add(n));
  }, [uploading]);

  // 父级 uploading 里消失 = 该文件结束：留 1.5s 宽限等附件列表刷新，再判定成功 / 失败
  const attachmentsRef = useRef(attachments);
  attachmentsRef.current = attachments;
  const uploadingRef = useRef(uploading);
  uploadingRef.current = uploading;
  useEffect(() => {
    const pending = uploadChips.some((c) => c.status === "uploading" && !uploading.includes(c.name));
    if (!pending) return;
    const timer = window.setTimeout(() => {
      setUploadChips((prev) =>
        prev.map((c) => {
          if (c.status !== "uploading") return c;
          if (uploadingRef.current.includes(c.name)) return c;
          const done = attachmentsRef.current.some((a) => a.name === c.name);
          return { ...c, status: (done ? "done" : "failed") as UploadChipStatus };
        }),
      );
    }, 1500);
    return () => window.clearTimeout(timer);
  }, [uploadChips, uploading]);

  // 全窗口拖拽：阻止浏览器默认「打开文件」，并显示落点提示
  useEffect(() => {
    const hasFiles = (e: DragEvent) => Array.from(e.dataTransfer?.types || []).includes("Files");
    const onEnter = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      dragDepth.current += 1;
      setDragging(true);
    };
    const onOver = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "copy";
    };
    const onLeave = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      dragDepth.current = Math.max(0, dragDepth.current - 1);
      if (dragDepth.current === 0) setDragging(false);
    };
    const onDrop = (e: DragEvent) => {
      if (!hasFiles(e)) return;
      e.preventDefault();
      dragDepth.current = 0;
      setDragging(false);
      const files = Array.from(e.dataTransfer?.files || []);
      if (files.length) startUpload(files);
    };
    window.addEventListener("dragenter", onEnter);
    window.addEventListener("dragover", onOver);
    window.addEventListener("dragleave", onLeave);
    window.addEventListener("drop", onDrop);
    return () => {
      window.removeEventListener("dragenter", onEnter);
      window.removeEventListener("dragover", onOver);
      window.removeEventListener("dragleave", onLeave);
      window.removeEventListener("drop", onDrop);
    };
  }, [startUpload]);

  const canSend = !disabled && draft.trim().length > 0;
  const activeMode: InboxMode | undefined = running ? resolveMode(mods.ctrl, mods.shift) : undefined;
  const sendLabel = running ? MODE_LABEL[activeMode ?? "steer"] : "发送";
  const sendGlyph = running && activeMode === "interrupt" ? "■" : running && activeMode === "queue" ? "↳" : "↑";
  const sendClass = `tsl-btn tsl-send-btn ${running && activeMode === "interrupt" ? "is-interrupt" : ""}`.trim();
  const sendTitle = running
    ? "Enter 插话（下一步生效）· Ctrl/⌘+Enter 排队（下一轮）· Ctrl/⌘+Shift+Enter 打断并发送"
    : "Enter 发送 · Shift+Enter 换行";

  const send = (mode?: InboxMode) => {
    if (!canSend) return;
    onSubmit(draft.trim(), mode, activeIds);
  };

  const insert = (cmd: string) => {
    const next = draft.trim() ? `${draft.replace(/\s+$/, "")} ${cmd} ` : `${cmd} `;
    onDraftChange(next);
    window.requestAnimationFrame(() => {
      const el = taRef.current;
      if (!el) return;
      el.focus();
      el.setSelectionRange(next.length, next.length);
    });
  };

  const handleFiles = (files: FileList | null) => {
    const list = Array.from(files || []);
    if (list.length) startUpload(list);
  };

  const onDropLocal = (e: ReactDragEvent<HTMLDivElement>) => {
    e.preventDefault();
    e.stopPropagation();
    setDragging(false);
    dragDepth.current = 0;
    handleFiles(e.dataTransfer.files);
  };

  const activeList = attachments.filter((a) => activeIds.includes(a.id));
  const fallbackRuntime: RuntimeModelSettings = runtime || {
    model_provider: "base_url",
    base_url: "",
    model_api_key: "",
    model: modelName,
    thinking_depth: thinkingDepth,
  };

  return (
    <div className={`tsl-composer ${dragging ? "is-dragging" : ""}`} onDrop={onDropLocal}>
      {dragging && (
        <div className="tsl-dropzone">
          <div className="tsl-dropzone-card">
            <div className="tsl-dropzone-title">松手添加参考文件</div>
            <div className="tsl-muted">PDF / Word / Markdown / 表格 / LaTeX，上传后自动生成「模型定位描述」</div>
          </div>
        </div>
      )}

      {/* 参考附件已默认全部自动纳入上下文，不再在输入框上方堆叠选择框 */}

      {uploadChips.length > 0 && (
        <div className="tsl-composer-uploads">
          {uploadChips.map((c) => (
            <button
              key={c.name}
              type="button"
              className={`tsl-chip tsl-upload-chip is-${c.status}`}
              title={
                c.status === "done"
                  ? "已加入附件库，点击查看"
                  : c.status === "failed"
                    ? "上传失败，可重新拖入重试"
                    : "上传中…"
              }
              onClick={() => {
                if (c.status === "done") onOpenAttachments?.();
              }}
            >
              {c.status === "uploading" && <i className="tsl-spinner sm" />}
              <span className="tsl-upload-name">{c.name}</span>
              <span className="tsl-upload-state">
                {c.status === "uploading"
                  ? `上传中 ${uploadProgress?.[c.name] ?? 0}%`
                  : c.status === "done"
                    ? "已加入附件库"
                    : "失败"}
              </span>
            </button>
          ))}
          <button type="button" className="tsl-btn ghost tsl-upload-clear" onClick={() => setUploadChips([])}>
            清空
          </button>
        </div>
      )}

      <div className="tsl-composer-bar">
        <input
          ref={fileRef}
          type="file"
          multiple
          accept={ACCEPT}
          style={{ display: "none" }}
          onChange={(e) => {
            handleFiles(e.target.files);
            e.currentTarget.value = "";
          }}
        />
        {SLASH_META.map(({ cmd, tip }) => (
          <button
            key={cmd}
            type="button"
            className="tsl-chip tsl-composer-slash"
            title={`${cmd} · ${tip}`}
            onClick={() => insert(cmd)}
          >
            {cmd}
          </button>
        ))}
        {uploading.length > 0 && uploadChips.length === 0 && (
          <span className="tsl-chip run">
            <i className="tsl-spinner" /> 上传中 {uploading.length}
          </span>
        )}
        <span className="tsl-composer-hint">
          {running ? (
            <>
              <span className="tsl-kbd">Enter</span> 插话 · <span className="tsl-kbd">Ctrl</span>+
              <span className="tsl-kbd">Enter</span> 排队
            </>
          ) : (
            <>
              <span className="tsl-kbd">↵</span> 发送 · <span className="tsl-kbd">Shift</span>+
              <span className="tsl-kbd">↵</span> 换行
            </>
          )}
        </span>
      </div>

      {running && (
        <div className="tsl-composer-modehint">
          运行中 · Enter=下一步生效 · Ctrl+Enter=下一轮 · Ctrl+Shift+Enter=打断
        </div>
      )}

      <div className="tsl-composer-box">
        <textarea
          ref={taRef}
          className="tsl-composer-input"
          rows={3}
          value={draft}
          disabled={disabled}
          placeholder={placeholder ?? ""}
          aria-label="对话输入框"
          onChange={(e) => onDraftChange(e.target.value)}
          onPaste={(e) => {
            const files = Array.from(e.clipboardData?.files || []);
            if (files.length) {
              e.preventDefault();
              startUpload(files);
            }
          }}
          onKeyDown={(e) => {
            if (e.key !== "Enter" || e.nativeEvent.isComposing) return;
            const ctrl = e.ctrlKey || e.metaKey;
            if (running) {
              if (ctrl && e.shiftKey) {
                e.preventDefault();
                send("interrupt");
              } else if (ctrl) {
                e.preventDefault();
                send("queue");
              } else if (e.shiftKey) {
                return;
              } else {
                e.preventDefault();
                send("steer");
              }
              return;
            }
            if (e.shiftKey) return; // 空闲时 Shift+Enter 换行
            e.preventDefault();
            send(undefined);
          }}
        />
        <div className="tsl-composer-footer">
          <div className="tsl-composer-footer-left">
            <button
              type="button"
              className="tsl-btn ghost icon tsl-composer-clip"
              disabled={disabled}
              aria-label="上传附件"
              title="上传参考文件（支持文档/表格/BibTeX/图片，也可直接拖入或粘贴）"
              onClick={() => fileRef.current?.click()}
            >
              <svg width="15" height="15" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
                <path d="M13.2 7.4L7.4 13.2a3.2 3.2 0 0 1-4.5-4.5l6.2-6.2a2.1 2.1 0 0 1 3 3l-6.2 6.2a1 1 0 0 1-1.4-1.4l5.4-5.4" />
              </svg>
            </button>
            {onSelectModel && onThinkingDepthChange ? (
              <ComposerModelMenu
                project={project}
                runtime={fallbackRuntime}
                publicMode={publicMode}
                thinkingDepth={thinkingDepth}
                onThinkingDepthChange={onThinkingDepthChange}
                onSelectModel={onSelectModel}
                onOpenSettings={onOpenSettings}
                onToast={onToast}
              />
            ) : (
              onThinkingDepthChange && (
                <select
                  className="tsl-thinking-select"
                  aria-label="思考深度"
                  title="设置模型推理/思考深度（关闭 / 低 / 中 / 高 / Max）"
                  value={thinkingDepth}
                  disabled={disabled}
                  onChange={(e) => onThinkingDepthChange(e.target.value as ThinkingDepth)}
                >
                  <option value="off">思考：关闭</option>
                  <option value="low">思考：低</option>
                  <option value="medium">思考：中</option>
                  <option value="high">思考：高</option>
                  <option value="max">思考：Max</option>
                </select>
              )
            )}
          </div>
          <div className="tsl-composer-actions" style={{ position: "relative" }}>
          {attachments.length > 0 && (
            <div style={{ position: "relative" }}>
              <button
                type="button"
                className={`tsl-chip mono ${activeList.length > 0 ? "ok" : ""}`}
                title="点击选择或取消本轮上下文携带的附件"
                onClick={() => setAttPopOpen((v) => !v)}
              >
                附件 {activeList.length}/{attachments.length} ▾
              </button>
              {attPopOpen && (
                <div className="tsl-att-popover">
                  <div className="tsl-att-popover-head">
                    <span>本轮对话附件（{activeList.length}/{attachments.length}）</span>
                    {onOpenAttachments && (
                      <button
                        type="button"
                        className="tsl-btn ghost"
                        style={{ padding: "2px 6px", fontSize: 11 }}
                        onClick={() => {
                          setAttPopOpen(false);
                          onOpenAttachments();
                        }}
                      >
                        管理全部
                      </button>
                    )}
                  </div>
                  <div className="tsl-att-popover-list">
                    {attachments.map((a) => {
                      const checked = activeIds.includes(a.id);
                      return (
                        <label key={a.id} className="tsl-att-popover-row">
                          <input
                            type="checkbox"
                            checked={checked}
                            onChange={() => onToggleActive(a.id)}
                          />
                          <span className="tsl-att-popover-name" title={a.name}>
                            {a.name}
                          </span>
                          <span className="tsl-muted tsl-mono" style={{ fontSize: 11, flexShrink: 0 }}>
                            {a.kind}
                          </span>
                        </label>
                      );
                    })}
                  </div>
                </div>
              )}
            </div>
          )}
          {running && (
            <button type="button" className="tsl-btn" onClick={onCancel} title="中断当前运行">
              ■ 停止
            </button>
          )}
          <button
            type="button"
            className={sendClass}
            disabled={!canSend}
            aria-label={sendLabel}
            title={sendTitle}
            onClick={(e) => send(running ? resolveMode(e.ctrlKey || e.metaKey, e.shiftKey) : undefined)}
          >
            <span aria-hidden="true">{sendGlyph}</span>
          </button>
          </div>
        </div>
      </div>

      {disabled && (
        <div className="tsl-composer-note">
          {disabledNote || "未选择项目：请先在左栏选择或新建项目"}
        </div>
      )}
    </div>
  );
}
