import { useCallback, useEffect, useState } from "react";
import {
  deleteGlobalLibraryPaper,
  fetchGlobalLibrary,
  importFromGlobalLibrary,
  syncProjectToGlobalLibrary,
} from "./api";
import type { LibraryPaper } from "./types";

export function GlobalLibraryPanel({
  project,
  projectCardCount,
  onImported,
  onToast,
}: {
  project: string;
  projectCardCount: number;
  onImported?: () => void;
  onToast?: (msg: string) => void;
}) {
  const [papers, setPapers] = useState<LibraryPaper[]>([]);
  const [query, setQuery] = useState("");
  const [busy, setBusy] = useState("");

  const load = useCallback(async (q = "") => {
    setBusy("load");
    try {
      const res = await fetchGlobalLibrary(q);
      setPapers(res.papers || []);
    } catch (e) {
      onToast?.(String(e));
    } finally {
      setBusy("");
    }
  }, [onToast]);

  useEffect(() => {
    void load("");
  }, [load]);

  const handleSync = async () => {
    setBusy("sync");
    try {
      const res = await syncProjectToGlobalLibrary(project);
      onToast?.(`已沉淀到跨项目全局库：新增 ${res.added} 篇（全局共 ${res.total} 篇）`);
      await load(query);
    } catch (e) {
      onToast?.(String(e));
    } finally {
      setBusy("");
    }
  };

  const handleImportOne = async (citeKey: string) => {
    setBusy(citeKey);
    try {
      const res = await importFromGlobalLibrary(project, [citeKey]);
      onImported?.();
      onToast?.(res.imported > 0 ? `已导入 [${citeKey}] 到当前项目` : `[${citeKey}] 已在当前项目文献库中`);
    } catch (e) {
      onToast?.(String(e));
    } finally {
      setBusy("");
    }
  };

  const handleDelete = async (citeKey: string) => {
    if (!window.confirm(`确定从跨项目全局库删除 [${citeKey}]？`)) return;
    await deleteGlobalLibraryPaper(citeKey);
    await load(query);
    onToast?.(`已移除 [${citeKey}]`);
  };

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
      <div className="studio-card" style={{ gap: 8 }}>
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <div>
            <strong style={{ fontSize: 13 }}>跨项目全局参考文献库（共 {papers.length} 篇可复用）</strong>
            <div className="studio-muted" style={{ fontSize: 12 }}>
              一次核验、长期复用。写下一篇论文时无需重新检索老文献，直接一键导入当前项目。
            </div>
          </div>
          <div style={{ display: "flex", gap: 6, flexWrap: "wrap" }}>
            <button className="tsl-btn primary" disabled={busy !== "" || projectCardCount === 0} onClick={() => void handleSync()}>
              {busy === "sync" ? "沉淀中…" : `沉淀本项目 ${projectCardCount} 篇文献`}
            </button>
          </div>
        </div>
        <div style={{ display: "flex", gap: 6 }}>
          <input
            className="tsl-input"
            placeholder="按标题、作者、期刊或 cite_key 检索全局文献库…"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && void load(query)}
          />
          <button className="tsl-btn" onClick={() => void load(query)}>检索</button>
        </div>
      </div>

      {papers.length === 0 ? (
        <div className="studio-muted">全局文献库暂无条目。点击上方「沉淀本项目文献」即可把当前项目已绑定文献长期保存。</div>
      ) : (
        papers.map((p) => (
          <div key={p.cite_key} className="studio-card">
            <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start", gap: 8 }}>
              <strong style={{ fontSize: 13 }}>{p.title}</strong>
              <div style={{ display: "flex", gap: 6, flexShrink: 0 }}>
                <button className="tsl-btn primary tsl-doc-tool" disabled={busy === p.cite_key} onClick={() => void handleImportOne(p.cite_key)}>
                  导入本项目
                </button>
                <button className="tsl-btn ghost tsl-doc-tool" onClick={() => void handleDelete(p.cite_key)}>
                  删除
                </button>
              </div>
            </div>
            <div className="studio-muted" style={{ fontSize: 12 }}>
              [{p.cite_key}] · {p.authors || "Unknown"} ({p.year || "—"}) · {p.venue || "Preprint"}
              {p.source_projects && p.source_projects.length > 0 && ` · 来源项目：${p.source_projects.join(", ")}`}
            </div>
            {p.key_findings && <div style={{ fontSize: 12, lineHeight: 1.5 }}>{p.key_findings}</div>}
          </div>
        ))
      )}
    </div>
  );
}
