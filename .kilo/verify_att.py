import io
import json
import os
import sys

from playwright.sync_api import sync_playwright

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
OUT = r"D:\2026\ThesisLoom\.kilo\reports\shots-final"

with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="chrome")
    pg = b.new_page(viewport={"width": 1440, "height": 900})
    errs = []
    pg.on("console", lambda m: errs.append(m.text) if m.type == "error" else None)
    pg.on("pageerror", lambda e: errs.append(str(e)))
    pg.goto("http://127.0.0.1:1510/", wait_until="networkidle")
    pg.wait_for_timeout(2500)
    pg.screenshot(path=os.path.join(OUT, "12-chat-with-attachment.png"))
    info = {"errs": errs}
    # 展开定位描述
    expand = pg.locator(".tsl-att-chip-btn").first
    if expand.count():
        expand.click()
        pg.wait_for_timeout(600)
        info["detail"] = pg.evaluate(
            "() => document.querySelector('.tsl-att-detail')?.innerText.slice(0, 400) || ''"
        )
        pg.screenshot(path=os.path.join(OUT, "13-attachment-detail.png"))
    # 右栏附件 tab
    try:
        pg.get_by_role("button", name="附件").last.click()
        pg.wait_for_timeout(700)
        info["console_att"] = pg.evaluate(
            "() => document.querySelector('.tsl-console-body')?.innerText.slice(0, 200) || ''"
        )
    except Exception as e:  # noqa: BLE001
        info["console_att_err"] = str(e)
    print(json.dumps(info, ensure_ascii=False, indent=1))
    b.close()
