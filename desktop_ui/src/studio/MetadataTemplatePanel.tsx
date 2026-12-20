import { useEffect, useState } from "react";
import {
  buildVenueTemplate,
  fetchVenueTemplates,
  savePaperMetadata,
  venueTemplateRenderUrl,
} from "./api";
import type { AffiliationInfo, AuthorInfo, PaperMetadata, RuntimeModelSettings, VenueTemplate } from "./types";

const EMPTY_AUTHOR: AuthorInfo = { name: "", email: "", orcid: "", affiliation_id: "1", corresponding: false };
const EMPTY_AFF: AffiliationInfo = { id: "1", institution: "", department: "", city: "", country: "" };

export function MetadataTemplatePanel({
  project,
  initialMeta,
  runtime,
  onRefresh,
  onToast,
}: {
  project: string;
  initialMeta?: PaperMetadata;
  runtime: RuntimeModelSettings;
  onRefresh: () => void;
  onToast: (msg: string) => void;
}) {
  const [meta, setMeta] = useState<PaperMetadata>(() => ({
    target_venue: initialMeta?.target_venue || "",
    short_title: initialMeta?.short_title || "",
    authors: initialMeta?.authors?.length ? initialMeta.authors : [{ ...EMPTY_AUTHOR }],
    affiliations: initialMeta?.affiliations?.length ? initialMeta.affiliations : [{ ...EMPTY_AFF }],
    keywords: initialMeta?.keywords || [],
    funding: initialMeta?.funding || "",
    acknowledgements: initialMeta?.acknowledgements || "",
    author_contributions: initialMeta?.author_contributions || "",
    competing_interests: initialMeta?.competing_interests || "",
    data_availability: initialMeta?.data_availability || "",
    ethics_statement: initialMeta?.ethics_statement || "",
    selected_template_id: initialMeta?.selected_template_id || "tpl_ieee_trans",
  }));
  const [kwText, setKwText] = useState((initialMeta?.keywords || []).join("; "));
  const [templates, setTemplates] = useState<VenueTemplate[]>([]);
  const [selectedTpl, setSelectedTpl] = useState(initialMeta?.selected_template_id || "tpl_ieee_trans");
  const [savingMeta, setSavingMeta] = useState(false);
  const [buildOpen, setBuildOpen] = useState(false);
  const [buildingTpl, setBuildingTpl] = useState(false);
  const [venueInput, setVenueInput] = useState(initialMeta?.target_venue || "");
  const [reqInput, setReqInput] = useState("");
  const [metaOpen, setMetaOpen] = useState(false);

  useEffect(() => {
    let alive = true;
    void fetchVenueTemplates(project)
      .then((res) => {
        if (!alive) return;
        setTemplates(res.templates || []);
        if (res.selected_template_id) setSelectedTpl(res.selected_template_id);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [project]);

  const handleSaveMeta = async (overrideTplId?: string) => {
    setSavingMeta(true);
    try {
      const cleanAuthors = (meta.authors || []).filter((a) => a.name.trim());
      const cleanAffs = (meta.affiliations || []).filter((a) => a.institution.trim());
      const cleanKws = kwText
        .split(/[;；,，]/)
        .map((s) => s.trim())
        .filter(Boolean);
      const payload: PaperMetadata = {
        ...meta,
        authors: cleanAuthors,
        affiliations: cleanAffs,
        keywords: cleanKws,
        selected_template_id: overrideTplId || selectedTpl,
      };
      await savePaperMetadata(project, payload);
      onRefresh();
      onToast("已保存论文作者、基金与出版声明元数据");
    } catch (e) {
      onToast(String(e));
    } finally {
      setSavingMeta(false);
    }
  };

  const handleBuildTemplate = async () => {
    if (!venueInput.trim()) {
      onToast("请填写目标期刊或会议名称");
      return;
    }
    setBuildingTpl(true);
    try {
      const res = await buildVenueTemplate(project, venueInput.trim(), reqInput.trim(), runtime, true);
      if (!res.ok || !res.template) {
        onToast(`构建模板失败：${res.message || "未知错误"}`);
        return;
      }
      setTemplates((prev) => [...prev, res.template!]);
      setSelectedTpl(res.template.id);
      setBuildOpen(false);
      onRefresh();
      onToast(`已实时构建并绑定期刊模板：${res.template.name}`);
    } catch (e) {
      onToast(String(e));
    } finally {
      setBuildingTpl(false);
    }
  };

  const authorCount = (meta.authors || []).filter((a) => a.name.trim()).length;
  const activeTpl = templates.find((t) => t.id === selectedTpl) || templates[0];

  return (
    <>
      <div className="studio-card" style={{ gap: 10 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <div>
            <strong style={{ fontSize: 13 }}>动态期刊排版模板中心（AI 实时构建 + 真实信息自动填充）</strong>
            <div className="studio-muted" style={{ fontSize: 12 }}>
              支持内置标准模板，也可让 AI 按目标期刊/会议的栏数、字号、首页基金与文末声明规范实时生成专属 HTML + LaTeX 模板。
            </div>
          </div>
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
            <button className="tsl-btn" onClick={() => setBuildOpen((v) => !v)}>
              {buildOpen ? "收起构建器" : "＋ AI 按期刊实时构建模板"}
            </button>
            <a
              className="tsl-btn primary"
              href={venueTemplateRenderUrl(project, selectedTpl, "html")}
              target="_blank"
              rel="noreferrer"
            >
              按此模板预览排版 ↗
            </a>
            <a className="tsl-btn" href={venueTemplateRenderUrl(project, selectedTpl, "tex")} download>
              导出模板 LaTeX (.tex)
            </a>
          </div>
        </div>

        {buildOpen && (
          <div style={{ display: "flex", flexDirection: "column", gap: 8, paddingTop: 10, borderTop: "1px solid var(--border)" }}>
            <input
              className="tsl-input"
              placeholder="目标期刊/会议名称（如 Nature Communications / IEEE TMI / NeurIPS / 计算机学报）"
              value={venueInput}
              onChange={(e) => setVenueInput(e.target.value)}
            />
            <textarea
              className="tsl-input"
              style={{ minHeight: 68 }}
              placeholder="粘贴或描述期刊排版与附加信息要求（如：双栏 10pt Times、首页标注通讯作者与 ORCID、文末含 Data Availability 与 CRediT 贡献声明、数字编号引用）…"
              value={reqInput}
              onChange={(e) => setReqInput(e.target.value)}
            />
            <div style={{ display: "flex", justifyContent: "flex-end", gap: 6 }}>
              <button className="tsl-btn ghost" onClick={() => setBuildOpen(false)}>取消</button>
              <button className="tsl-btn primary" disabled={buildingTpl} onClick={() => void handleBuildTemplate()}>
                {buildingTpl ? "AI 构建模板中…" : "生成并绑定此期刊模板"}
              </button>
            </div>
          </div>
        )}

        <div className="tsl-v45-grid">
          {templates.map((t) => (
            <div
              key={t.id}
              className={`tsl-v45-tplcard ${selectedTpl === t.id ? "selected" : ""}`}
              style={{ cursor: "pointer" }}
              onClick={() => {
                setSelectedTpl(t.id);
                void handleSaveMeta(t.id);
              }}
            >
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 6 }}>
                <strong style={{ fontSize: 12.5 }}>{t.name}</strong>
                <span className={`tsl-chip ${selectedTpl === t.id ? "ok" : ""}`}>
                  {selectedTpl === t.id ? "当前选中" : t.builtin ? "内置" : "AI 动态构建"}
                </span>
              </div>
              <div className="studio-muted" style={{ fontSize: 11.5, lineHeight: 1.5 }}>{t.description}</div>
            </div>
          ))}
        </div>
        {activeTpl && (
          <div className="studio-muted" style={{ fontSize: 11.5 }}>
            当前绑定模板：<strong>{activeTpl.name}</strong>（{activeTpl.venue}）— 预览窗口支持浏览器一键 Ctrl+P 另存出版级 PDF。
          </div>
        )}
      </div>

      <div className="studio-card" style={{ gap: 10 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <div>
            <strong style={{ fontSize: 13 }}>论文作者、机构、基金与文末声明（真实出版元数据）</strong>
            <div style={{ display: "flex", gap: 6, marginTop: 6, flexWrap: "wrap" }}>
              <span className={`tsl-chip ${authorCount > 0 ? "ok" : ""}`}>作者 {authorCount} 位</span>
              <span className={`tsl-chip ${meta.funding?.trim() ? "ok" : ""}`}>
                {meta.funding?.trim() ? "基金资助已填" : "待填基金"}
              </span>
              <span className={`tsl-chip ${meta.data_availability?.trim() || meta.competing_interests?.trim() ? "ok" : ""}`}>
                {meta.data_availability?.trim() || meta.competing_interests?.trim() ? "文末声明已填" : "待填声明"}
              </span>
            </div>
          </div>
          <div style={{ display: "flex", gap: 6 }}>
            <button className="tsl-btn" onClick={() => setMetaOpen((v) => !v)}>
              {metaOpen ? "收起元数据表单" : "编辑作者 / 基金 / 声明"}
            </button>
            {metaOpen && (
              <button className="tsl-btn primary" disabled={savingMeta} onClick={() => void handleSaveMeta()}>
                {savingMeta ? "保存中…" : "保存元数据"}
              </button>
            )}
          </div>
        </div>

        {metaOpen && (
          <div style={{ display: "flex", flexDirection: "column", gap: 10, paddingTop: 10, borderTop: "1px solid var(--border)" }}>
            <div className="tsl-v45-grid">
              <input className="tsl-input" placeholder="目标期刊 / 会议（如 IEEE TMI）" value={meta.target_venue || ""} onChange={(e) => setMeta({ ...meta, target_venue: e.target.value })} />
              <input className="tsl-input" placeholder="关键词（分号或逗号分隔）" value={kwText} onChange={(e) => setKwText(e.target.value)} />
            </div>

            <div>
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 6 }}>
                <span style={{ fontSize: 12, fontWeight: 600 }}>作者列表</span>
                <button className="tsl-btn ghost tsl-doc-tool" onClick={() => setMeta({ ...meta, authors: [...(meta.authors || []), { ...EMPTY_AUTHOR }] })}>
                  ＋ 添加作者
                </button>
              </div>
              {(meta.authors || []).map((au, idx) => (
                <div key={idx} style={{ display: "grid", gridTemplateColumns: "1.2fr 0.6fr 1.2fr 1fr auto", gap: 6, marginBottom: 6, alignItems: "center" }}>
                  <input className="tsl-input" placeholder="姓名" value={au.name} onChange={(e) => {
                    const next = [...(meta.authors || [])]; next[idx] = { ...au, name: e.target.value }; setMeta({ ...meta, authors: next });
                  }} />
                  <input className="tsl-input" placeholder="单位序号(1)" value={au.affiliation_id || ""} onChange={(e) => {
                    const next = [...(meta.authors || [])]; next[idx] = { ...au, affiliation_id: e.target.value }; setMeta({ ...meta, authors: next });
                  }} />
                  <input className="tsl-input" placeholder="Email" value={au.email || ""} onChange={(e) => {
                    const next = [...(meta.authors || [])]; next[idx] = { ...au, email: e.target.value }; setMeta({ ...meta, authors: next });
                  }} />
                  <input className="tsl-input" placeholder="ORCID" value={au.orcid || ""} onChange={(e) => {
                    const next = [...(meta.authors || [])]; next[idx] = { ...au, orcid: e.target.value }; setMeta({ ...meta, authors: next });
                  }} />
                  <label style={{ fontSize: 11.5, display: "flex", alignItems: "center", gap: 3, whiteSpace: "nowrap" }}>
                    <input type="checkbox" checked={Boolean(au.corresponding)} onChange={(e) => {
                      const next = [...(meta.authors || [])]; next[idx] = { ...au, corresponding: e.target.checked }; setMeta({ ...meta, authors: next });
                    }} /> 通讯*
                  </label>
                </div>
              ))}
            </div>

            <div>
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 6 }}>
                <span style={{ fontSize: 12, fontWeight: 600 }}>单位 / 机构列表</span>
                <button className="tsl-btn ghost tsl-doc-tool" onClick={() => setMeta({ ...meta, affiliations: [...(meta.affiliations || []), { ...EMPTY_AFF, id: String((meta.affiliations?.length || 0) + 1) }] })}>
                  ＋ 添加机构
                </button>
              </div>
              {(meta.affiliations || []).map((af, idx) => (
                <div key={idx} style={{ display: "grid", gridTemplateColumns: "56px 1.4fr 1.2fr 0.9fr", gap: 6, marginBottom: 6 }}>
                  <input className="tsl-input" placeholder="序号" value={af.id} onChange={(e) => {
                    const next = [...(meta.affiliations || [])]; next[idx] = { ...af, id: e.target.value }; setMeta({ ...meta, affiliations: next });
                  }} />
                  <input className="tsl-input" placeholder="大学 / 机构名称" value={af.institution} onChange={(e) => {
                    const next = [...(meta.affiliations || [])]; next[idx] = { ...af, institution: e.target.value }; setMeta({ ...meta, affiliations: next });
                  }} />
                  <input className="tsl-input" placeholder="学院 / 实验室" value={af.department || ""} onChange={(e) => {
                    const next = [...(meta.affiliations || [])]; next[idx] = { ...af, department: e.target.value }; setMeta({ ...meta, affiliations: next });
                  }} />
                  <input className="tsl-input" placeholder="城市, 国家" value={af.city || ""} onChange={(e) => {
                    const next = [...(meta.affiliations || [])]; next[idx] = { ...af, city: e.target.value }; setMeta({ ...meta, affiliations: next });
                  }} />
                </div>
              ))}
            </div>

            <div className="tsl-v45-grid">
              <textarea className="tsl-input" style={{ minHeight: 54 }} placeholder="基金资助（Funding，如 NSFC 625xxxxx）" value={meta.funding || ""} onChange={(e) => setMeta({ ...meta, funding: e.target.value })} />
              <textarea className="tsl-input" style={{ minHeight: 54 }} placeholder="致谢（Acknowledgements）" value={meta.acknowledgements || ""} onChange={(e) => setMeta({ ...meta, acknowledgements: e.target.value })} />
              <textarea className="tsl-input" style={{ minHeight: 54 }} placeholder="作者贡献（CRediT Author Contributions）" value={meta.author_contributions || ""} onChange={(e) => setMeta({ ...meta, author_contributions: e.target.value })} />
              <textarea className="tsl-input" style={{ minHeight: 54 }} placeholder="利益冲突声明（Competing Interests）" value={meta.competing_interests || ""} onChange={(e) => setMeta({ ...meta, competing_interests: e.target.value })} />
              <textarea className="tsl-input" style={{ minHeight: 54 }} placeholder="数据与代码可用性（Data & Code Availability）" value={meta.data_availability || ""} onChange={(e) => setMeta({ ...meta, data_availability: e.target.value })} />
              <textarea className="tsl-input" style={{ minHeight: 54 }} placeholder="伦理审查声明（Ethics Statement，如适用）" value={meta.ethics_statement || ""} onChange={(e) => setMeta({ ...meta, ethics_statement: e.target.value })} />
            </div>
          </div>
        )}
      </div>
    </>
  );
}
