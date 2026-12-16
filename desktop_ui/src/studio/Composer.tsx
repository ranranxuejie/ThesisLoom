// 中栏底部输入区：自适应高度、斜杠命令、v3.2 三档插话语义（steer / queue / interrupt）。
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { RefObject } from "react";
import type { InboxMode } from "./types";

export interface ComposerProps {
  draft: string;
  onDraftChange: (value: string) => void;
  /** 空闲时 mode 为 undefined（后端直接开新轮）；运行中为三档插话语义 */
  onSubmit: (text: string, mode?: InboxMode) => void;
  onCancel: () => void;
  /** 运行中（state.running 或流式活跃）：Enter 走插话，不抢跑 */
  running?: boolean;
  disabled: boolean;
  modelName: string;
  placeholder?: string;
  textareaRef?: RefObject<HTMLTextAreaElement>;
}

const SLASH_COMMANDS = ["/research", "/draft", "/review", "/audit", "/figure"];
/** 6 行左右的上限（13.5px / 1.6 行高 + 内边距） */
const MAX_HEIGHT = 134;

const MODE_LABEL: Record<InboxMode, string> = {
  steer: "插话（下一步生效）",
  queue: "排队（下一轮）",
  interrupt: "打断并发送",
};

/** Enter=steer / Ctrl(⌘)+Enter=queue / Ctrl(⌘)+Shift+Enter=interrupt */
export function resolveMode(ctrl: boolean, shift: boolean): InboxMode {
  if (ctrl && shift) return "interrupt";
  if (ctrl) return "queue";
  return "steer";
}

export function Composer(props: ComposerProps) {
  const { draft, onDraftChange, onSubmit, onCancel, running = false, disabled, modelName, placeholder, textareaRef } =
    props;
  const localRef = useRef<HTMLTextAreaElement | null>(null);
  const taRef: RefObject<HTMLTextAreaElement> = textareaRef ?? localRef;
  const [mods, setMods] = useState({ ctrl: false, shift: false });

  // textarea 自适应高度（1–6 行）
  useLayoutEffect(() => {
    const el = taRef.current;
    if (!el) return;
    el.style.height = "auto";
    const next = Math.min(el.scrollHeight, MAX_HEIGHT);
    el.style.height = `${next}px`;
    el.style.overflowY = el.scrollHeight > MAX_HEIGHT ? "auto" : "hidden";
  }, [draft, taRef]);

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

  const canSend = !disabled && draft.trim().length > 0;
  const activeMode: InboxMode | undefined = running ? resolveMode(mods.ctrl, mods.shift) : undefined;
  const sendLabel = running ? MODE_LABEL[activeMode ?? "steer"] : "发送";
  const sendClass = running && activeMode === "interrupt" ? "tsl-btn danger" : "tsl-btn primary";
  const sendTitle = running
    ? "Enter 插话（下一步生效）· Ctrl/⌘+Enter 排队（下一轮）· Ctrl/⌘+Shift+Enter 打断并发送"
    : "Enter 发送 · Shift+Enter 换行";

  const send = (mode?: InboxMode) => {
    if (!canSend) return;
    onSubmit(draft.trim(), mode);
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

  return (
    <div className="tsl-composer">
      <div className="tsl-composer-bar">
        {SLASH_COMMANDS.map((cmd) => (
          <button
            key={cmd}
            type="button"
            className="tsl-chip tsl-composer-slash"
            title={`插入命令 ${cmd}`}
            onClick={() => insert(cmd)}
          >
            {cmd}
          </button>
        ))}
        <span className="tsl-chip mono tsl-composer-model" title="当前 Lead 模型">
          {modelName || "未配置模型"}
        </span>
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
          rows={1}
          value={draft}
          disabled={disabled}
          placeholder={
            placeholder ||
            (running
              ? "运行中：Enter 插话（下一步生效），Ctrl/⌘+Enter 排队到下一轮…"
              : "描述要写的章节、要改的问题，或用 / 触发命令…")
          }
          onChange={(e) => onDraftChange(e.target.value)}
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
                // 运行中 Shift+Enter 仍是换行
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
        <div className="tsl-composer-actions">
          {running && (
            <button type="button" className="tsl-btn" onClick={onCancel} title="中断当前运行">
              ■ 停止
            </button>
          )}
          <button
            type="button"
            className={sendClass}
            disabled={!canSend}
            title={sendTitle}
            onClick={(e) => send(running ? resolveMode(e.ctrlKey || e.metaKey, e.shiftKey) : undefined)}
          >
            {sendLabel}
          </button>
        </div>
      </div>

      {disabled && <div className="tsl-composer-note">未选择项目：请先在左栏选择或新建项目</div>}
    </div>
  );
}
