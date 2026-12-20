import { useState } from "react";
import { API_BASE_URL, generatePythonFigure } from "./api";
import type { FigureAsset, RuntimeModelSettings } from "./types";

const CHART_STYLES = [
  { id: "raincloud", label: "Raincloud 云雨分布图 (Nature/Science)" },
  { id: "cleveland_dot_range", label: "Cleveland 点距对比图 (Baseline vs Ours)" },
  { id: "lollipop", label: "Lollipop 棒棒糖增益图 (消融/对比)" },
  { id: "diverging_heatmap", label: "Diverging 相关性/消融热力图" },
  { id: "radar", label: "多维能力雷达图 (Radar)" },
  { id: "line_band", label: "带置信区间收敛/误差带曲线" },
  { id: "bar_ci", label: "误差棒分组柱状图 (Editorial Style)" },
  { id: "custom", label: "自定义顶刊科研结果图" },
];

function resolveFigUrl(u?: string): string {
  if (!u) return "";
  return u.startsWith("/api/") ? `${API_BASE_URL}${u}` : u;
}

export function FigureStudioCard({
  project,
  figures,
  runtime,
  onRefresh,
  onToast,
}: {
  project: string;
  figures: FigureAsset[];
  runtime: RuntimeModelSettings;
  onRefresh: () => void;
  onToast: (msg: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [figId, setFigId] = useState("fig1_results");
  const [title, setTitle] = useState("");
  const [caption, setCaption] = useState("");
  const [sectionId, setSectionId] = useState("experiments");
  const [chartType, setChartType] = useState("cleveland_dot_range");
  const [instruction, setInstruction] = useState("");
  const [existingCode, setExistingCode] = useState("");

  const startRedraw = (f: FigureAsset) => {
    setFigId(f.id);
    setTitle(f.title);
    setCaption(f.caption);
    setSectionId(f.section_id || "experiments");
    setChartType(f.chart_type || "custom");
    setExistingCode(f.code || "");
    setInstruction("使用内置 editorial_theme 统一字体、配色与留白，提升至顶刊 300 DPI 出版美感，不改动原始数据。");
    setOpen(true);
  };

  const runGenerate = async () => {
    if (!title.trim() && !instruction.trim()) {
      onToast("请填写图表标题或绘图要求");
      return;
    }
    setBusy(true);
    try {
      const res = await generatePythonFigure(project, {
        figure_id: figId.trim() || "fig_custom",
        title: title.trim() || figId.trim(),
        caption: caption.trim() || title.trim(),
        section_id: sectionId.trim() || "experiments",
        chart_type: chartType,
        instruction: instruction.trim() || `根据项目实验数据绘制一张 ${chartType} 风格的顶刊科研结果图`,
        code: existingCode.trim() || undefined,
        auto_embed: true,
        runtime,
      });
      if (!res.ok) {
        onToast(`绘图失败：${res.message || res.stderr || "请检查要求"}`);
        return;
      }
      onToast(`已生成并自动嵌入科研图：${res.figure?.title || figId}`);
      setOpen(false);
      setExistingCode("");
      onRefresh();
    } catch (e) {
      onToast(String(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="studio-card" style={{ gap: 10 }}>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
        <div>
          <strong style={{ fontSize: 13 }}>Python 出版级科研图库（内置 Editorial 顶刊风格引擎）</strong>
          <div className="studio-muted" style={{ fontSize: 12 }}>
            支持 AI 直接编写 matplotlib 脚本绘制 300 DPI PNG / SVG 结果图，或对已有结果图一键统一配色与美化重绘，并自动回填到论文画布。
          </div>
        </div>
        <button className="tsl-btn primary" onClick={() => setOpen((v) => !v)}>
          {open ? "收起绘图面板" : "＋ AI 绘制 / 美化结果图"}
        </button>
      </div>

      {open && (
        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 8, paddingTop: 10, borderTop: "1px solid var(--border)" }}>
          <input className="tsl-input" placeholder="图 ID（如 fig1_main_comparison）" value={figId} onChange={(e) => setFigId(e.target.value)} />
          <select className="tsl-select" value={chartType} onChange={(e) => setChartType(e.target.value)}>
            {CHART_STYLES.map((c) => (
              <option key={c.id} value={c.id}>{c.label}</option>
            ))}
          </select>
          <input className="tsl-input" placeholder="图标题（如 Main Performance Comparison）" value={title} onChange={(e) => setTitle(e.target.value)} />
          <input className="tsl-input" placeholder="嵌入章节 ID（如 experiments / method）" value={sectionId} onChange={(e) => setSectionId(e.target.value)} />
          <input className="tsl-input" style={{ gridColumn: "1 / -1" }} placeholder="学术图注 Caption（留空则自动用标题）" value={caption} onChange={(e) => setCaption(e.target.value)} />
          <textarea
            className="tsl-input"
            style={{ gridColumn: "1 / -1", minHeight: 72 }}
            placeholder="描述要绘制的实验数据、对比方法、分组或美化重绘要求（AI 会自动读取本项目原始实验材料并使用 editorial_theme 配色）…"
            value={instruction}
            onChange={(e) => setInstruction(e.target.value)}
          />
          <div style={{ gridColumn: "1 / -1", display: "flex", justifyContent: "flex-end", gap: 6 }}>
            <button className="tsl-btn ghost" onClick={() => setOpen(false)}>取消</button>
            <button className="tsl-btn primary" disabled={busy} onClick={() => void runGenerate()}>
              {busy ? "Python 绘图中…" : "执行 AI 绘图并嵌入正文"}
            </button>
          </div>
        </div>
      )}

      {figures.length === 0 ? (
        <div className="studio-muted" style={{ fontSize: 12 }}>
          暂未生成 Python 科研图。可在对话中让 AI 调用 `generate_python_figure` 绘制，或点击右上角按钮直接生成。
        </div>
      ) : (
        <div className="tsl-v45-figgrid">
          {figures.map((f) => (
            <div key={f.id} className="tsl-v45-figcard">
              <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 6 }}>
                <strong style={{ fontSize: 12.5 }}>{f.title}</strong>
                <span className="tsl-chip mono">{f.chart_type || f.format}</span>
              </div>
              {f.image_path ? (
                <img src={resolveFigUrl(f.image_path)} alt={f.caption || f.title} />
              ) : (
                <div className="studio-muted" style={{ fontSize: 11.5 }}>矢量/代码图（{f.format}）</div>
              )}
              <div className="studio-muted" style={{ fontSize: 11.5, lineHeight: 1.5 }}>{f.caption}</div>
              <div style={{ display: "flex", gap: 6, marginTop: "auto", flexWrap: "wrap" }}>
                <button className="tsl-btn tsl-doc-tool" onClick={() => startRedraw(f)}>美化 / 重绘</button>
                {f.image_path && (
                  <a className="tsl-btn ghost tsl-doc-tool" href={resolveFigUrl(f.image_path)} target="_blank" rel="noreferrer">
                    高清原图 ↗
                  </a>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
