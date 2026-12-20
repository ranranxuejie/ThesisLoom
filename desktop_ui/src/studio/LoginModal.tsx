import { useState } from "react";
import { authLogin, authRegister } from "./api";

export function LoginModal({ onSuccess }: { onSuccess: (username: string) => void }) {
  const [mode, setMode] = useState<"login" | "register">("login");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");

  const submit = async () => {
    if (!username.trim() || !password) {
      setErr("请填写用户名与密码");
      return;
    }
    setErr("");
    setBusy(true);
    try {
      const res =
        mode === "login"
          ? await authLogin(username.trim(), password)
          : await authRegister(username.trim(), password);
      onSuccess(res.username);
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      className="tsl-modal-backdrop"
      style={{ zIndex: 200, background: "var(--overlay-scrim)", backdropFilter: "blur(6px)" }}
    >
      <div
        className="tsl-modal tsl-login-card"
        style={{
          width: 400,
          maxWidth: "92vw",
          padding: 24,
          display: "flex",
          flexDirection: "column",
          gap: 14,
          background: "var(--bg-elevated)",
          color: "var(--text-1)",
          border: "1px solid var(--border)",
          borderRadius: 14,
          boxShadow: "var(--shadow-md)",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <img className="tsl-brand-icon" src="/thesisloom.png" alt="ThesisLoom" />
          <strong style={{ fontSize: 16 }}>ThesisLoom</strong>
        </div>

        <div className="tsl-outline-tabs">
          <button
            type="button"
            className={`tsl-outline-tab ${mode === "login" ? "active" : ""}`}
            onClick={() => {
              setMode("login");
              setErr("");
            }}
          >
            登录
          </button>
          <button
            type="button"
            className={`tsl-outline-tab ${mode === "register" ? "active" : ""}`}
            onClick={() => {
              setMode("register");
              setErr("");
            }}
          >
            注册新账号
          </button>
        </div>

        <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
          <input
            className="tsl-input"
            placeholder="用户名（2-24 位字母/数字/下划线）"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && void submit()}
          />
          <input
            className="tsl-input"
            type="password"
            placeholder="密码（至少 4 位）"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && void submit()}
          />
        </div>

        {err && (
          <div style={{ color: "var(--danger-ink)", borderLeft: "2px solid var(--danger)", paddingLeft: 8, fontSize: 12.5 }}>
            {err}
          </div>
        )}

        <button className="tsl-btn primary" disabled={busy} onClick={() => void submit()} style={{ display: "inline-flex", alignItems: "center", justifyContent: "center", gap: 8 }}>
          {busy && <span className="tsl-spinner sm" />}
          {busy ? "处理中…" : mode === "login" ? "登录" : "注册并进入"}
        </button>
      </div>
    </div>
  );
}
