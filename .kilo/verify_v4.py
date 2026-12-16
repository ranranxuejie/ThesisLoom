"""v4 UI 验收：字号/布局/新页面/附件拖拽/文档树画布。"""
import json
import os
import sys
import io

from playwright.sync_api import sync_playwright

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")

OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots-v4"
os.makedirs(OUT, exist_ok=True)
URL = "http://127.0.0.1:1510/"

report = {"console": [], "pageerrors": [], "checks": {}}


def shot(page, name):
    page.screenshot(path=os.path.join(OUT, name + ".png"))


def measure(page):
    return page.evaluate(
        """() => {
      const pick = (sel) => {
        const el = document.querySelector(sel);
        if (!el) return null;
        const cs = getComputedStyle(el);
        return {font: cs.fontSize, color: cs.color, w: el.getBoundingClientRect().width};
      };
      const app = document.querySelector('.tsl-app');
      const appRect = app ? app.getBoundingClientRect() : null;
      return {
        htmlZoom: getComputedStyle(document.documentElement).zoom,
        viewport: {w: innerWidth, h: innerHeight},
        appRect: appRect ? {w: appRect.width, h: appRect.height} : null,
        chatText: pick('.tsl-chat-text'),
        viewtab: pick('.tsl-viewtab'),
        statusbar: pick('.tsl-statusbar'),
        composerInput: pick('.tsl-composer-input'),
        rail: !!document.querySelector('.tsl-rail'),
        viewtabs: [...document.querySelectorAll('.tsl-viewtab')].map((b) => b.textContent.trim()),
        fileInputs: document.querySelectorAll('input[type=file]').length,
        docBlocks: document.querySelectorAll('.tsl-doc-block').length,
        outlineRows: document.querySelectorAll('.tsl-outline-row').length,
        bodyScroll: {sw: document.body.scrollWidth, cw: document.body.clientWidth},
      };
    }"""
    )


with sync_playwright() as p:
    browser = p.chromium.launch(headless=True, channel="chrome")
    page = browser.new_page(viewport={"width": 1440, "height": 900})
    page.on("console", lambda m: report["console"].append(f"{m.type}: {m.text}") if m.type in ("error", "warning") else None)
    page.on("pageerror", lambda e: report["pageerrors"].append(str(e)))

    page.goto(URL, wait_until="networkidle")
    page.wait_for_timeout(2500)
    shot(page, "01-chat")
    report["checks"]["chat"] = measure(page)

    # 拖拽提示：构造 dragenter（File 类型）
    page.evaluate(
        """() => {
      const dt = new DataTransfer();
      dt.items.add(new File(['hello'], 'x.pdf', {type: 'application/pdf'}));
      window.dispatchEvent(new DragEvent('dragenter', {dataTransfer: dt, bubbles: true}));
    }"""
    )
    page.wait_for_timeout(300)
    report["checks"]["dropzone"] = page.evaluate("() => !!document.querySelector('.tsl-dropzone')")
    shot(page, "02-drag-overlay")
    page.evaluate(
        """() => {
      const dt = new DataTransfer();
      window.dispatchEvent(new DragEvent('dragleave', {dataTransfer: dt, bubbles: true}));
    }"""
    )

    # 附件库（右栏 tab）
    try:
        page.get_by_role("button", name="附件").last.click()
        page.wait_for_timeout(800)
        shot(page, "03-attachments")
        report["checks"]["attachments"] = page.evaluate(
            "() => ({items: document.querySelectorAll('.tsl-att-item').length, chips: document.querySelectorAll('.tsl-att-chip').length})"
        )
        # 展开定位描述
        btn = page.locator(".tsl-att-item .tsl-btn.icon").first
        if btn.count():
            btn.click()
            page.wait_for_timeout(500)
            shot(page, "04-attachment-positioning")
            report["checks"]["positioning"] = page.evaluate(
                "() => document.querySelector('.tsl-att-detail')?.innerText.slice(0, 200) || ''"
            )
    except Exception as e:  # noqa: BLE001
        report["checks"]["attachments_error"] = str(e)

    # 论文画布
    page.get_by_role("tab", name="论文画布").click()
    page.wait_for_timeout(1200)
    shot(page, "05-canvas")
    report["checks"]["canvas"] = measure(page)
    # 折叠一个章节
    fold = page.locator(".tsl-doc-fold").first
    if fold.count():
        before = page.evaluate(
            "() => document.querySelectorAll('.tsl-doc-block, .tsl-doc-head').length"
        )
        fold.click()
        page.wait_for_timeout(400)
        after = page.evaluate(
            "() => document.querySelectorAll('.tsl-doc-block, .tsl-doc-head').length"
        )
        report["checks"]["fold"] = {"before": before, "after": after}
        shot(page, "06-canvas-folded")

    # 写作规范
    page.get_by_role("tab", name="写作规范").click()
    page.wait_for_timeout(1000)
    shot(page, "07-standards")
    report["checks"]["standards"] = page.evaluate(
        "() => ({cards: document.querySelectorAll('.tsl-standard-card').length, groups: document.querySelectorAll('.tsl-standards-group').length})"
    )

    # 设置
    page.get_by_role("tab", name="设置").click()
    page.wait_for_timeout(1000)
    shot(page, "08-settings")
    report["checks"]["settings"] = page.evaluate(
        "() => ({cards: document.querySelectorAll('.tsl-settings-card').length, inputs: document.querySelectorAll('.tsl-settings input').length, ctx: document.querySelector('.tsl-settings')?.innerText.includes('上下文窗口')})"
    )
    # 字号滑块
    slider = page.locator('.tsl-settings-card:has-text("外观") input[type=range]').first
    if slider.count():
        slider.fill("130")
        page.wait_for_timeout(400)
        shot(page, "09-settings-font-130")
        report["checks"]["zoom_after"] = page.evaluate(
            "() => getComputedStyle(document.documentElement).zoom"
        )
        slider.fill("115")

    report["checks"]["composer_h"] = page.evaluate(
        "() => Math.round(document.querySelector('.tsl-composer-input')?.getBoundingClientRect().height || 0)"
    )

    # 回到对话，检查附件 chip 是否在输入区
    page.get_by_role("tab", name="对话").click()
    page.wait_for_timeout(800)
    report["checks"]["composer_chips"] = page.evaluate(
        "() => document.querySelectorAll('.tsl-composer-attlist .tsl-att-chip').length"
    )
    shot(page, "10-chat-with-attachments")

    browser.close()

print(json.dumps(report, ensure_ascii=False, indent=2))
