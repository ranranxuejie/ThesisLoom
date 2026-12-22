import { useEffect, useState } from "react";
import { authLogin, authRegister } from "./api";
import {
  ArrowRightIcon,
  BuildingIcon,
  EyeIcon,
  EyeOffIcon,
  GithubIcon,
  InfoIcon,
  LockIcon,
  UserIcon,
} from "./LoginIcons";
import { ThesisLoomLogo } from "./ThesisLoomLogo";
import { PublicEntry } from "./PublicEntry";
import { APP_REPO_URL } from "./version";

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
      <div className="tsl-login-card-head">
        <div className="tsl-login-card-brand">
          <ThesisLoomLogo variant="solid" size={38} />
          <span>ThesisLoom</span>
        </div>
        <span className="tsl-login-card-kicker">WEB WORKBENCH</span>
      </div>

      <div className="tsl-login-card-title">
        <h2>{isLogin ? "登录工作台" : "创建工作台账号"}</h2>
        <p>{isLogin ? "欢迎回来，开启您的学术写作之旅" : "创建您的科研工作台账号，从证据开始协作。"}</p>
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
            {isLogin && (
              <button
                type="button"
                className="tsl-login-forgot"
                onClick={() => setErr("密码重置请联系管理员，或使用机构账号登录。")}
              >
                忘记密码?
              </button>
            )}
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
          <span>{busy ? "处理中…" : isLogin ? "登录并进入工作台" : "注册并进入工作台"}</span>
          {!busy && <ArrowRightIcon size={17} />}
        </button>
      </form>

      <div className="tsl-login-divider">
        <span>或通过学术机构账号登录</span>
      </div>

      <div className="tsl-login-sso">
        <button
          type="button"
          className="tsl-login-sso-btn"
          title="机构 SSO 即将开放"
          onClick={() => setErr("机构 SSO 即将开放，请先使用用户名密码登录。")}
        >
          <BuildingIcon size={18} />
          <span>机构 SSO</span>
        </button>
        <a
          className="tsl-login-sso-btn"
          href={APP_REPO_URL}
          target="_blank"
          rel="noreferrer noopener"
          title="打开 ThesisLoom GitHub 仓库"
        >
          <GithubIcon size={18} />
          <span>GitHub</span>
        </a>
      </div>

      <div className="tsl-login-byok">
        <InfoIcon size={16} className="tsl-login-byok-icon" />
        <p>
          <strong>BYOK 隐私模式</strong>：在浏览器本地配置自己的模型 API Key。新账号会自动获得一份只读示例项目，可复制为我的项目后编辑。
        </p>
      </div>
      </div>
    </PublicEntry>
  );
}
