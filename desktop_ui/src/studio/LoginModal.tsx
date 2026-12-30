import { useEffect, useState } from "react";
import { authLogin, authRegister } from "./api";
import {
  ArrowRightIcon,
  EyeIcon,
  EyeOffIcon,
  InfoIcon,
  LockIcon,
  UserIcon,
} from "./LoginIcons";
import { PublicEntry } from "./PublicEntry";

const REMEMBER_KEY = "thesisloom:remember-username";

export function LoginModal({ onSuccess }: { onSuccess: (username: string, isAdmin?: boolean) => void }) {
  const [mode, setMode] = useState<"login" | "register">("login");
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [remember, setRemember] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState("");
  const isLogin = mode === "login";

  useEffect(() => {
    try {
      const saved = localStorage.getItem(REMEMBER_KEY);
      if (saved) {
        setUsername(saved);
        setRemember(true);
      }
    } catch {
      /* ignore */
    }
  }, []);

  const switchMode = (next: "login" | "register") => {
    if (busy || next === mode) return;
    setMode(next);
    setPassword("");
    setShowPassword(false);
    setErr("");
  };

  const submit = async () => {
    if (!username.trim() || !password) {
      setErr("请填写用户名与密码");
      return;
    }
    setErr("");
    setBusy(true);
    try {
      const res =
        isLogin
          ? await authLogin(username.trim(), password)
          : await authRegister(username.trim(), password);
      if (isLogin) {
        try {
          if (remember) localStorage.setItem(REMEMBER_KEY, username.trim());
          else localStorage.removeItem(REMEMBER_KEY);
        } catch {
          /* ignore */
        }
      }
      onSuccess(res.username, Boolean(res.is_admin));
    } catch (e) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <PublicEntry>
      <div className="tsl-login-card">
      <div className="tsl-login-card-title">
        <h2>{isLogin ? "登录工作台" : "创建账号"}</h2>
      </div>

      <div className="tsl-login-segmented" role="tablist" aria-label="登录或注册">
        <button
          type="button"
          role="tab"
          aria-selected={isLogin}
          className={`tsl-login-segment ${isLogin ? "active" : ""}`}
          onClick={() => switchMode("login")}
        >
          登录
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={!isLogin}
          className={`tsl-login-segment ${!isLogin ? "active" : ""}`}
          onClick={() => switchMode("register")}
        >
          注册新账号
        </button>
      </div>

      <form
        className="tsl-login-form"
        onSubmit={(e) => {
          e.preventDefault();
          void submit();
        }}
      >
        <label className="tsl-login-field">
          <span className="tsl-login-label">用户名</span>
          <div className="tsl-login-input-wrap">
            <UserIcon size={17} className="tsl-login-input-icon" />
            <input
              className="tsl-login-input"
              placeholder="用户名（2-24 位字母/数字/下划线）"
              aria-label="用户名"
              autoComplete="username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
            />
          </div>
        </label>

        <div className="tsl-login-field">
          <div className="tsl-login-label-row">
            <span className="tsl-login-label">密码</span>
          </div>
          <div className="tsl-login-input-wrap">
            <LockIcon size={17} className="tsl-login-input-icon" />
            <input
              className="tsl-login-input tsl-login-input-password"
              type={showPassword ? "text" : "password"}
              placeholder={isLogin ? "请输入密码" : "密码（至少 4 位）"}
              aria-label="密码"
              autoComplete={isLogin ? "current-password" : "new-password"}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            <button
              type="button"
              className="tsl-login-password-toggle"
              aria-label={showPassword ? "隐藏密码" : "显示密码"}
              title={showPassword ? "隐藏密码" : "显示密码"}
              onClick={() => setShowPassword((v) => !v)}
            >
              {showPassword ? <EyeOffIcon size={17} /> : <EyeIcon size={17} />}
            </button>
          </div>
        </div>

        {isLogin && (
          <label className="tsl-login-remember">
            <input
              type="checkbox"
              checked={remember}
              onChange={(e) => setRemember(e.target.checked)}
            />
            <span>记住登录状态</span>
          </label>
        )}

        {err && (
          <div className="tsl-login-error" role="alert">
            <InfoIcon size={14} />
            <span>{err}</span>
          </div>
        )}

        <button type="submit" className="tsl-login-submit" disabled={busy}>
          {busy && <span className="tsl-login-spinner" />}
          <span>{busy ? "处理中…" : isLogin ? "进入工作台" : "注册并进入"}</span>
          {!busy && <ArrowRightIcon size={16} />}
        </button>
      </form>

      <div className="tsl-login-byok">
        <InfoIcon size={15} className="tsl-login-byok-icon" />
        <p>
          <strong>BYOK 本地密钥</strong>：模型 API Key 仅存浏览器本地；新账号附带一份可复制的示例论文。
        </p>
      </div>
      </div>
    </PublicEntry>
  );
}
