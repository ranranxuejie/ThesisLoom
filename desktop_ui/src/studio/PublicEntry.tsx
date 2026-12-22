import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import {
  ChartIcon,
  CheckIcon,
  ChevronDownIcon,
  CloseIcon,
  CodeIcon,
  FileCheckIcon,
  FileTextIcon,
  GithubIcon,
  GlobeIcon,
  HelpCircleIcon,
  LanguagesIcon,
  ShieldCheckIcon,
} from "./LoginIcons";
import { ThesisLoomLogo } from "./ThesisLoomLogo";
import { APP_REPO_URL } from "./version";
import "./public-entry.css";

export const PUBLIC_FAQ = [
  {
    q: "ThesisLoom 和直接用聊天机器人写论文有什么区别？",
    a: "ThesisLoom 不是一次性吐出全文。它把材料、引用、批注、审稿和导出放在同一个工作台里，写作过程可观察，修改可以逐条确认。",
  },
  {
    q: "支持哪些材料和导出格式？",
    a: "支持上传 PDF、Word、PPT、Excel、Markdown、LaTeX、BibTeX；支持导出 Markdown、BibTeX，以及标为 Beta 的 Word、LaTeX、HTML 预览与 Rebuttal；服务端 PDF 暂不可用。实际可选格式以导出界面为准。",
  },
  {
    q: "公网模式的 API Key 如何配置？",
    a: "公网模式采用 BYOK（自带模型密钥）。你在模型设置中配置自己的 API Key，密钥保存在浏览器本地，项目按账号隔离。",
  },
] as const;

function ArchitectureDiagram() {
  return (
    <div className="tsl-login-diagram" aria-label="多源证据流转示意">
      <svg
        className="tsl-login-diagram-lines"
        viewBox="0 0 100 100"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <path d="M 23 24 C 35 24 35 50 46 50" />
        <path d="M 23 50 C 35 50 35 50 46 50" />
        <path d="M 23 76 C 35 76 35 50 46 50" />
        <path d="M 54 50 C 65 50 65 24 77 24" />
        <path d="M 54 50 C 65 50 65 50 77 50" />
        <path d="M 54 50 C 65 50 65 76 77 76" />
        <circle cx="46" cy="50" r="1.1" />
        <circle cx="54" cy="50" r="1.1" />
      </svg>

      <div className="tsl-login-diagram-col tsl-login-inputs">
        <div className="tsl-login-code-card">
          <div className="tsl-login-code-head">
            <span className="tsl-login-code-dots" aria-hidden="true">
              <i />
              <i />
              <i />
            </span>
            <span>train.py</span>
            <CodeIcon size={13} />
          </div>
          <div className="tsl-login-code-body" aria-hidden="true">
            <div>
              <span className="tsl-login-code-keyword">for</span> epoch{" "}
              <span className="tsl-login-code-keyword">in</span> range(epochs):
            </div>
            <div className="tsl-login-code-indent">
              loss = criterion(model(x), y)
            </div>
            <div className="tsl-login-code-indent">loss.backward()</div>
          </div>
        </div>

        <div className="tsl-login-chart-card">
          <div className="tsl-login-chart-head">
            <span>
              <ChartIcon size={13} /> experiment
            </span>
            <span className="tsl-login-chart-delta">+4.2%</span>
          </div>
          <svg className="tsl-login-chart" viewBox="0 0 128 38" preserveAspectRatio="none" aria-hidden="true">
            <path d="M2 31 H126 M2 20 H126 M2 9 H126" className="tsl-login-chart-grid" />
            <path d="M4 31 C 18 30, 22 24, 34 26 S 51 19, 62 20 S 80 13, 92 14 S 110 7, 124 8" />
          </svg>
        </div>

        <div className="tsl-login-sources-card">
          <span className="tsl-login-source-chip">
            <FileTextIcon size={13} /> PDF
          </span>
          <span className="tsl-login-source-chip">
            <FileTextIcon size={13} /> BibTeX
          </span>
        </div>
      </div>

      <div className="tsl-login-diagram-col tsl-login-engine">
        <div className="tsl-login-step-pill">01 证据起草</div>
        <div className="tsl-login-engine-node">
          <span className="tsl-login-engine-halo" aria-hidden="true" />
          <ThesisLoomLogo variant="transparent" size={54} />
        </div>
        <div className="tsl-login-engine-name">ThesisLoom</div>
        <div className="tsl-login-engine-caption">Evidence → Draft</div>
      </div>

      <div className="tsl-login-diagram-col tsl-login-output">
        <div className="tsl-login-paper">
          <div className="tsl-login-paper-top">
            <span className="tsl-login-step-pill">03 期刊交付</span>
            <span className="tsl-login-check">
              <CheckIcon size={12} /> Editorial Check
            </span>
          </div>
          <div className="tsl-login-paper-title">
            Spectral–Wavelet Mixture-of-Experts for Long-Horizon PDE Rollouts
          </div>
          <div className="tsl-login-paper-authors">Xiuran et al. · ThesisLoom</div>
          <p className="tsl-login-paper-text">
            Long-horizon stability follows from spectral viscosity and invariant routing{" "}
            <span className="tsl-login-citation">Citation</span>.
          </p>
          <div className="tsl-login-paper-foot">
            <span>
              <CodeIcon size={12} /> LaTeX
            </span>
            <span>
              <FileTextIcon size={12} /> Word (W)
            </span>
          </div>
        </div>
      </div>
    </div>
  );
}

function HelpCenter({ onClose }: { onClose: () => void }) {
  return (
    <div
      className="tsl-login-help-backdrop"
      role="presentation"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <section
        className="tsl-login-help"
        role="dialog"
        aria-modal="true"
        aria-labelledby="tsl-login-help-title"
      >
        <div className="tsl-login-help-head">
          <div>
            <span className="tsl-login-help-kicker">HELP CENTER</span>
            <h2 id="tsl-login-help-title">帮助中心</h2>
          </div>
          <button type="button" className="tsl-login-help-close" aria-label="关闭帮助中心" onClick={onClose}>
            <CloseIcon size={18} />
          </button>
        </div>
        <div className="tsl-login-help-list">
          {PUBLIC_FAQ.map((item) => (
            <article key={item.q}>
              <h3>{item.q}</h3>
              <p>{item.a}</p>
            </article>
          ))}
        </div>
        <div className="tsl-login-help-foot">
          <a href={APP_REPO_URL} target="_blank" rel="noreferrer noopener">
            查看 GitHub 文档 ↗
          </a>
        </div>
      </section>
    </div>
  );
}

export function PublicEntry({ children }: { children: ReactNode }) {
  const [helpOpen, setHelpOpen] = useState(false);

  useEffect(() => {
    if (!helpOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setHelpOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [helpOpen]);

  return (
    <div className="tsl-login">
      <div className="tsl-login-bg" aria-hidden="true" />

      <header className="tsl-login-nav">
        <div className="tsl-login-brand">
          <ThesisLoomLogo variant="transparent" size={38} />
          <span>ThesisLoom</span>
        </div>
        <nav className="tsl-login-nav-links" aria-label="辅助导航">
          <details className="tsl-login-lang">
            <summary className="tsl-login-nav-link" title="当前语言：简体中文" aria-label="语言：简体中文">
              <GlobeIcon size={15} />
              <span>简体中文</span>
              <ChevronDownIcon size={13} className="tsl-login-lang-chevron" />
            </summary>
            <div className="tsl-login-lang-menu" role="menu">
              <button
                type="button"
                role="menuitemradio"
                aria-checked="true"
                className="tsl-login-lang-item active"
                onClick={(e) => {
                  const details = e.currentTarget.closest("details");
                  if (details) details.open = false;
                }}
              >
                <span>简体中文</span>
                <CheckIcon size={13} />
              </button>
              <button
                type="button"
                role="menuitemradio"
                aria-checked="false"
                disabled
                className="tsl-login-lang-item"
              >
                <span>English</span>
                <span>即将开放</span>
              </button>
            </div>
          </details>
          <button type="button" className="tsl-login-nav-link" aria-label="帮助中心" onClick={() => setHelpOpen(true)}>
            <HelpCircleIcon size={15} />
            <span>帮助中心</span>
          </button>
          <a
            className="tsl-login-nav-link"
            href={APP_REPO_URL}
            target="_blank"
            rel="noreferrer noopener"
            aria-label="GitHub"
          >
            <GithubIcon size={15} />
            <span>GitHub</span>
          </a>
        </nav>
      </header>

      <main className="tsl-login-main">
        <section className="tsl-login-left">
          <div className="tsl-login-eyebrow">
            <span className="tsl-login-eyebrow-dash" aria-hidden="true" />
            AI PAPER WORKBENCH / 科研论文工作台
          </div>
          <h1 className="tsl-login-title">
            <span className="tsl-login-title-line">把实验证据，</span>
            <span className="tsl-login-title-line">写成可投稿的论文。</span>
          </h1>
          <p className="tsl-login-lede">
            ThesisLoom 把代码、数据与文献编织成一条可验证的写作流程：从证据起草、双语修订，到审稿核查与期刊交付。
          </p>
          <ul className="tsl-login-tags" aria-label="核心能力">
            <li>
              <ShieldCheckIcon size={15} /> 证据溯源
            </li>
            <li>
              <LanguagesIcon size={15} /> 中英对照
            </li>
            <li>
              <FileCheckIcon size={15} /> 审稿与导出
            </li>
          </ul>

          <ArchitectureDiagram />

          <div className="tsl-login-features">
            <article className="tsl-login-feature tsl-login-feature-a">
              <span className="tsl-login-feature-badge">A</span>
              <h3>从证据起草</h3>
              <p>导入代码、数据与文献，生成可溯源的结构化初稿。</p>
            </article>
            <article className="tsl-login-feature tsl-login-feature-b">
              <span className="tsl-login-feature-badge">B</span>
              <h3>边读边改</h3>
              <p>中英对照、划词批注与逐条 Diff，让每一处修改都可审阅。</p>
            </article>
            <article className="tsl-login-feature tsl-login-feature-c">
              <span className="tsl-login-feature-badge">C</span>
              <h3>按期刊交付</h3>
              <p>期刊模板、引用核验与 Word / LaTeX / PDF 导出。</p>
            </article>
          </div>
        </section>

        <aside className="tsl-login-right" aria-label="登录或注册 ThesisLoom">
          {children}
          <div className="tsl-login-foot-links">
            <a href={`${APP_REPO_URL}/blob/master/README.md`} target="_blank" rel="noreferrer noopener">
              隐私政策
            </a>
            <span aria-hidden="true">·</span>
            <a href={`${APP_REPO_URL}/blob/master/README.md`} target="_blank" rel="noreferrer noopener">
              服务条款
            </a>
            <span aria-hidden="true">·</span>
            <a href={`${APP_REPO_URL}/tree/master/docs`} target="_blank" rel="noreferrer noopener">
              文档指南
            </a>
            <span aria-hidden="true">·</span>
            <a href={`${APP_REPO_URL}/issues`} target="_blank" rel="noreferrer noopener">
              学术支持声明
            </a>
          </div>
        </aside>
      </main>

      {helpOpen && <HelpCenter onClose={() => setHelpOpen(false)} />}
    </div>
  );
}
