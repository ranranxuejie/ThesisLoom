"""v4/v3.3 合并后 UI 验收：7+1 个视图、附件上传、设置、规范、画布。"""
import io
import json
import os
import sys

from playwright.sync_api import sync_playwright

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")

OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots-final"
os.makedirs(OUT, exist_ok=True)
URL = "http://127.0.0.1:1510/"
UP = r"D:\2026\ThesisLoom\.kilo\upload_probe.md"
with open(UP, "w", encoding="utf-8") as f:
    f.write("# 参考笔记\n\n表 2 超参数：学习率 1e-3，batch 64，k=8。\n\n## 2.1 数据集\nTEP 52,000 样本，21 类。\n")

report = {"console": [], "pageerrors": [], "checks": {}}


def shot(page, name):
    page.screenshot(path=os.path.join(OUT, name + ".png"))


with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, channel="chrome")
    page = browser.new_page(viewport={"width": 1440, "height": 900})
    page.on("console", lambda m: report["console"].append(f"{m.type}: {m.text}") if m.type == "error" else None)
    page.on("pageerror", lambda e: report["pageerrors"].append(str(e)))

    page.goto(URL, wait_until="networkidle")
    page.wait_for_timeout(2500)
    shot(page, "01-chat")
    report["checks"]["tabs"] = page.evaluate("() => [...document.querySelectorAll('.tsl-viewtab')].map(b=>b.innerText.trim())")
    report["checks"]["chat"] = page.evaluate(
        """() => {
      const q = s => document.querySelector(s);
      const cs = e => e ? getComputedStyle(e) : null;
      const t = cs(q('.tsl-chat-text'));
      const st = cs(q('.tsl-statusbar'));
      return {chatFont: t && t.fontSize, statusFont: st && st.fontSize,
              composerH: q('.tsl-composer-input') ? Math.round(q('.tsl-composer-input').getBoundingClientRect().height) : 0,
              statusItems: [...document.querySelectorAll('.tsl-status-item')].map(e=>e.innerText.trim()),
              zoom: getComputedStyle(document.documentElement).zoom,
              bodyOverflow: document.body.scrollWidth > document.body.clientWidth};
    }"""
    )

    # 拖拽遮罩
    page.evaluate(
        """() => { const dt=new DataTransfer(); dt.items.add(new File(['x'],'a.pdf',{type:'application/pdf'}));
        window.dispatchEvent(new DragEvent('dragenter',{dataTransfer:dt,bubbles:true})); }"""
    )
    page.wait_for_timeout(300)
    report["checks"]["dropzone"] = page.evaluate("() => !!document.querySelector('.tsl-dropzone, [class*=dropzone]')")
    shot(page, "02-drag")

    # 上传附件（通过文件输入）
    inputs = page.locator("input[type=file]")
    report["checks"]["fileInputs"] = inputs.count()
    if inputs.count():
        inputs.first.set_input_files(UP)
        page.wait_for_timeout(6000)
    shot(page, "03-after-upload")
    report["checks"]["attachments"] = page.evaluate(
        "() => ({chips: document.querySelectorAll('.tsl-att-chip, .tsl-upload-chip, [class*=att-chip]').length, body: document.body.innerText.includes('upload_probe')})"
    )

    # 附件库整页（左栏按钮或命令面板）
    try:
        page.get_by_role("button", name="附件库").first.click(timeout=3000)
    except Exception:
        page.keyboard.press("Control+k")
        page.wait_for_timeout(400)
        page.locator(".tsl-palette-input").fill("附件库")
        page.keyboard.press("Enter")
    page.wait_for_timeout(1500)
    shot(page, "04-attachments-page")
    report["checks"]["attachments_page"] = page.evaluate(
        "() => ({title: document.querySelector('.tsl-page-title')?.innerText, cards: document.querySelectorAll('.tsl-att-item, .tsl-att-card, [class*=att-card]').length})"
    )

    # 画布
    page.get_by_role("tab", name="论文画布").click()
    page.wait_for_timeout(1200)
    shot(page, "05-canvas")
    report["checks"]["canvas"] = page.evaluate(
        "() => ({heads: document.querySelectorAll('.tsl-doc-head').length, paras: document.querySelectorAll('.tsl-doc-block').length, outline: document.querySelectorAll('.tsl-outline-row').length})"
    )

    # 写作规范
    page.get_by_role("tab", name="写作规范").click()
    page.wait_for_timeout(1200)
    shot(page, "06-standards")
    report["checks"]["standards"] = page.evaluate(
        "() => ({cards: document.querySelectorAll('.tsl-standard-card').length, hasWang: document.body.innerText.includes('王教授')})"
    )

    # 设置
    page.get_by_role("tab", name="设置").click()
    page.wait_for_timeout(1200)
    shot(page, "07-settings")
    report["checks"]["settings"] = page.evaluate(
        "() => ({cards: document.querySelectorAll('.tsl-settings-card').length, hasCtx: document.body.innerText.includes('上下文窗口'), hasRetry: document.body.innerText.includes('工具最大重试'), hasFont: document.body.innerText.includes('界面字号')})"
    )
    # 字号滑块（外观卡片）
    slider = page.locator('.tsl-settings-card:has-text("外观") input[type=range]').first
    if slider.count():
        slider.fill("135")
        page.wait_for_timeout(400)
        report["checks"]["zoom_after"] = page.evaluate("() => getComputedStyle(document.documentElement).zoom")
        shot(page, "08-settings-135")
        slider.fill("115")

    browser.close()

print(json.dumps(report, ensure_ascii=False, indent=1))
