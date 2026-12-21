import type { ReactNode } from "react";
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

export function PublicEntry({ children }: { children: ReactNode }) {
  return (
    <div className="tsl-public-backdrop">
      <div className="tsl-public-shell">
        <header className="tsl-public-hero">
          <p className="tsl-public-eyebrow">AI PAPER WORKBENCH / 科研论文工作台</p>
          <h1 className="tsl-public-title">
            把实验证据，
            <br />
            写成可投稿的论文。
          </h1>
          <p className="tsl-public-lede">
            ThesisLoom 面向科研人员，从代码、数据和文献出发，支持分节起草、中英对照、划词批注、审稿核查与期刊格式导出。
          </p>
          <ul className="tsl-public-tags" aria-label="核心能力">
            <li>证据溯源</li>
            <li>中英对照</li>
            <li>审稿与导出</li>
          </ul>
        </header>

        <aside className="tsl-public-auth" aria-label="登录或注册 ThesisLoom">
          {children}
        </aside>

        <div className="tsl-public-details">
          <section aria-labelledby="public-capabilities-title">
            <div className="tsl-public-section-head">
              <span>01</span>
              <h2 id="public-capabilities-title">一处完成从素材到投稿</h2>
            </div>
            <div className="tsl-public-capabilities">
              <article>
                <span className="tsl-public-index">A</span>
                <h3>从证据起草</h3>
                <p>导入 PDF、Word、Excel、Markdown、LaTeX、BibTeX 与代码/数据，生成结构化初稿，并进行引用与数值核验。</p>
              </article>
              <article>
                <span className="tsl-public-index">B</span>
                <h3>边读边改</h3>
                <p>中英对照翻译、划词批注、逐条 Diff；多智能体审稿与一致性检查。</p>
              </article>
              <article>
                <span className="tsl-public-index">C</span>
                <h3>按期刊交付</h3>
                <p>动态期刊模板；Markdown 稳定导出，Word、LaTeX、HTML 预览等格式以 Beta 提供并明确标注限制。</p>
              </article>
            </div>
          </section>

          <section className="tsl-public-faq" aria-labelledby="public-faq-title">
            <div className="tsl-public-section-head">
              <span>02</span>
              <h2 id="public-faq-title">常见问题</h2>
            </div>
            {PUBLIC_FAQ.map((item) => (
              <details key={item.q}>
                <summary>{item.q}</summary>
                <p>{item.a}</p>
              </details>
            ))}
          </section>
        </div>
      </div>
    </div>
  );
}
