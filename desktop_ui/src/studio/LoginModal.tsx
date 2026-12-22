import { useState } from "react";
import { authLogin, authRegister } from "./api";
import { PublicEntry } from "./PublicEntry";

export function LoginModal({ onSuccess }: { onSuccess: (username: string, isAdmin?: boolean) => void }) {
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
      onSuccess(res.username, Boolean(res.is_admin));
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <PublicEntry>
      <div className="tsl-public-auth-head">
        <div className="tsl-public-brand">
          <img className="tsl-brand-icon" src="/thesisloom.png" alt="ThesisLoom" />
          <strong>ThesisLoom</strong>
        </div>
        <span className="tsl-public-auth-kicker">WEB WORKBENCH</span>
      </div>

      <h2>{mode === "login" ? "登录工作台" : "创建工作台账号"}</h2>

      <div className="tsl-outline-tabs" role="tablist" aria-label="登录或注册">
        <button
          type="button"
          role="tab"
          aria-selected={mode === "login"}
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
          role="tab"
          aria-selected={mode === "register"}
          className={`tsl-outline-tab ${mode === "register" ? "active" : ""}`}
          onClick={() => {
            setMode("register");
            setErr("");
          }}
        >
          注册新账号
        </button>
      </div>

      <form
        className="tsl-public-form"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <label className="tsl-public-field">
          <span>用户名</span>
          <input
            className="tsl-input"
            placeholder="用户名（2-24 位字母/数字/下划线）"
            aria-label="用户名"
            autoComplete="username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
        </label>
        <label className="tsl-public-field">
          <span>密码</span>
          <input
            className="tsl-input"
            type="password"
            placeholder="密码（至少 4 位）"
            aria-label="密码"
            autoComplete={mode === "login" ? "current-password" : "new-password"}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
        </label>

        {err && (
          <div className="tsl-public-error" role="alert">
            {err}
          </div>
        )}

        <button type="submit" className="tsl-btn primary tsl-public-submit" disabled={busy}>
          {busy && <span className="tsl-spinner sm" />}
          {busy ? "处理中…" : mode === "login" ? "登录并进入工作台" : "注册并进入工作台"}
        </button>
      </form>

      <p className="tsl-public-auth-foot">
        公网模式采用 BYOK：在浏览器本地配置自己的模型 API Key。新账号会自动获得一份只读示例项目，可复制为我的项目后编辑。
      </p>
    </PublicEntry>
  );
}
