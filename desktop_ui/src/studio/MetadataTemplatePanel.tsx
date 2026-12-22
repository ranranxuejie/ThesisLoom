import { useEffect, useState } from "react";
import {
  buildVenueTemplate,
  fetchVenueTemplates,
  savePaperMetadata,
  venueTemplateRenderUrl,
} from "./api";
import type {
  AffiliationInfo,
  AuthorInfo,
  PaperMetadata,
  RuntimeModelSettings,
  StudioView,
  VenueTemplate,
} from "./types";

const EMPTY_AUTHOR: AuthorInfo = { name: "", email: "", orcid: "", affiliation_id: "1", corresponding: false };
const EMPTY_AFF: AffiliationInfo = { id: "1", institution: "", department: "", city: "", country: "" };

function metaFromInitial(initialMeta?: PaperMetadata): PaperMetadata {
  return {
    target_venue: initialMeta?.target_venue || "",
    short_title: initialMeta?.short_title || "",
    authors: initialMeta?.authors?.length ? initialMeta.authors.map((a) => ({ ...a })) : [{ ...EMPTY_AUTHOR }],
    affiliations: initialMeta?.affiliations?.length
      ? initialMeta.affiliations.map((a) => ({ ...a }))
      : [{ ...EMPTY_AFF }],
    keywords: initialMeta?.keywords?.length ? [...initialMeta.keywords] : [],
    funding: initialMeta?.funding || "",
    acknowledgements: initialMeta?.acknowledgements || "",
    author_contributions: initialMeta?.author_contributions || "",
    competing_interests: initialMeta?.competing_interests || "",
    data_availability: initialMeta?.data_availability || "",
    ethics_statement: initialMeta?.ethics_statement || "",
    selected_template_id: initialMeta?.selected_template_id || "tpl_ieee_trans",
  };
}

export function MetadataTemplatePanel({
  project,
  initialMeta,
  runtime,
  onRefresh,
  onToast,
  paperTitle,
  abstractWordCount,
  sections,
  onOpenView,
}: {
  project: string;
  initialMeta?: PaperMetadata;
  runtime: RuntimeModelSettings;
  onRefresh: () => void;
  onToast: (msg: string) => void;
  paperTitle?: string;
  abstractWordCount?: number;
  sections?: Array<{ id: string; title: string; word_count?: number }>;
  onOpenView?: (view: StudioView) => void;
}) {
  const [meta, setMeta] = useState<PaperMetadata>(() => metaFromInitial(initialMeta));
  const [templates, setTemplates] = useState<VenueTemplate[]>([]);
  const [selectedTpl, setSelectedTpl] = useState(initialMeta?.selected_template_id || "tpl_ieee_trans");
  const [savingMeta, setSavingMeta] = useState(false);
  const [buildOpen, setBuildOpen] = useState(false);
  const [buildingTpl, setBuildingTpl] = useState(false);
  const [venueInput, setVenueInput] = useState(initialMeta?.target_venue || "");
  const [reqInput, setReqInput] = useState("");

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

  useEffect(() => {
    setMeta(metaFromInitial(initialMeta));
    setSelectedTpl(initialMeta?.selected_template_id || "tpl_ieee_trans");
    setVenueInput(initialMeta?.target_venue || "");
    // initialMeta 只在切换项目时重置草稿，避免后台刷新覆盖正在编辑的内容。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [project]);

  const handleSaveMeta = async (overrideTplId?: string) => {
    setSavingMeta(true);
    try {
      const cleanAuthors = (meta.authors || []).filter((a) => a.name.trim());
      const cleanAffs = (meta.affiliations || []).filter((a) => a.institution.trim());
      const cleanKws: string[] = [];
      const seen = new Set<string>();
      for (const raw of meta.keywords || []) {
        const kw = raw.trim();
        if (!kw) continue;
        const key = kw.toLowerCase();
        if (seen.has(key)) continue;
        seen.add(key);
        cleanKws.push(kw);
      }
      const payload: PaperMetadata = {
        ...meta,
        authors: cleanAuthors,
        affiliations: cleanAffs,
        keywords: cleanKws,
        selected_template_id: overrideTplId || selectedTpl,
      };
      await savePaperMetadata(project, payload);
      setMeta(payload);
      onRefresh();
      onToast("已保存关键信息，并更新导出前核查");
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

  const updateMeta = (patch: Partial<PaperMetadata>) => setMeta((prev) => ({ ...prev, ...patch }));

  const addAuthor = () => {
    setMeta((prev) => ({
      ...prev,
      authors: [
        ...(prev.authors || []),
        { ...EMPTY_AUTHOR, affiliation_id: prev.affiliations?.[0]?.id || "" },
      ],
    }));
  };

  const updateAuthor = (idx: number, patch: Partial<AuthorInfo>) => {
    setMeta((prev) => {
      const next = [...(prev.authors || [])];
      if (!next[idx]) return prev;
      next[idx] = { ...next[idx], ...patch };
      return { ...prev, authors: next };
    });
  };

  const removeAuthor = (idx: number) => {
    setMeta((prev) => ({ ...prev, authors: (prev.authors || []).filter((_, i) => i !== idx) }));
  };

  const addAffiliation = () => {
    setMeta((prev) => {
      const affs = prev.affiliations || [];
      const used = new Set(affs.map((a) => a.id));
      let n = 1;
      while (used.has(String(n))) n += 1;
      return { ...prev, affiliations: [...affs, { ...EMPTY_AFF, id: String(n) }] };
    });
  };

  const removeAffiliation = (idx: number) => {
    setMeta((prev) => {
      const affs = prev.affiliations || [];
      const removed = affs[idx];
      const nextAffs = affs.filter((_, i) => i !== idx);
      const fallback = nextAffs[0]?.id || "";
      const nextAuthors = (prev.authors || []).map((au) =>
        removed && au.affiliation_id === removed.id ? { ...au, affiliation_id: fallback } : au,
      );
      return { ...prev, affiliations: nextAffs, authors: nextAuthors };
    });
  };

  const updateAffiliation = (idx: number, patch: Partial<AffiliationInfo>) => {
    setMeta((prev) => {
      const next = [...(prev.affiliations || [])];
      if (!next[idx]) return prev;
      const old = next[idx];
      next[idx] = { ...old, ...patch };
      let authors = prev.authors || [];
      if (patch.id !== undefined && patch.id !== old.id) {
        authors = authors.map((au) =>
          au.affiliation_id === old.id ? { ...au, affiliation_id: patch.id || "" } : au,
        );
      }
      return { ...prev, affiliations: next, authors };
    });
  };

  const addKeyword = () => {
    setMeta((prev) => ({ ...prev, keywords: [...(prev.keywords || []), ""] }));
  };

  const updateKeyword = (idx: number, value: string) => {
    setMeta((prev) => {
      const next = [...(prev.keywords || [])];
      next[idx] = value;
      return { ...prev, keywords: next };
    });
  };

  const removeKeyword = (idx: number) => {
    setMeta((prev) => ({ ...prev, keywords: (prev.keywords || []).filter((_, i) => i !== idx) }));
  };

  const authorCount = (meta.authors || []).filter((a) => a.name.trim()).length;
  const keywordCount = (meta.keywords || []).filter((k) => k.trim()).length;
  const hasDeclarations = Boolean(
    meta.funding?.trim() ||
      meta.acknowledgements?.trim() ||
      meta.competing_interests?.trim() ||
      meta.data_availability?.trim() ||
      meta.ethics_statement?.trim() ||
      meta.author_contributions?.trim(),
  );
  const activeTpl = templates.find((t) => t.id === selectedTpl) || templates[0];

  return (
    <>
      <div className="studio-card tsl-export-form" style={{ gap: 14 }}>
        <div className="tsl-export-form-head">
          <div>
            <div className="tsl-export-kicker">PRE-EXPORT CHECK</div>
            <strong className="tsl-export-title">导出前关键信息核查</strong>
            <p className="tsl-export-sub">
              直接点击字段修改；作者、机构与关键词支持随时添加、删除。修改后点击“保存并更新核查”。
            </p>
          </div>
          <div className="tsl-export-actions">
            <button className="tsl-btn primary" disabled={savingMeta} onClick={() => void handleSaveMeta()}>
              {savingMeta ? "保存中…" : "保存并更新核查"}
            </button>
          </div>
        </div>

        <div className="tsl-export-check-strip">
          <div className="tsl-export-check-item">
            <span className="tsl-export-check-label">论文标题</span>
            <div className="tsl-export-check-value">
              {paperTitle?.trim() ? <strong>{paperTitle}</strong> : <span className="tsl-chip warn">待补充标题</span>}
            </div>
          </div>
          <div className="tsl-export-check-item">
            <span className="tsl-export-check-label">摘要</span>
            <div className="tsl-export-check-value">
              {(abstractWordCount || 0) > 0 ? (
                <span className="tsl-chip ok">已就绪 · {abstractWordCount} 字</span>
              ) : (
                <span className="tsl-chip warn">尚未撰写摘要</span>
              )}
            </div>
          </div>
          <div className="tsl-export-check-item tsl-export-check-item-wide">
            <span className="tsl-export-check-label">章节结构</span>
            <div className="tsl-export-check-value">
              {(sections || []).length === 0 ? (
                <span className="tsl-chip warn">暂无章节</span>
              ) : (
                (sections || []).map((s) => (
                  <span key={s.id} className="tsl-chip mono">
                    {s.title || s.id} ({s.word_count || 0})
                  </span>
                ))
              )}
            </div>
          </div>
          <div className="tsl-export-check-item tsl-export-check-item-wide">
            <span className="tsl-export-check-label">填写进度</span>
            <div className="tsl-export-check-value">
              <span className={`tsl-chip ${authorCount > 0 ? "ok" : "warn"}`}>作者 {authorCount} 位</span>
              <span className={`tsl-chip ${keywordCount > 0 ? "ok" : "warn"}`}>关键词 {keywordCount} 个</span>
              <span className={`tsl-chip ${meta.funding?.trim() ? "ok" : "warn"}`}>
                {meta.funding?.trim() ? "基金已填" : "待填基金"}
              </span>
              <span className={`tsl-chip ${hasDeclarations ? "ok" : "warn"}`}>
                {hasDeclarations ? "文末声明已填" : "待填文末声明"}
              </span>
            </div>
          </div>
        </div>

        {onOpenView && (
          <div className="tsl-export-canvas-hint">
            <span>论文标题与摘要正文在论文画布中编辑；作者、机构、关键词和声明可直接在下方填写。</span>
            <button type="button" className="tsl-btn ghost" onClick={() => onOpenView("canvas")}>
              去论文画布修改标题与摘要
            </button>
          </div>
        )}

        <div className="tsl-export-form-body">
          <section className="tsl-export-section">
            <div className="tsl-export-section-head">
              <div>
                <strong>期刊与题目信息</strong>
                <span>目标期刊、短标题会用于排版模板与导出文件。</span>
              </div>
            </div>
            <div className="tsl-export-field-grid">
              <label className="tsl-export-field">
                <span>目标期刊 / 会议</span>
                <input
                  className="tsl-input"
                  placeholder="如 IEEE TMI / Nature Communications"
                  value={meta.target_venue || ""}
                  onChange={(e) => updateMeta({ target_venue: e.target.value })}
                />
              </label>
              <label className="tsl-export-field">
                <span>短标题 / Running title</span>
                <input
                  className="tsl-input"
                  placeholder="可选，用于页眉或投稿系统"
                  value={meta.short_title || ""}
                  onChange={(e) => updateMeta({ short_title: e.target.value })}
                />
              </label>
            </div>
          </section>

          <section className="tsl-export-section">
            <div className="tsl-export-section-head">
              <div>
                <strong>作者</strong>
                <span>可添加多位作者；单位序号对应下方机构列表。</span>
              </div>
              <button type="button" className="tsl-btn ghost tsl-doc-tool" onClick={addAuthor}>
                ＋ 添加作者
              </button>
            </div>
            <div className="tsl-export-list">
              {(meta.authors || []).map((au, idx) => (
                <div className="tsl-export-author-row" key={idx}>
                  <div className="tsl-export-row-index" aria-hidden="true">
                    {String(idx + 1).padStart(2, "0")}
                  </div>
                  <div className="tsl-export-author-grid">
                    <label className="tsl-export-field">
                      <span>姓名</span>
                      <input
                        className="tsl-input"
                        placeholder="作者姓名"
                        value={au.name}
                        onChange={(e) => updateAuthor(idx, { name: e.target.value })}
                      />
                    </label>
                    <label className="tsl-export-field">
                      <span>单位</span>
                      <select
                        className="tsl-input"
                        value={au.affiliation_id || ""}
                        onChange={(e) => updateAuthor(idx, { affiliation_id: e.target.value })}
                      >
                        <option value="">未指定</option>
                        {(meta.affiliations || []).map((af) => (
                          <option key={af.id} value={af.id}>
                            {af.id} · {af.institution || "未命名机构"}
                          </option>
                        ))}
                        {au.affiliation_id &&
                          !(meta.affiliations || []).some((af) => af.id === au.affiliation_id) && (
                            <option value={au.affiliation_id}>{au.affiliation_id} · 未匹配机构</option>
                          )}
                      </select>
                    </label>
                    <label className="tsl-export-field">
                      <span>Email</span>
                      <input
                        className="tsl-input"
                        placeholder="name@example.edu"
                        value={au.email || ""}
                        onChange={(e) => updateAuthor(idx, { email: e.target.value })}
                      />
                    </label>
                    <label className="tsl-export-field">
                      <span>ORCID</span>
                      <input
                        className="tsl-input"
                        placeholder="0000-0000-0000-0000"
                        value={au.orcid || ""}
                        onChange={(e) => updateAuthor(idx, { orcid: e.target.value })}
                      />
                    </label>
                    <label className="tsl-export-corresponding">
                      <input
                        type="checkbox"
                        checked={Boolean(au.corresponding)}
                        onChange={(e) => updateAuthor(idx, { corresponding: e.target.checked })}
                      />
                      通讯作者
                    </label>
                  </div>
                  <button
                    type="button"
                    className="tsl-btn ghost tsl-export-remove"
                    title="删除这位作者"
                    onClick={() => removeAuthor(idx)}
                  >
                    删除
                  </button>
                </div>
              ))}
              {(meta.authors || []).length === 0 && (
                <div className="tsl-export-empty">暂无作者，点击“添加作者”开始填写。</div>
              )}
            </div>
          </section>

          <section className="tsl-export-section">
            <div className="tsl-export-section-head">
              <div>
                <strong>单位 / 机构</strong>
                <span>序号可在作者行的“单位”下拉框中选择；删除机构时，相关作者会自动改到剩余机构。</span>
              </div>
              <button type="button" className="tsl-btn ghost tsl-doc-tool" onClick={addAffiliation}>
                ＋ 添加机构
              </button>
            </div>
            <div className="tsl-export-list">
              {(meta.affiliations || []).map((af, idx) => (
                <div className="tsl-export-affiliation-row" key={idx}>
                  <label className="tsl-export-field tsl-export-aff-id">
                    <span>序号</span>
                    <input
                      className="tsl-input"
                      placeholder="1"
                      value={af.id}
                      onChange={(e) => updateAffiliation(idx, { id: e.target.value })}
                    />
                  </label>
                  <label className="tsl-export-field">
                    <span>机构名称</span>
                    <input
                      className="tsl-input"
                      placeholder="大学 / 研究机构"
                      value={af.institution}
                      onChange={(e) => updateAffiliation(idx, { institution: e.target.value })}
                    />
                  </label>
                  <label className="tsl-export-field">
                    <span>学院 / 实验室</span>
                    <input
                      className="tsl-input"
                      placeholder="学院、系或实验室"
                      value={af.department || ""}
                      onChange={(e) => updateAffiliation(idx, { department: e.target.value })}
                    />
                  </label>
                  <label className="tsl-export-field">
                    <span>城市 / 国家</span>
                    <input
                      className="tsl-input"
                      placeholder="Shanghai, China"
                      value={af.city || ""}
                      onChange={(e) => updateAffiliation(idx, { city: e.target.value })}
                    />
                  </label>
                  <button
                    type="button"
                    className="tsl-btn ghost tsl-export-remove"
                    title="删除这个机构"
                    onClick={() => removeAffiliation(idx)}
                  >
                    删除
                  </button>
                </div>
              ))}
              {(meta.affiliations || []).length === 0 && (
                <div className="tsl-export-empty">暂无机构，点击“添加机构”开始填写。</div>
              )}
            </div>
          </section>

          <section className="tsl-export-section">
            <div className="tsl-export-section-head">
              <div>
                <strong>关键词</strong>
                <span>数量不限，可逐个添加、修改或删除；保存时会自动去重。</span>
              </div>
              <button type="button" className="tsl-btn ghost tsl-doc-tool" onClick={addKeyword}>
                ＋ 添加关键词
              </button>
            </div>
            <div className="tsl-export-keyword-list">
              {(meta.keywords || []).map((kw, idx) => (
                <div className="tsl-export-keyword-row" key={idx}>
                  <input
                    className="tsl-input"
                    placeholder={`关键词 ${idx + 1}`}
                    value={kw}
                    onChange={(e) => updateKeyword(idx, e.target.value)}
                  />
                  <button
                    type="button"
                    className="tsl-btn ghost tsl-export-remove"
                    title="删除这个关键词"
                    onClick={() => removeKeyword(idx)}
                  >
                    删除
                  </button>
                </div>
              ))}
              {(meta.keywords || []).length === 0 && (
                <div className="tsl-export-empty">暂无关键词，点击“添加关键词”开始填写。</div>
              )}
            </div>
          </section>

          <section className="tsl-export-section">
            <div className="tsl-export-section-head">
              <div>
                <strong>基金与文末声明</strong>
                <span>这些内容会写入期刊模板与导出文件。</span>
              </div>
            </div>
            <div className="tsl-export-field-grid">
              <label className="tsl-export-field">
                <span>基金资助（Funding）</span>
                <textarea
                  className="tsl-input"
                  placeholder="如 NSFC 625xxxxx"
                  value={meta.funding || ""}
                  onChange={(e) => updateMeta({ funding: e.target.value })}
                />
              </label>
              <label className="tsl-export-field">
                <span>致谢（Acknowledgements）</span>
                <textarea
                  className="tsl-input"
                  placeholder="感谢提供帮助的个人或机构"
                  value={meta.acknowledgements || ""}
                  onChange={(e) => updateMeta({ acknowledgements: e.target.value })}
                />
              </label>
              <label className="tsl-export-field">
                <span>作者贡献（CRediT）</span>
                <textarea
                  className="tsl-input"
                  placeholder="Conceptualization, Methodology, ..."
                  value={meta.author_contributions || ""}
                  onChange={(e) => updateMeta({ author_contributions: e.target.value })}
                />
              </label>
              <label className="tsl-export-field">
                <span>利益冲突声明（Competing Interests）</span>
                <textarea
                  className="tsl-input"
                  placeholder="The authors declare no competing interests."
                  value={meta.competing_interests || ""}
                  onChange={(e) => updateMeta({ competing_interests: e.target.value })}
                />
              </label>
              <label className="tsl-export-field">
                <span>数据与代码可用性（Data & Code Availability）</span>
                <textarea
                  className="tsl-input"
                  placeholder="数据与代码的获取方式"
                  value={meta.data_availability || ""}
                  onChange={(e) => updateMeta({ data_availability: e.target.value })}
                />
              </label>
              <label className="tsl-export-field">
                <span>伦理审查声明（Ethics Statement）</span>
                <textarea
                  className="tsl-input"
                  placeholder="如适用"
                  value={meta.ethics_statement || ""}
                  onChange={(e) => updateMeta({ ethics_statement: e.target.value })}
                />
              </label>
            </div>
          </section>
        </div>
      </div>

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
    </>
  );
}
