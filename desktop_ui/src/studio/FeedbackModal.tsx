import { useEffect, useRef, useState } from "react";
import { submitFeedback } from "./api";
import type { StudioModel } from "./contract";

const MAX_TEXT = 4000;
const MAX_IMAGES = 4;
const MAX_IMAGE_BYTES = 5 * 1024 * 1024;
const ALLOWED_IMAGE_TYPES = new Set(["image/png", "image/jpeg", "image/webp", "image/gif"]);

interface PickedImage {
  name: string;
  size: number;
  mime: string;
  dataUrl: string;
}

function readAsDataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result || ""));
    reader.onerror = () => reject(new Error("读取图片失败"));
    reader.readAsDataURL(file);
  });
}

export function FeedbackModal({
  model,
  onClose,
}: {
  model: StudioModel;
  onClose: () => void;
}) {
  const [text, setText] = useState("");
  const [images, setImages] = useState<PickedImage[]>([]);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const textRef = useRef<HTMLTextAreaElement | null>(null);
  const fileRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    const timer = window.setTimeout(() => textRef.current?.focus(), 30);
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.preventDefault();
        onClose();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("keydown", onKey);
    };
  }, [onClose]);

  const addImages = async (files: File[]) => {
    if (!files.length) return;
    const next = [...images];
    let nextError = "";
    for (const file of files) {
      if (next.length >= MAX_IMAGES) {
        nextError = `最多上传 ${MAX_IMAGES} 张图片`;
        break;
      }
      if (!ALLOWED_IMAGE_TYPES.has(file.type)) {
        nextError = `仅支持 PNG、JPG、WebP、GIF 图片：${file.name}`;
        continue;
      }
      if (file.size > MAX_IMAGE_BYTES) {
        nextError = `单张图片不能超过 5 MB：${file.name}`;
        continue;
      }
      try {
        next.push({
          name: file.name || "image",
          size: file.size,
          mime: file.type,
          dataUrl: await readAsDataURL(file),
        });
      } catch {
        nextError = `读取图片失败：${file.name}`;
      }
    }
    setImages(next);
    setError(nextError);
  };

  const submit = async () => {
    if (submitting) return;
    const trimmed = text.trim();
    if (!trimmed && images.length === 0) {
      setError("请填写反馈内容或添加图片");
      return;
    }
    setSubmitting(true);
    setError("");
    try {
      await submitFeedback({
        text: trimmed,
        project: model.state.project || "",
        page: model.state.activeView || "",
        images: images.map((image) => ({ name: image.name, data_base64: image.dataUrl })),
      });
      setSubmitting(false);
      model.actions.toast("反馈已提交，感谢你的建议");
      setText("");
      setImages([]);
      onClose();
    } catch (e) {
      setSubmitting(false);
      setError(e instanceof Error ? e.message : String(e));
    }
  };

  return (
    <div
      className="studio-modal-backdrop"
      role="presentation"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div
        className="studio-modal tsl-feedback-modal"
        role="dialog"
        aria-modal="true"
        aria-labelledby="tsl-feedback-title"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="tsl-feedback-head">
          <div>
            <strong id="tsl-feedback-title" style={{ fontSize: 14.5 }}>
              意见反馈
            </strong>
            <div className="tsl-feedback-hint" style={{ marginTop: 3 }}>
              遇到问题或有改进建议？请描述具体情况，可附截图。
            </div>
          </div>
          <button className="tsl-btn ghost icon" type="button" title="关闭" aria-label="关闭反馈窗口" onClick={onClose}>
            ✕
          </button>
        </div>

        <div className="tsl-feedback-body">
          <div className="tsl-feedback-label">
            <span>反馈内容</span>
            <span className="tsl-feedback-count">
              {text.length} / {MAX_TEXT}
            </span>
          </div>
          <textarea
            ref={textRef}
            className="tsl-textarea tsl-feedback-textarea"
            value={text}
            maxLength={MAX_TEXT}
            placeholder="请描述遇到的问题、出现位置或你的建议…"
            onChange={(e) => setText(e.target.value)}
          />

          <div className="tsl-feedback-label">
            <span>图片（可选）</span>
            <span className="tsl-feedback-count">
              {images.length} / {MAX_IMAGES}
            </span>
          </div>
          <div className="tsl-feedback-upload-row">
            <button
              type="button"
              className="tsl-btn"
              onClick={() => fileRef.current?.click()}
              disabled={submitting || images.length >= MAX_IMAGES}
            >
              添加图片
            </button>
            <span className="tsl-feedback-hint">PNG / JPG / WebP / GIF，单张不超过 5 MB</span>
            <input
              ref={fileRef}
              type="file"
              accept="image/png,image/jpeg,image/webp,image/gif"
              multiple
              style={{ display: "none" }}
              onChange={(e) => {
                const picked = Array.from(e.target.files || []);
                e.currentTarget.value = "";
                void addImages(picked);
              }}
            />
          </div>

          {images.length > 0 && (
            <div className="tsl-feedback-thumbs">
              {images.map((image, index) => (
                <div className="tsl-feedback-thumb" key={`${image.name}-${index}`} title={`${image.name} · ${Math.max(1, Math.round(image.size / 1024))} KB`}>
                  <img src={image.dataUrl} alt={image.name} />
                  <button
                    type="button"
                    className="tsl-feedback-thumb-remove"
                    aria-label={`移除图片 ${image.name}`}
                    title="移除"
                    onClick={() => setImages((prev) => prev.filter((_, i) => i !== index))}
                  >
                    ✕
                  </button>
                </div>
              ))}
            </div>
          )}

          {error && (
            <div className="tsl-feedback-error" role="alert">
              {error}
            </div>
          )}
        </div>

        <div className="tsl-feedback-footer">
          <span className="tsl-feedback-hint">反馈会发送给管理员。</span>
          <div style={{ display: "flex", gap: 8 }}>
            <button type="button" className="tsl-btn ghost" onClick={onClose} disabled={submitting}>
              取消
            </button>
            <button
              type="button"
              className="tsl-btn primary"
              onClick={() => void submit()}
              disabled={submitting || (!text.trim() && images.length === 0)}
            >
              {submitting ? "提交中…" : "提交反馈"}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
