import io
import json
import os
import sys

from playwright.sync_api import sync_playwright

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots-final"
os.makedirs(OUT, exist_ok=True)
report = {"errors": [], "checks": {}}

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    pg = b.new_page(viewport={"width": 1440, "height": 900})
    pg.on("console", lambda m: report["errors"].append(m.text) if m.type == "error" else None)
    pg.on("pageerror", lambda e: report["errors"].append(str(e)))
    pg.goto("http://127.0.0.1:1510/", wait_until="networkidle")
    pg.wait_for_timeout(2500)

    report["checks"]["chips"] = pg.evaluate(
        "() => ({total: document.querySelectorAll('[class*=att-chip]').length, active: document.querySelectorAll('[class*=att-chip].is-active, [class*=att-chip][class*=active]').length})"
    )
    pg.screenshot(path=os.path.join(OUT, "10-chat-final.png"))

    # 设置：把上下文窗口改成 512K 并保存，看状态栏是否立即变
    pg.get_by_role("tab", name="设置").click()
    pg.wait_for_timeout(1000)
    before = pg.evaluate("() => document.querySelector('.tsl-statusbar')?.innerText || ''")
    pg.locator(".tsl-presets .tsl-chip", has_text="512K").first.click()
    pg.wait_for_timeout(300)
    pg.get_by_role("button", name="保存并生效").first.click()
    pg.wait_for_timeout(1500)
    after = pg.evaluate("() => document.querySelector('.tsl-statusbar')?.innerText || ''")
    report["checks"]["ctx_before"] = before.strip()
    report["checks"]["ctx_after"] = after.strip()
    pg.screenshot(path=os.path.join(OUT, "11-settings-512k.png"))

    # 恢复 1M
    pg.locator(".tsl-presets .tsl-chip", has_text="1M").first.click()
    pg.wait_for_timeout(200)
    pg.get_by_role("button", name="保存并生效").first.click()
    pg.wait_for_timeout(1200)
    report["checks"]["ctx_restored"] = pg.evaluate("() => document.querySelector('.tsl-statusbar')?.innerText || ''")
    b.close()

print(json.dumps(report, ensure_ascii=False, indent=1))
