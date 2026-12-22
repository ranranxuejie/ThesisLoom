import { useState } from "react";
import { listRemoteModels, saveWritingProfile, testModelConn } from "./api";
import type { RuntimeModelSettings, WritingProfile } from "./types";

interface ProfileModalProps {
  project: string;
  globalProfile: WritingProfile;
  projectProfile: WritingProfile;
  onClose: () => void;
  onSaved: () => void;
  onToast: (msg: string) => void;
}

export function WritingProfileModal({ project, globalProfile, projectProfile, onClose, onSaved, onToast }: ProfileModalProps) {
  const [scope, setScope] = useState<"global" | "project">("global");
  const initial = scope === "global" ? globalProfile : projectProfile;
  const [form, setForm] = useState<WritingProfile>(initial);
  const [newRule, setNewRule] = useState("");

  const switchScope = (next: "global" | "project") => {
    setScope(next);
    setForm(next === "global" ? globalProfile : projectProfile);
  };

  const addRule = () => {
    if (!newRule.trim()) return;
    setForm((p) => ({ ...p, custom_rules: [...(p.custom_rules || []), newRule.trim()] }));
    setNewRule("");
  };

  return (
    <div className="studio-modal-backdrop" onClick={onClose}>
      <div className="studio-modal" onClick={(e) => e.stopPropagation()}>
        <div className="studio-pane-tabs" style={{ justifyContent: "space-between", alignItems: "center" }}>
          <strong style={{ fontSize: 13.5 }}>持久化写作规范 (跨对话自动生效)</strong>
          <button className="studio-btn" onClick={onClose}>关闭</button>
        </div>
        <div className="studio-scroll">
          <div style={{ display: "flex", gap: 6 }}>
            <button className={`studio-tab ${scope === "global" ? "active" : ""}`} onClick={() => switchScope("global")}>
              全局默认规范（所有项目与新对话通用）
            </button>
            <button className={`studio-tab ${scope === "project" ? "active" : ""}`} onClick={() => switchScope("project")}>
              当前项目覆盖 ({project})
            </button>
          </div>
          <label className="studio-muted">写作语言 / 目标期刊或会议 / 引用格式</label>
          <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr 1fr", gap: 6 }}>
            <input className="studio-input" value={form.language || ""} onChange={(e) => setForm({ ...form, language: e.target.value })} placeholder="Chinese / English" />
            <input className="studio-input" value={form.target_venue || ""} onChange={(e) => setForm({ ...form, target_venue: e.target.value })} placeholder="目标期刊/会议" />
            <input className="studio-input" value={form.citation_style || ""} onChange={(e) => setForm({ ...form, citation_style: e.target.value })} placeholder="IEEE / Author-Year" />
          </div>
          <label className="studio-muted">学术文风与语气要求</label>
          <input className="studio-input" value={form.tone || ""} onChange={(e) => setForm({ ...form, tone: e.target.value })} />
          <label className="studio-muted">禁用 AI 套话词（逗号分隔）</label>
          <input
            className="studio-input"
            value={(form.forbidden_phrases || []).join(", ")}
            onChange={(e) => setForm({ ...form, forbidden_phrases: e.target.value.split(",").map((s) => s.trim()).filter(Boolean) })}
          />
          <label className="studio-muted">个人固定写作特征规则 ({(form.custom_rules || []).length})</label>
          <div style={{ display: "flex", gap: 6 }}>
            <input className="studio-input" style={{ flex: 1 }} value={newRule} onChange={(e) => setNewRule(e.target.value)} placeholder="例如：每章开头先用1句话总结贡献；不要过度夸大提升幅度" />
            <button className="studio-btn" onClick={addRule}>添加规则</button>
          </div>
          {(form.custom_rules || []).map((r, i) => (
            <div key={i} style={{ display: "flex", justifyContent: "space-between", alignItems: "center", fontSize: 12, padding: "4px 8px", border: "1px solid var(--border)", borderRadius: 6 }}>
              <span>{r}</span>
              <button className="studio-btn" onClick={() => setForm({ ...form, custom_rules: form.custom_rules.filter((_, idx) => idx !== i) })}>删除</button>
            </div>
          ))}
        </div>
        <div style={{ padding: 12, borderTop: "1px solid var(--border)", display: "flex", justifyContent: "flex-end", gap: 8 }}>
          <button
            className="studio-btn primary"
            onClick={async () => {
              await saveWritingProfile(project, scope, form);
              onSaved();
              onToast(`已持久化 ${scope === "global" ? "全局" : "项目"} 写作规范`);
              onClose();
            }}
          >
            保存配置
          </button>
        </div>
      </div>
    </div>
  );
}

interface SettingsModalProps {
  runtime: RuntimeModelSettings;
  onChange: (next: RuntimeModelSettings) => void;
  onClose: () => void;
  onToast: (msg: string) => void;
}

export function SettingsModal({ runtime, onChange, onClose, onToast }: SettingsModalProps) {
  const [form, setForm] = useState<RuntimeModelSettings>(runtime);
  const [models, setModels] = useState<string[]>([]);
  const [status, setStatus] = useState("");

  return (
    <div className="studio-modal-backdrop" onClick={onClose}>
      <div className="studio-modal" onClick={(e) => e.stopPropagation()}>
        <div className="studio-pane-tabs" style={{ justifyContent: "space-between", alignItems: "center" }}>
          <strong style={{ fontSize: 13.5 }}>模型接入与异构角色路由设置</strong>
          <button className="studio-btn" onClick={onClose}>关闭</button>
        </div>
        <div className="studio-scroll">
          <label className="studio-muted">Provider 协议</label>
          <select className="studio-select" value={form.model_provider} onChange={(e) => setForm({ ...form, model_provider: e.target.value })}>
            <option value="base_url">OpenAI 兼容 (DeepSeek / OpenAI 等)</option>
            <option value="anthropic">Anthropic Messages 兼容</option>
            <option value="openrouter">OpenRouter</option>
            <option value="doubao">Doubao (Ark)</option>
          </select>
          <label className="studio-muted">Base URL</label>
          <input className="studio-input" value={form.base_url} onChange={(e) => setForm({ ...form, base_url: e.target.value })} placeholder="https://api.deepseek.com/v1" />
          <label className="studio-muted">API Key（仅保存在您本地浏览器）</label>
          <input className="studio-input" type="password" value={form.model_api_key} onChange={(e) => setForm({ ...form, model_api_key: e.target.value })} placeholder="sk-..." />
          <label className="studio-muted">主控模型 Model ID (Thesis Architect & 撰写 & 审稿)</label>
          <div style={{ display: "flex", gap: 6 }}>
            <input className="studio-input" style={{ flex: 1 }} value={form.model} onChange={(e) => setForm({ ...form, model: e.target.value })} placeholder="DeepSeek-V4.1-Flash / gemini-3.1-pro" />
            <button
              className="studio-btn"
              onClick={async () => {
                setStatus("正在拉取模型列表...");
                try {
                  const res = await listRemoteModels(form);
                  setModels(res.models || []);
                  setStatus(`获取到 ${(res.models || []).length} 个模型`);
                } catch (e) {
                  setStatus(String(e));
                }
              }}
            >
              拉取列表
            </button>
          </div>
          {models.length > 0 && (
            <select className="studio-select" value={form.model} onChange={(e) => setForm({ ...form, model: e.target.value })}>
              {models.map((m) => <option key={m} value={m}>{m}</option>)}
            </select>
          )}
          <label className="studio-muted">快模型 Fast Model ID（可选，用于论文摘要抽取；留空则复用主模型）</label>
          <input className="studio-input" value={form.fast_model || ""} onChange={(e) => setForm({ ...form, fast_model: e.target.value })} placeholder="留空即与主模型一致" />
          {status && <div className="studio-muted">{status}</div>}
        </div>
        <div style={{ padding: 12, borderTop: "1px solid var(--border)", display: "flex", justifyContent: "space-between", gap: 8 }}>
          <button
            className="studio-btn"
            onClick={async () => {
              setStatus("正在测试连通性...");
              try {
                const res = await testModelConn(form);
                setStatus(res.message || "连通性测试成功");
              } catch (e) {
                setStatus("失败: " + String(e));
              }
            }}
          >
            测试连通性
          </button>
          <button
            className="studio-btn primary"
            onClick={() => {
              onChange(form);
              onToast("已应用模型配置");
              onClose();
            }}
          >
            保存并使用
          </button>
        </div>
      </div>
    </div>
  );
}
