import { useEffect, useState } from "react";
import type { ReactNode } from "react";
import {
  ChartIcon,
  CheckIcon,
  CloseIcon,
  CodeIcon,
  FileTextIcon,
  GithubIcon,
  HelpCircleIcon,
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
              <ChartIcon size={13} /> metrics.csv
            </span>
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
          <ThesisLoomLogo variant="transparent" size={48} />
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
      <header className="tsl-login-nav">
        <div className="tsl-login-brand">
          <ThesisLoomLogo variant="transparent" size={34} />
          <span>ThesisLoom</span>
        </div>
        <nav className="tsl-login-nav-links" aria-label="辅助导航">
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
          <div className="tsl-login-eyebrow">科研论文协作工作台</div>
          <h1 className="tsl-login-title">
            <span className="tsl-login-title-line">把实验证据，</span>
            <span className="tsl-login-title-line">写成可投稿的论文。</span>
          </h1>
          <p className="tsl-login-lede">
            把代码、实验数据与参考文献纳入同一工作流：从证据起草、双语划词修订，到审稿核查与期刊交付。
          </p>

          <ArchitectureDiagram />

          <div className="tsl-login-features">
            <article className="tsl-login-feature">
              <h3>从证据起草</h3>
              <p>导入代码、数据与文献，生成可溯源的结构化初稿。</p>
            </article>
            <article className="tsl-login-feature">
              <h3>边读边改</h3>
              <p>中英对照、划词批注与逐条 Diff，每处改动皆可审阅。</p>
            </article>
            <article className="tsl-login-feature">
              <h3>按期刊交付</h3>
              <p>期刊模板、引用核验与 Markdown / Word / LaTeX 导出。</p>
            </article>
          </div>
        </section>

        <aside className="tsl-login-right" aria-label="登录或注册 ThesisLoom">
          {children}
          <div className="tsl-login-foot-links">
            <a href={`${APP_REPO_URL}/tree/master/docs`} target="_blank" rel="noreferrer noopener">
              使用文档
            </a>
            <span aria-hidden="true">·</span>
            <a href={`${APP_REPO_URL}/issues`} target="_blank" rel="noreferrer noopener">
              问题反馈
            </a>
          </div>
        </aside>
      </main>

      {helpOpen && <HelpCenter onClose={() => setHelpOpen(false)} />}
    </div>
  );
}
