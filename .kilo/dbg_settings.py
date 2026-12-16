import io, sys, json
from playwright.sync_api import sync_playwright
sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding="utf-8", errors="replace")
out = {}
errs = []
with sync_playwright() as p:
    b = p.chromium.launch(headless=True, channel="msedge")
    pg = b.new_page(viewport={"width":1440,"height":900})
    pg.on("console", lambda m: errs.append(f"{m.type}: {m.text}") if m.type in ("error","warning") else None)
    pg.on("pageerror", lambda e: errs.append("pageerror: "+str(e)))
    pg.goto("http://127.0.0.1:1510/", wait_until="networkidle")
    pg.wait_for_timeout(2500)
    out["body_transition"] = pg.evaluate("() => getComputedStyle(document.querySelector('.tsl-body')).transition")
    pg.locator(".tsl-viewtab", has_text="设置").first.click()
    pg.wait_for_timeout(800)
    # 改工具超时 → 本地持久化
    inp = pg.locator(".tsl-field:has-text('工具执行超时') input").first
    inp.fill("150"); inp.blur()
    pg.wait_for_timeout(300)
    out["tool_timeout_after_edit"] = inp.input_value()
    out["localStorage_tool_timeout"] = pg.evaluate("() => localStorage.getItem('thesisloom:tool-timeout-seconds')")
    # 改一个真实字段 → 保存按钮应变为可点（dirty）
    step = pg.locator(".tsl-field:has-text('单轮最大步数') input").first
    before = step.input_value()
    step.fill("9"); step.blur()
    pg.wait_for_timeout(300)
    out["save_btn_disabled"] = pg.locator(".tsl-page-actions button", has_text="保存").first.is_disabled()
    pg.locator(".tsl-page-actions button", has_text="保存").first.click()
    pg.wait_for_timeout(2500)
    out["toast"] = pg.locator(".tsl-toast").count() and pg.locator(".tsl-toast").first.inner_text().strip()
    # 还原
    step.fill(before); step.blur(); pg.wait_for_timeout(200)
    pg.locator(".tsl-page-actions button", has_text="保存").first.click()
    pg.wait_for_timeout(2000)
    # 刷新后工具超时应仍在
    pg.reload(wait_until="networkidle")
    pg.wait_for_timeout(2200)
    pg.locator(".tsl-viewtab", has_text="设置").first.click()
    pg.wait_for_timeout(700)
    out["tool_timeout_after_reload"] = pg.locator(".tsl-field:has-text('工具执行超时') input").first.input_value()
    pg.screenshot(path=r"D:\2026\ThesisLoom\.kilo\reports\shots-v33\12-settings-saved.png")
    out["errors"] = errs
    b.close()
print(json.dumps(out, ensure_ascii=False, indent=2))
