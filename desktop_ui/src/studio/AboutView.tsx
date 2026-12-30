import { useEffect, useRef, useState } from "react";
import { BrandLogo } from "./BrandLogo";
import type { StudioModel } from "./contract";
import { APP_DEVELOPER, APP_RELEASE_DATE, APP_REPO_URL, APP_VERSION_LABEL } from "./version";

const PRINCIPLES = [
  {
    index: "01",
    title: "证据可溯源",
    text: "数字回到材料，引用落到来源，修改留下可审阅的记录。",
  },
  {
    index: "02",
    title: "过程可观察",
    text: "规划、检索、写作、审稿和核验以工具轨迹呈现，而不是黑盒一次吐出。",
  },
  {
    index: "03",
    title: "人机可确认",
    text: "决策征询、补丁审阅与划词批注，让关键决定始终回到用户手中。",
  },
];

export function AboutView({ model }: { model: StudioModel }) {
  const [copied, setCopied] = useState(false);
  const copyTimer = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (copyTimer.current !== null) window.clearTimeout(copyTimer.current);
    };
  }, []);

  const copyRepo = () => {
    if (!navigator.clipboard) {
      model.actions.toast("当前环境不支持剪贴板");
      return;
    }
    navigator.clipboard.writeText(APP_REPO_URL).then(
      () => {
        setCopied(true);
        model.actions.toast("源代码地址已复制");
        if (copyTimer.current !== null) window.clearTimeout(copyTimer.current);
        copyTimer.current = window.setTimeout(() => setCopied(false), 1800);
      },
      () => model.actions.toast("复制失败"),
    );
  };

  return (
    <div className="tsl-page tsl-about">
      <header className="tsl-about-hero">
        <div className="tsl-about-hero-main">
          <div className="tsl-about-brandline">
            <BrandLogo size={34} className="tsl-about-logo" />
            <span className="tsl-about-wordmark">ThesisLoom</span>
          </div>
          <h1 className="tsl-about-headline">把论文写作，变成一条可验证的工程流程。</h1>
          <p className="tsl-about-lead">
            把材料解析、文献检索、分节写作、双语对照、划词批注、同行审稿、引用核验与期刊导出放进同一个可观察、可追溯的工作台。
          </p>
        </div>
        <div className="tsl-about-release" aria-label={`当前版本 ${APP_VERSION_LABEL}`}>
          <span className="tsl-about-release-kicker">当前版本</span>
          <strong className="tsl-about-release-version">{APP_VERSION_LABEL}</strong>
          <span className="tsl-about-release-date">发布于 {APP_RELEASE_DATE}</span>
        </div>
      </header>

      <div className="tsl-about-grid">
        <section className="tsl-about-panel tsl-about-story">
          <div className="tsl-about-section-label">工作方式</div>
          <p className="tsl-about-copy">
            从代码、实验数据和文献出发，把科研写作拆成可以被检查、被审阅、被复用的步骤。每条主张、每处修改与每次引用都留有记录。
          </p>
          <div className="tsl-about-principles">
            {PRINCIPLES.map((item) => (
              <div className="tsl-about-principle" key={item.index}>
                <span className="tsl-about-index">{item.index}</span>
                <div>
                  <strong>{item.title}</strong>
                  <p>{item.text}</p>
                </div>
              </div>
            ))}
          </div>
        </section>

        <aside className="tsl-about-side">
          <section className="tsl-about-panel tsl-about-info">
            <div className="tsl-about-section-label">版本信息</div>
            <dl className="tsl-about-facts">
              <div>
                <dt>当前版本</dt>
                <dd>{APP_VERSION_LABEL}</dd>
              </div>
              <div>
                <dt>运行形态</dt>
                <dd>桌面端 · Web 工作台</dd>
              </div>
              <div>
                <dt>开发者</dt>
                <dd>{APP_DEVELOPER}</dd>
              </div>
            </dl>
          </section>

          <section className="tsl-about-panel tsl-about-source">
            <div className="tsl-about-section-label">源代码</div>
            <a
              className="tsl-about-repo"
              href={APP_REPO_URL}
              target="_blank"
              rel="noreferrer noopener"
              title="在 GitHub 打开 ThesisLoom 源代码"
            >
              <span className="tsl-about-repo-domain">github.com</span>
              <span className="tsl-about-repo-path">/ranranxuejie/ThesisLoom</span>
              <span className="tsl-about-repo-arrow" aria-hidden="true">↗</span>
            </a>
            <div className="tsl-about-source-actions">
              <button type="button" className="tsl-btn ghost" onClick={copyRepo}>
                {copied ? "已复制" : "复制地址"}
              </button>
              <a
                className="tsl-btn ghost"
                href={APP_REPO_URL}
                target="_blank"
                rel="noreferrer noopener"
              >
                打开仓库
              </a>
            </div>
          </section>
        </aside>
      </div>

      <footer className="tsl-about-foot">
        <span>ThesisLoom {APP_VERSION_LABEL}</span>
        <span className="tsl-about-foot-sep" aria-hidden="true">/</span>
        <span>开发者 {APP_DEVELOPER}</span>
        <span className="tsl-about-foot-sep" aria-hidden="true">/</span>
        <span>2026</span>
      </footer>
    </div>
  );
}
