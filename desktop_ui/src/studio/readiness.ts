import type { Blackboard, RuntimeModelSettings, StudioView, StudioWorkspacePayload } from "./types";

export type ExportLevel = "stable" | "beta" | "unavailable";

export interface ExportFormatCapability {
  id: string;
  label: string;
  level: ExportLevel;
  available: boolean;
  note?: string;
}

export interface ExportReadiness {
  ready: boolean;
  blockers: string[];
  formats: ExportFormatCapability[];
}

export interface Readiness {
  model: {
    ready: boolean;
    hasKey: boolean;
    baseUrl: string;
    reason: string;
    actionView: StudioView;
  };
  send: {
    ready: boolean;
    reason: string;
    actionView?: StudioView;
  };
  export: ExportReadiness;
  project: {
    origin: string;
    readonly: boolean;
  };
}

/**
 * 导出格式的能力清单是 UI 的唯一事实源。
 * stable = 可视为直接交付；beta = 可尝试但明确提示局限；unavailable = 不提供入口。
 */
export const EXPORT_FORMAT_CAPABILITIES: ExportFormatCapability[] = [
  { id: "md", label: "Markdown (.md)", level: "stable", available: true },
  {
    id: "bib",
    label: "BibTeX (.bib)",
    level: "beta",
    available: true,
    note: "部分文献字段可能不完整，建议导出后核对。",
  },
  {
    id: "ieee_html",
    label: "IEEE HTML 预览",
    level: "beta",
    available: true,
    note: "预览中的图片与公式可能不完整；可用浏览器打印为 PDF。",
  },
  {
    id: "docx",
    label: "Word (.docx)",
    level: "beta",
    available: true,
    note: "Beta：当前会丢失图表、公式与引用渲染，不适合直接提交。",
  },
  {
    id: "tex",
    label: "LaTeX (.tex)",
    level: "beta",
    available: true,
    note: "Beta：正文仍是 Markdown，需在编译前手动整理。",
  },
  {
    id: "pdf",
    label: "PDF",
    level: "unavailable",
    available: false,
    note: "服务端 PDF 渲染暂不可用；请使用 HTML 预览 + 浏览器打印。",
  },
  {
    id: "rebuttal",
    label: "Rebuttal",
    level: "beta",
    available: true,
    note: "仅在已有审稿轮次时可用。",
  },
];

export function buildExportReadiness(bb?: Blackboard, pdfAvailable = false): ExportReadiness {
  const sections = bb?.sections || [];
  const hasBody = sections.some(
    (s) => (s.word_count || 0) > 0 || Boolean((s.content || "").trim()),
  );
  const hasCards = (bb?.paper_cards || []).length > 0;
  const hasReview = (bb?.review_rounds || []).length > 0;
  const blockers: string[] = [];
  if (!bb?.title?.trim()) blockers.push("未填写论文标题");
  const abstract = sections.find((s) => s.id === "abstract" || /摘要|abstract/i.test(s.title || ""));
  if (!abstract || !(abstract.word_count || 0)) blockers.push("尚未撰写摘要");
  if (!(bb?.metadata?.keywords || []).some((k) => k?.trim())) blockers.push("未填写关键词");
  if (!(bb?.metadata?.authors || []).some((a) => a.name?.trim())) blockers.push("未填写作者与机构");

  const formats = EXPORT_FORMAT_CAPABILITIES.map((format) => {
    let available = format.available;
    if (format.id === "md" || format.id === "ieee_html" || format.id === "docx" || format.id === "tex") {
      available = hasBody;
    } else if (format.id === "bib") {
      available = hasCards;
    } else if (format.id === "rebuttal") {
      available = hasReview;
    } else if (format.id === "pdf") {
      if (pdfAvailable) {
        return {
          ...format,
          label: "PDF (.pdf)",
          level: "stable" as ExportLevel,
          available: hasBody,
          note: "按当前期刊模板、作者元数据、公式与高清图表直接渲染 PDF。",
        };
      }
      available = false;
    }
    return { ...format, available };
  });

  return { ready: hasBody, blockers, formats };
}

export function computeReadiness(
  ws: StudioWorkspacePayload | null,
  runtime: RuntimeModelSettings,
): Readiness {
  const inputs = (ws?.inputs_config || {}) as Record<string, unknown>;
  const baseUrl = String(runtime.base_url || inputs.base_url || "").trim();
  const key = String(runtime.model_api_key || inputs.model_api_key || "").trim();
  const modelName = String(runtime.model || "").trim();
  const hasKey = Boolean(key);
  const modelReady = Boolean(baseUrl && hasKey && modelName);
  const modelReason = !baseUrl
    ? "尚未填写模型 Base URL"
    : !hasKey
      ? "尚未配置 API Key"
      : !modelName
        ? "尚未选择模型"
        : "";

  const origin = ws?.project_origin || "";
  const readonly = Boolean(ws?.readonly);
  let sendReason = "";
  let actionView: StudioView | undefined;
  if (!ws?.project) {
    sendReason = "请先选择项目";
  } else if (readonly) {
    sendReason = "示例项目为只读，请先复制为我的项目";
  } else if (!modelReady) {
    sendReason = `${modelReason}，请先到设置完成配置`;
    actionView = "settings";
  }

  return {
    model: {
      ready: modelReady,
      hasKey,
      baseUrl,
      reason: modelReason,
      actionView: "settings",
    },
    send: { ready: !sendReason, reason: sendReason, actionView },
    export: buildExportReadiness(ws?.blackboard, Boolean(ws?.pdf_available)),
    project: { origin, readonly },
  };
}
