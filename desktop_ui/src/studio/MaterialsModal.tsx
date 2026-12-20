// 项目素材录入：论文题目 + 原始实验素材（不可变事实源）。
// 保存后后端会立即做一次数值一致性审计，并刷新工作区。
import { useState } from "react";
import { saveMaterials } from "./api";
import type { Blackboard } from "./types";

interface Props {
  project: string;
  bb: Blackboard;
  onClose: () => void;
  onSaved: () => void;
  onToast: (msg: string) => void;
}

export function MaterialsModal({ project, bb, onClose, onSaved, onToast }: Props) {
  const [title, setTitle] = useState(bb.title || "");
  const [raw, setRaw] = useState(bb.raw_materials || "");
  const [busy, setBusy] = useState(false);

  const save = async () => {
    if (busy) return;
    setBusy(true);
    try {
      await saveMaterials(project, title.trim(), raw);
      onSaved();
      onToast("已保存原始素材，并触发数值一致性审计");
      onClose();
    } catch (e) {
      onToast(String(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="studio-modal-backdrop" onClick={onClose}>
      <div className="studio-modal" onClick={(e) => e.stopPropagation()} style={{ width: "min(860px, 94vw)" }}>
        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "space-between",
            padding: "12px 16px",
            borderBottom: "1px solid var(--border)",
            flexShrink: 0,
          }}
        >
          <div>
            <strong style={{ fontSize: 13.5 }}>项目素材 · 事实真源</strong>
            <div className="tsl-muted" style={{ marginTop: 2 }}>
              粘贴实验表格、指标、消融结果与写作要求。系统会把这里当作不可变事实：正文数字必须逐字一致，缺失处标【待补充】。
            </div>
          </div>
          <button className="tsl-btn ghost icon" onClick={onClose} title="关闭">
            ✕
          </button>
        </div>

        <div style={{ padding: "12px 16px", display: "flex", flexDirection: "column", gap: 10, minHeight: 0, overflow: "auto" }}>
          <label className="tsl-muted">论文题目</label>
          <input
            className="tsl-input"
            value={title}
            onChange={(e) => setTitle(e.target.value)}
            placeholder="例如：面向标签稀缺场景的半监督图神经网络工业物联网故障诊断"
          />
          <label className="tsl-muted">
            原始实验素材 / 写作要求（{raw.length} 字）
          </label>
          <textarea
            className="tsl-textarea"
            style={{ minHeight: 340, fontFamily: "var(--font-mono)", fontSize: 12, lineHeight: 1.6 }}
            value={raw}
            onChange={(e) => setRaw(e.target.value)}
            placeholder={"示例：\n数据集 A：准确率 94.7%，F1 = 0.931，时延 38ms\n数据集 B：准确率 91.2%，F1 = 0.902，时延 41ms\n消融：去掉时序注意力后 F1 下降 3.4 个百分点\n未做跨设备迁移实验"}
          />
        </div>

        <div
          style={{
            display: "flex",
            alignItems: "center",
            justifyContent: "flex-end",
            gap: 8,
            padding: "10px 16px",
            borderTop: "1px solid var(--border)",
            flexShrink: 0,
          }}
        >
          <span className="tsl-muted" style={{ marginRight: "auto" }}>
            保存后自动跑一次跨章节数值一致性审计
          </span>
          <button className="tsl-btn" onClick={onClose}>
            取消
          </button>
          <button className="tsl-btn primary" onClick={() => void save()} disabled={busy}>
            {busy ? "保存中…" : "保存素材"}
          </button>
        </div>
      </div>
    </div>
  );
}
