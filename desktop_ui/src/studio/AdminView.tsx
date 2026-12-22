import { useCallback, useEffect, useMemo, useState } from "react";
import { fetchAdminOverview, type AdminOverview, type AdminProjectRow, type AdminUserRow } from "./api";
import type { StudioModel } from "./contract";

function fmtTime(iso?: string): string {
  if (!iso) return "—";
  const t = Date.parse(iso);
  if (!Number.isFinite(t)) return iso;
  return new Date(t).toLocaleString("zh-CN", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  });
}

function fmtWords(n: number): string {
  if (!n) return "0";
  if (n >= 10000) return `${(n / 10000).toFixed(1)} 万`;
  return n.toLocaleString("en-US");
}

function projectRow(p: AdminProjectRow): string {
  return [p.name, p.title || "", p.owner || ""].join(" ").toLowerCase();
}

export function AdminView({ model }: { model: StudioModel }) {
  const [data, setData] = useState<AdminOverview | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [query, setQuery] = useState("");
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});

  const load = useCallback(async () => {
    if (!model.isAdmin) return;
    setLoading(true);
    setError("");
    try {
      const res = await fetchAdminOverview();
      if (!res.ok) {
        setError("读取管理数据失败");
        return;
      }
      setData(res);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, [model.isAdmin]);

  useEffect(() => {
    void load();
  }, [load]);

  const users = useMemo(() => {
    const q = query.trim().toLowerCase();
    const rows = data?.users || [];
    if (!q) return rows;
    return rows.filter(
      (u) =>
        u.username.toLowerCase().includes(q) ||
        u.projects.some((p) => projectRow(p).includes(q)),
    );
  }, [data, query]);

  if (!model.isAdmin) {
    return (
      <div className="studio-scroll" style={{ padding: 28 }}>
        <div className="studio-card">
          <strong style={{ fontSize: 15 }}>无权限</strong>
          <div className="studio-muted" style={{ marginTop: 6 }}>
            管理后台仅对管理员账号开放。请使用管理员账号登录后查看。
          </div>
          <button className="tsl-btn" style={{ marginTop: 12 }} onClick={() => model.actions.setView("chat")}>
            返回工作台
          </button>
        </div>
      </div>
    );
  }

  const totalProjects = data?.totals?.projects ?? 0;

  return (
    <div className="tsl-page tsl-admin-page" style={{ padding: "18px 22px 40px", overflowY: "auto" }}>
      <header className="tsl-page-head">
        <div>
          <h1 className="tsl-page-title">管理后台</h1>
          <p className="tsl-page-sub">
            查看全部注册用户及其项目。此页面为只读，不会修改任何用户数据或读取密钥。
          </p>
        </div>
        <div className="tsl-page-actions">
          <button className="tsl-btn" onClick={() => void load()} disabled={loading}>
            {loading ? "刷新中…" : "刷新"}
          </button>
          <button className="tsl-btn ghost" onClick={() => model.actions.setView("chat")}>
            返回工作台
          </button>
        </div>
      </header>

      <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(180px, 1fr))", gap: 12, marginBottom: 14 }}>
        <div className="studio-card" style={{ gap: 4 }}>
          <span className="studio-muted" style={{ fontSize: 12 }}>注册用户</span>
          <strong style={{ fontSize: 26, fontWeight: 600 }}>{data?.totals?.users ?? "—"}</strong>
        </div>
        <div className="studio-card" style={{ gap: 4 }}>
          <span className="studio-muted" style={{ fontSize: 12 }}>项目总数</span>
          <strong style={{ fontSize: 26, fontWeight: 600 }}>{totalProjects}</strong>
        </div>
        <div className="studio-card" style={{ gap: 4 }}>
          <span className="studio-muted" style={{ fontSize: 12 }}>当前管理员</span>
          <strong style={{ fontSize: 16, fontWeight: 600, marginTop: 8 }}>{data?.viewer || model.authUser || "—"}</strong>
        </div>
        <div className="studio-card" style={{ gap: 4 }}>
          <span className="studio-muted" style={{ fontSize: 12 }}>数据时间</span>
          <strong style={{ fontSize: 13, fontWeight: 500, marginTop: 8 }}>{fmtTime(data?.generated_at)}</strong>
        </div>
      </div>

      <div style={{ display: "flex", gap: 8, alignItems: "center", marginBottom: 14, flexWrap: "wrap" }}>
        <input
          className="tsl-input"
          style={{ flex: 1, minWidth: 240, maxWidth: 480 }}
          placeholder="搜索用户名、项目名或论文标题…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
        />
        <span className="studio-muted" style={{ fontSize: 12 }}>
          {users.length} / {data?.users?.length || 0} 位用户
        </span>
      </div>

      {error && (
        <div className="tsl-chip err" style={{ marginBottom: 12 }}>
          {error}
        </div>
      )}

      {!data && !error && (
        <div className="studio-muted" style={{ padding: 20 }}>
          正在读取用户与项目…
        </div>
      )}

      {users.map((u: AdminUserRow) => {
        const open = expanded[u.username] ?? u.projects.length <= 6;
        const projects = u.projects || [];
        const visible = open ? projects : projects.slice(0, 3);
        return (
          <section key={u.username || "__unowned"} className="studio-card" style={{ marginBottom: 10, gap: 8 }}>
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 10, flexWrap: "wrap" }}>
              <div style={{ display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap" }}>
                <span
                  style={{
                    width: 26, height: 26, borderRadius: 999, display: "inline-flex",
                    alignItems: "center", justifyContent: "center", fontSize: 11.5, fontWeight: 700,
                    background: "var(--bg-elevated)", border: "1px solid var(--border)",
                  }}
                >
                  {(u.username || "?").slice(0, 1).toUpperCase()}
                </span>
                <strong style={{ fontSize: 14 }}>{u.username || "未归属项目"}</strong>
                {u.is_admin && <span className="tsl-chip mono">管理员</span>}
                <span className="studio-muted" style={{ fontSize: 12 }}>注册于 {fmtTime(u.created_at)}</span>
              </div>
              <span className="tsl-chip mono">{projects.length} 个项目</span>
            </div>

            {projects.length === 0 ? (
              <div className="studio-muted" style={{ fontSize: 12.5 }}>暂无项目</div>
            ) : (
              <div style={{ display: "flex", flexDirection: "column", gap: 4 }}>
                {visible.map((p) => (
                  <div
                    key={`${u.username}-${p.name}`}
                    style={{
                      display: "flex", alignItems: "center", gap: 8, flexWrap: "wrap",
                      padding: "6px 8px", borderRadius: 8, border: "1px solid var(--border)",
                      background: "var(--bg-elevated)", fontSize: 12.5,
                    }}
                  >
                    <span className="tsl-mono" style={{ fontWeight: 600 }}>{p.name}</span>
                    {p.origin === "demo" && <span className="tsl-chip">示例</span>}
                    {p.readonly && <span className="tsl-chip warn">只读</span>}
                    {p.running && <span className="tsl-chip run">运行中</span>}
                    <span style={{ flex: 1, minWidth: 120, color: "var(--text-2)", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                      {p.title || "未命名论文"}
                    </span>
                    <span className="studio-muted">{fmtWords(p.word_count || 0)} 字 · {p.section_count} 节</span>
                    <span className="studio-muted">{fmtTime(p.updated_at)}</span>
                  </div>
                ))}
                {projects.length > 3 && (
                  <button
                    className="tsl-btn ghost"
                    style={{ alignSelf: "flex-start", padding: "2px 8px", fontSize: 12 }}
                    onClick={() => setExpanded((prev) => ({ ...prev, [u.username]: !open }))}
                  >
                    {open ? "收起" : `展开其余 ${projects.length - 3} 个项目`}
                  </button>
                )}
              </div>
            )}
          </section>
        );
      })}

      {data && users.length === 0 && (
        <div className="studio-muted" style={{ padding: 16 }}>没有匹配的用户或项目。</div>
      )}
    </div>
  );
}
